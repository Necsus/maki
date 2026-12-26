package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"
)

const shellStopGrace = 500 * time.Millisecond

type nativeShell struct {
	path    string
	workdir string
}

func defaultShellSpec() (string, ShellExecutor, string) {
	name, path, unavailable := resolveShell()
	if path == "" {
		return name, nil, unavailable
	}
	dir, err := os.Getwd()
	if err != nil {
		return name, nil, "launch directory inaccessible"
	}
	return name, nativeShell{path: path, workdir: dir}, ""
}

func (s nativeShell) LaunchDir() string { return s.workdir }

func (s nativeShell) Run(ctx context.Context, req ShellRequest) (ShellResult, error) {
	if err := ctx.Err(); err != nil {
		return ShellResult{}, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return ShellResult{}, errShellUnavailable
	}
	defer reader.Close()
	cmd := shellCommand(s.path, req.Command)
	cmd.Dir = s.workdir
	cmd.Stdout, cmd.Stderr = writer, writer
	group, err := startShell(cmd)
	writer.Close()
	if err != nil {
		return ShellResult{}, err
	}
	defer group.close()

	// Attendre le shell indépendamment du tube : un enfant peut avoir
	// hérité de l’écriture et retenir EOF après la sortie du parent.
	output := newShellOutputBuffer(req.OnOutput)
	readDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(output, reader)
		readDone <- err
	}()
	outcome, stopped, waitErr := waitShell(ctx, cmd, group, req.Timeout)
	select {
	case err = <-readDone:
	case <-time.After(shellStopGrace):
		reader.Close()
		<-readDone
		stopped = false
	}
	result := output.snapshot()
	result.Outcome = outcome
	result.StopUncertain = !stopped
	if !stopped {
		return result, nil
	}
	if err != nil {
		return ShellResult{}, errors.New("could not read shell output")
	}
	if outcome == ShellCompleted && waitErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(waitErr, &exitErr) {
			return ShellResult{}, errors.New("could not determine shell exit status")
		}
		result.ExitCode = shellExitCode(exitErr)
	}
	return result, nil
}

func waitShell(ctx context.Context, cmd *exec.Cmd, group shellGroup, timeout time.Duration) (ShellOutcome, bool, error) {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var waitErr error
	outcome := ShellCompleted
	select {
	case waitErr = <-done:
	case <-ctx.Done():
		outcome = ShellInterrupted
	case <-time.After(timeout):
		outcome = ShellTimedOut
	}
	// Même après une sortie normale, ne pas laisser une tâche en arrière-plan.
	stopped := group.terminate() == nil
	if outcome != ShellCompleted {
		if !stopped {
			_ = cmd.Process.Kill()
		}
		select {
		case waitErr = <-done:
		case <-time.After(shellStopGrace):
			return outcome, false, nil
		}
	}
	deadline := time.Now().Add(shellStopGrace)
	for stopped && !group.empty() {
		if time.Now().After(deadline) {
			return outcome, false, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return outcome, stopped, waitErr
}
