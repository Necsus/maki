//go:build !windows

package agent

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

func resolveShell() (string, string, string) {
	for _, candidate := range []string{"/bin/bash", "bash", "/bin/sh", "sh"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return bashName, path, ""
		}
	}
	return bashName, "", "no compatible shell (bash or sh) found"
}

func shellCommand(path, command string) *exec.Cmd {
	cmd := exec.Command(path, "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

type shellGroup int

func startShell(cmd *exec.Cmd) (shellGroup, error) {
	if err := cmd.Start(); err != nil {
		return 0, errShellUnavailable
	}
	return shellGroup(cmd.Process.Pid), nil
}

func (g shellGroup) close() {}

func (g shellGroup) terminate() error {
	err := unix.Kill(-int(g), unix.SIGKILL)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	return err
}

func (g shellGroup) empty() bool {
	return errors.Is(unix.Kill(-int(g), 0), unix.ESRCH)
}

func shellExitCode(err *exec.ExitError) int {
	if status, ok := err.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return err.ExitCode()
}
