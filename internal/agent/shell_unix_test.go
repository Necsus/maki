//go:build !windows

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestUnixShellExecutionAndIsolationAcrossCalls(t *testing.T) {
	proj, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(proj, "sub")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(proj)
	name, exec, unavailable := defaultShellSpec()
	if name != bashName || unavailable != "" || exec == nil {
		t.Fatalf("shell Unix indisponible : name=%q unavailable=%q", name, unavailable)
	}

	res, err := exec.Run(t.Context(), ShellRequest{Command: "echo OUT; echo ERR >&2; cd sub && pwd", Timeout: 10 * time.Second})
	if err != nil || res.ExitCode != 0 || !strings.Contains(res.Output, "OUT") || !strings.Contains(res.Output, "ERR") || !strings.Contains(res.Output, sub) {
		t.Fatalf("sorties combinées : res=%+v err=%v", res, err)
	}
	// Un cd dans un appel ne change pas le dossier de travail des appels suivants.
	res, err = exec.Run(t.Context(), ShellRequest{Command: "pwd", Timeout: 10 * time.Second})
	if err != nil || res.ExitCode != 0 || strings.TrimSpace(res.Output) != proj {
		t.Fatalf("racine modifiée après cd : res=%+v err=%v", res, err)
	}
	// Code non nul renvoyé proprement.
	res, err = exec.Run(t.Context(), ShellRequest{Command: "echo echec >&2; exit 7", Timeout: 10 * time.Second})
	if err != nil || res.Outcome != ShellCompleted || res.ExitCode != 7 || !strings.Contains(res.Output, "echec") {
		t.Fatalf("code non nul : res=%+v err=%v", res, err)
	}
	// Un descendant en arrière-plan qui garde stdout ouvert ne bloque pas la fin de l’appel.
	res, err = exec.Run(t.Context(), ShellRequest{Command: "sleep 30 & echo fini", Timeout: 5 * time.Second})
	if err != nil || res.Outcome != ShellCompleted || res.StopUncertain || !strings.Contains(res.Output, "fini") {
		t.Fatalf("descendant en arrière-plan : res=%+v err=%v", res, err)
	}
}

func TestUnixShellStopsDescendantsOnCancelAndTimeout(t *testing.T) {
	proj, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(proj)
	_, exec, unavailable := defaultShellSpec()
	if unavailable != "" || exec == nil {
		t.Fatalf("shell indisponible : %s", unavailable)
	}

	t.Run("annulation", func(t *testing.T) {
		pidFile := filepath.Join(proj, "cancel.pid")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			for range 50 {
				if data, err := os.ReadFile(pidFile); err == nil && len(strings.TrimSpace(string(data))) > 0 {
					cancel()
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			cancel()
		}()
		res, err := exec.Run(ctx, ShellRequest{
			Command: fmt.Sprintf("sleep 30 & echo $! > %q; wait", pidFile),
			Timeout: 10 * time.Second,
		})
		if err != nil || res.Outcome != ShellInterrupted || res.StopUncertain {
			t.Fatalf("annulation : res=%+v err=%v", res, err)
		}
		checkUnixPidDead(t, pidFile)
	})

	t.Run("délai dépassé", func(t *testing.T) {
		pidFile := filepath.Join(proj, "timeout.pid")
		res, err := exec.Run(t.Context(), ShellRequest{
			Command: fmt.Sprintf("sleep 30 & echo $! > %q; wait", pidFile),
			Timeout: 300 * time.Millisecond,
		})
		if err != nil || res.Outcome != ShellTimedOut || res.StopUncertain {
			t.Fatalf("délai : res=%+v err=%v", res, err)
		}
		checkUnixPidDead(t, pidFile)
	})
}

func checkUnixPidDead(t *testing.T, pidFile string) {
	t.Helper()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("PID enfant absent : %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("PID invalide %q : %v", data, err)
	}
	if err := unix.Kill(pid, 0); !errors.Is(err, unix.ESRCH) {
		t.Fatalf("descendant %d toujours vivant : %v", pid, err)
	}
}
