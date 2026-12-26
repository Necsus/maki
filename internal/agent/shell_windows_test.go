package agent

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWindowsShellExecution(t *testing.T) {
	t.Chdir(t.TempDir())
	name, executor, unavailable := defaultShellSpec()
	if name != powershellName || executor == nil {
		t.Fatalf("PowerShell indisponible : %s", unavailable)
	}
	result, err := executor.Run(t.Context(), ShellRequest{
		Command: `[Console]::WriteLine('été'); [Console]::Error.WriteLine('erreur'); exit 7`,
		Timeout: 10 * time.Second,
	})
	if err != nil || result.StopUncertain || result.Outcome != ShellCompleted || result.ExitCode != 7 ||
		!strings.Contains(result.Output, "été") || !strings.Contains(result.Output, "erreur") {
		t.Fatalf("PowerShell : résultat=%+v erreur=%v", result, err)
	}
}

func TestWindowsShellStopsDescendants(t *testing.T) {
	t.Chdir(t.TempDir())
	_, executor, unavailable := defaultShellSpec()
	if executor == nil {
		t.Fatal(unavailable)
	}
	const child = `$child = Start-Process -FilePath (Get-Process -Id $PID).Path -ArgumentList '-NoProfile -NonInteractive -Command Start-Sleep 30' -NoNewWindow -PassThru
[Console]::WriteLine($child.Id)
`
	for _, tc := range []struct {
		name    string
		outcome ShellOutcome
	}{
		{"fin normale", ShellCompleted},
		{"annulation", ShellInterrupted},
		{"délai", ShellTimedOut},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			req := ShellRequest{Command: child, Timeout: 10 * time.Second}
			if tc.outcome != ShellCompleted {
				req.Command += "Start-Sleep 30"
			}
			if tc.outcome == ShellInterrupted {
				req.OnOutput = func(string) { cancel() }
			}
			result, err := executor.Run(ctx, req)
			if err != nil || result.Outcome != tc.outcome || result.StopUncertain {
				t.Fatalf("résultat=%+v erreur=%v", result, err)
			}
			pid, err := strconv.ParseUint(strings.TrimSpace(result.Output), 10, 32)
			if err != nil || pid == 0 {
				t.Fatalf("PID du descendant absent : %q", result.Output)
			}
			process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
			if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
				return // Le processus n’existe plus.
			}
			if err != nil {
				t.Fatal(err)
			}
			defer windows.CloseHandle(process)
			// Le job peut être vide avant que le handle du processus soit signalé :
			// l'arrêt complet prend quelques millisecondes. L'enfant dort 30 s,
			// donc une fuite réelle dépasse toujours ce délai.
			if state, err := windows.WaitForSingleObject(process, 5000); err != nil || state != windows.WAIT_OBJECT_0 {
				t.Fatalf("descendant %d encore actif : état=%d erreur=%v", pid, state, err)
			}
		})
	}
}
