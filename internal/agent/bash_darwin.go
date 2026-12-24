//go:build darwin && !ios

package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	darwinSandboxExecPath = "/usr/bin/sandbox-exec"
	darwinBashPath        = "/bin/bash"
	bashStopGrace         = 500 * time.Millisecond
)

type darwinBashExecutor struct {
	root readRoot
}

func defaultBashExecutor() (BashExecutor, string) {
	if !executableFile(darwinSandboxExecPath) {
		return nil, "sandbox-exec is unavailable"
	}
	if !executableFile(darwinBashPath) {
		return nil, "/bin/bash is unavailable"
	}
	root, err := captureReadRoot()
	if err != nil {
		return nil, "launch directory inaccessible"
	}
	return darwinBashExecutor{root: root}, ""
}

func executableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode()&0111 != 0
}

func (e darwinBashExecutor) Run(ctx context.Context, req BashRequest) (BashResult, error) {
	if err := ctx.Err(); err != nil {
		return BashResult{}, err
	}
	fd, _, err := e.root.open(ctx)
	if err != nil {
		return BashResult{}, err
	}
	unix.Close(fd)

	ignoreFiles, excludedDirs, err := collectProjectGitignore(ctx, e.root)
	if err != nil {
		return BashResult{}, err
	}
	tempRaw, err := os.MkdirTemp("", "maki-bash-*")
	if err != nil {
		return BashResult{}, errBashSandboxUnavailable
	}
	defer os.RemoveAll(tempRaw)
	tempDir, err := filepath.EvalSymlinks(tempRaw)
	if err != nil {
		return BashResult{}, errBashSandboxUnavailable
	}
	profile, err := buildSeatbeltProfile(bashSandboxConfig{
		rootPath:     e.root.path,
		tempDir:      tempDir,
		ignoreFiles:  ignoreFiles,
		excludedDirs: excludedDirs,
	})
	if err != nil {
		return BashResult{}, err
	}

	return runDarwinSandboxed(ctx, e.root.path, tempDir, profile, req)
}

func runDarwinSandboxed(ctx context.Context, workdir, tempDir, profile string, req BashRequest) (BashResult, error) {
	pr, pw, err := os.Pipe()
	if err != nil {
		return BashResult{}, errBashSandboxUnavailable
	}
	cmd := exec.Command(darwinSandboxExecPath, "-p", profile, darwinBashPath, "--noprofile", "--norc", "-c", req.Command)
	cmd.Dir = workdir
	cmd.Stdin = nil
	cmd.Stdout = pw
	cmd.Stderr = pw
	cmd.ExtraFiles = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = []string{
		"PATH=/usr/local/go/bin:/opt/homebrew/bin:/usr/bin:/bin",
		"HOME=" + tempDir,
		"TMPDIR=" + tempDir,
		"GOCACHE=" + filepath.Join(tempDir, "gocache"),
		"GOMODCACHE=" + filepath.Join(tempDir, "gomodcache"),
		"GIT_CONFIG_NOSYSTEM=1",
		"LANG=C.UTF-8",
	}
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return BashResult{}, errBashSandboxUnavailable
	}
	// Fermer l’extrémité écriture côté parent afin que la fermeture du dernier
	// descendant produise EOF sur pr.
	pw.Close()
	pgid := cmd.Process.Pid

	output := newBashOutputBuffer(req.OnOutput)
	readDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(output, pr)
		close(readDone)
	}()

	runCtx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	var waitErr error
	outcome := BashCompleted
	killed := false
	select {
	case waitErr = <-waitDone:
	case <-runCtx.Done():
		if ctx.Err() != nil {
			outcome = BashInterrupted
		} else {
			outcome = BashTimedOut
		}
		killed = true
		_ = unix.Kill(-pgid, unix.SIGKILL)
		waitErr = <-waitDone
	}

	// Même en fin normale, s’assurer qu’aucun descendant du groupe ne persiste.
	if !killed {
		_ = unix.Kill(-pgid, unix.SIGKILL)
	}
	stopUncertain := !waitForOutputAndGroup(pr, readDone, pgid)
	pr.Close()
	<-readDone

	result := output.snapshot()
	result.Outcome = outcome
	result.StopUncertain = stopUncertain
	if outcome == BashCompleted && waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				result.ExitCode = 128 + int(status.Signal())
			} else {
				result.ExitCode = exitErr.ExitCode()
			}
		} else {
			return BashResult{}, errBashSandboxUnavailable
		}
	}
	if outcome == BashCompleted && result.ExitCode == 65 && strings.HasPrefix(result.Output, "sandbox-exec:") {
		return BashResult{}, errBashSandboxUnavailable
	}
	return result, nil
}

func waitForOutputAndGroup(pr *os.File, readDone <-chan struct{}, pgid int) bool {
	deadline := time.NewTimer(bashStopGrace)
	defer deadline.Stop()
	eof := false
	select {
	case <-readDone:
		eof = true
	case <-deadline.C:
		// Forcer la fermeture du tube côté lecture pour ne jamais fuir de goroutine.
		pr.Close()
	}
	groupGone := groupTerminated(pgid, bashStopGrace)
	return eof && groupGone
}

func groupTerminated(pgid int, maxWait time.Duration) bool {
	end := time.Now().Add(maxWait)
	for {
		err := unix.Kill(-pgid, 0)
		if errors.Is(err, unix.ESRCH) {
			return true
		}
		_ = unix.Kill(-pgid, unix.SIGKILL)
		if time.Now().After(end) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// collectProjectGitignore parcourt le dossier de lancement sans suivre de lien
// ni traverser de montage, afin de collecter les règles .gitignore et les
// dossiers déjà exclus dans l’ordre parent-avant-enfant.
func collectProjectGitignore(ctx context.Context, root readRoot) ([]bashIgnoreFile, []string, error) {
	var files []bashIgnoreFile
	var excludedDirs []string
	var activeRules []readIgnoreRule
	scanBudget := maxIgnoreRead
	workBudget := maxIgnoreWork
	examined := 0

	var walk func(dirFD int, rel string, depth int, inherited []readIgnoreRule) error
	walk = func(dirFD int, rel string, depth int, inherited []readIgnoreRule) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		stamp, err := statReadIgnore(dirFD)
		if err != nil {
			return err
		}
		rules := inherited
		if stamp.present {
			if stamp.file.Size < 0 || stamp.file.Size > int64(min(maxIgnoreFile, scanBudget)) {
				return errReadIgnoreRules
			}
			data, err := readIgnoreData(dirFD, stamp)
			if err != nil {
				return err
			}
			scanBudget -= len(data)
			base := 0
			if rel != "" {
				base = len(rel) + 1
			}
			parsed, err := parseReadIgnore(ctx, data, base, nil)
			if err != nil {
				return err
			}
			files = append(files, bashIgnoreFile{dir: rel, rules: parsed})
			rules = append(slices.Clone(inherited), parsed...)
		}

		dupFD, err := unix.Openat(dirFD, ".", readDirectoryFlags, 0)
		if err != nil {
			return errReadIgnoreRules
		}
		dir := os.NewFile(uintptr(dupFD), ".")
		defer dir.Close()

		var subdirs []string
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			names, err := dir.Readdirnames(64)
			if err != nil && err != io.EOF {
				return errReadIgnoreRules
			}
			for _, name := range names {
				examined++
				if examined > maxFindExamined {
					// Au-delà du plafond de parcours, un .gitignore profond pourrait être manqué : refus fermé.
					return errReadIgnoreRules
				}
				var entry unix.Stat_t
				if unix.Fstatat(dirFD, name, &entry, unix.AT_SYMLINK_NOFOLLOW) != nil {
					return errReadIgnoreRules
				}
				if entry.Dev != root.Dev || entry.Mode&unix.S_IFMT != unix.S_IFDIR {
					continue
				}
				if name == ".git" {
					// Git ne lit pas de .gitignore dans .git/ et WI-082 exclut .git/info/exclude.
					continue
				}
				child := name
				if rel != "" {
					child = rel + "/" + name
				}
				if len(rules) > 0 {
					ignored, err := ignoredReadPath(ctx, rules, child, name, true, &workBudget)
					if err != nil {
						return err
					}
					if ignored {
						excludedDirs = append(excludedDirs, child)
						continue
					}
				}
				if depth == maxFindDepth {
					// Un sous-dossier non ignoré trop profond pourrait contenir un .gitignore : refus fermé.
					return errReadIgnoreRules
				}
				subdirs = append(subdirs, name)
			}
			if err == io.EOF || len(names) == 0 {
				break
			}
		}
		slices.Sort(subdirs)
		for _, name := range subdirs {
			child := name
			if rel != "" {
				child = rel + "/" + name
			}
			subFD, err := unix.Openat(dirFD, name, readDirectoryFlags, 0)
			if err != nil {
				return errReadIgnoreRules
			}
			var subStat unix.Stat_t
			if unix.Fstat(subFD, &subStat) != nil || subStat.Dev != root.Dev {
				unix.Close(subFD)
				return errReadIgnoreRules
			}
			err = walk(subFD, child, depth+1, rules)
			unix.Close(subFD)
			if err != nil {
				return err
			}
		}
		return nil
	}

	rootFD, _, err := root.open(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer unix.Close(rootFD)
	if err := walk(rootFD, "", 0, activeRules); err != nil {
		return nil, nil, err
	}
	return files, excludedDirs, nil
}
