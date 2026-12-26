package agent

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const maxJobProcessIDs = 4096

var procIsProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

func resolveShell() (string, string, string) {
	for _, candidate := range []string{"pwsh.exe", "powershell.exe"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return powershellName, path, ""
		}
	}
	return powershellName, "", "PowerShell (pwsh or powershell.exe) is unavailable"
}

func shellCommand(path, command string) *exec.Cmd {
	const prefix = "[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)\n"
	cmd := exec.Command(path, "-NoProfile", "-NonInteractive", "-Command", prefix+command)
	cmd.Env = append(os.Environ(), "POWERSHELL_TELEMETRY_OPTOUT=1")
	// Le shell ne doit pas pouvoir créer d’enfant avant son rattachement au job.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
	return cmd
}

type shellGroup windows.Handle

func startShell(cmd *exec.Cmd) (shellGroup, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, errShellUnavailable
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil || cmd.Start() != nil {
		windows.CloseHandle(job)
		return 0, errShellUnavailable
	}
	if err := attachAndResume(job, uint32(cmd.Process.Pid)); err != nil {
		windows.CloseHandle(job)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return 0, errors.New("PowerShell could not start under process tree supervision")
	}
	return shellGroup(job), nil
}

func attachAndResume(job windows.Handle, pid uint32) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		return err
	}
	// os/exec ferme le handle du thread initial. Le processus suspendu
	// n’a pas encore exécuté de code : retrouver son thread par son PID.
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(thread)
		_, err = windows.ResumeThread(thread)
		return err
	}
	return err
}

func (g shellGroup) close() {
	windows.CloseHandle(windows.Handle(g))
}

// stop termine chaque membre capturé et attend la signalisation de son handle.
// TerminateJobObject seul vide la liste du job avant la fin réelle des processus.
func (g shellGroup) stop(deadline time.Time) bool {
	job := windows.Handle(g)
	held := make(map[uint32]windows.Handle)
	defer func() {
		for _, h := range held {
			windows.CloseHandle(h)
		}
	}()

	for {
		pids, err := g.memberPIDs()
		if err != nil {
			_ = windows.TerminateJobObject(job, 1)
			return false
		}
		if len(pids) == 0 {
			break
		}
		for _, pid := range pids {
			if _, ok := held[pid]; ok {
				continue
			}
			if len(held) >= maxJobProcessIDs {
				_ = windows.TerminateJobObject(job, 1)
				return false
			}
			if h, ok := openJobMember(pid, job); ok {
				held[pid] = h
				_ = windows.TerminateProcess(h, 1)
			}
		}
		if time.Now().After(deadline) {
			_ = windows.TerminateJobObject(job, 1)
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}

	for _, h := range held {
		var ms uint32
		if remaining := time.Until(deadline); remaining > 0 {
			ms = uint32(min(remaining.Milliseconds(), math.MaxUint32-1))
		}
		if state, err := windows.WaitForSingleObject(h, ms); err != nil || state != windows.WAIT_OBJECT_0 {
			_ = windows.TerminateJobObject(job, 1)
			return false
		}
	}
	if err := windows.TerminateJobObject(job, 1); err != nil {
		return false
	}
	pids, err := g.memberPIDs()
	return err == nil && len(pids) == 0
}

func openJobMember(pid uint32, job windows.Handle) (windows.Handle, bool) {
	const access = windows.SYNCHRONIZE | windows.PROCESS_TERMINATE | windows.PROCESS_QUERY_LIMITED_INFORMATION
	h, err := windows.OpenProcess(access, false, pid)
	if err != nil {
		return 0, false
	}
	inJob, err := isProcessInJob(h, job)
	if err != nil || !inJob {
		windows.CloseHandle(h)
		return 0, false
	}
	return h, true
}

func isProcessInJob(process, job windows.Handle) (bool, error) {
	var inJob uint32
	r1, _, e1 := procIsProcessInJob.Call(uintptr(process), uintptr(job), uintptr(unsafe.Pointer(&inJob)))
	if r1 == 0 {
		return false, e1
	}
	return inJob != 0, nil
}

type jobProcessIDList struct {
	assigned uint32
	listed   uint32
	firstPID uintptr
}

func (g shellGroup) memberPIDs() ([]uint32, error) {
	const wordBytes = unsafe.Sizeof(uintptr(0))
	headerWords := int(unsafe.Offsetof(jobProcessIDList{}.firstPID) / wordBytes)
	capacity := 16
	for range 4 {
		buf := make([]uintptr, headerWords+capacity)
		size := uint32(uintptr(len(buf)) * wordBytes)
		err := windows.QueryInformationJobObject(
			windows.Handle(g),
			windows.JobObjectBasicProcessIdList,
			uintptr(unsafe.Pointer(&buf[0])),
			size,
			nil,
		)
		hdr := (*jobProcessIDList)(unsafe.Pointer(&buf[0]))
		if errors.Is(err, windows.ERROR_MORE_DATA) {
			need := max(int(hdr.assigned)+8, capacity*2)
			if need > maxJobProcessIDs {
				return nil, err
			}
			capacity = need
			continue
		}
		if err != nil {
			return nil, err
		}
		if hdr.assigned > hdr.listed || int(hdr.listed) > capacity {
			return nil, windows.ERROR_MORE_DATA
		}
		pids := make([]uint32, 0, hdr.listed)
		for _, raw := range buf[headerWords : headerWords+int(hdr.listed)] {
			if raw != 0 {
				pids = append(pids, uint32(raw))
			}
		}
		return pids, nil
	}
	return nil, windows.ERROR_MORE_DATA
}

func shellExitCode(err *exec.ExitError) int {
	return err.ExitCode()
}
