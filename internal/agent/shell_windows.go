package agent

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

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

func (g shellGroup) terminate() error {
	return windows.TerminateJobObject(windows.Handle(g), 1)
}

func (g shellGroup) empty() bool {
	// JOBOBJECT_BASIC_PROCESS_ID_LIST : une seule place suffit pour
	// distinguer un job vide. Toute erreur, dont ERROR_MORE_DATA, vaut non vide.
	var list struct {
		assigned, listed uint32
		firstPID         uintptr
	}
	err := windows.QueryInformationJobObject(windows.Handle(g), windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	return err == nil && list.assigned == 0
}

func shellExitCode(err *exec.ExitError) int {
	return err.ExitCode()
}
