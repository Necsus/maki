package agent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestShellAsksBeforeProgressAndRunsExactCommand(t *testing.T) {
	for _, name := range []string{bashName, powershellName} {
		commands := []string{
			"pwd ", " pwd", "PWD", "pwd -P", "pwd # comment", "pwd; echo suite", "pwd | echo suite",
			"pwd > sortie", "echo $(pwd)", "pwd\n", "pwd\necho suite", "pwd\t", "echo \x1b[31m",
			"ls", "git status", "rm -rf /", "get-location", "Get-Location ",
		}
		if name == bashName {
			commands = append(commands, "Get-Location")
		}
		for _, command := range commands {
			var steps []string
			tool := NewShellTool(name, fakeShellExecutor{run: func(_ context.Context, req ShellRequest) (ShellResult, error) {
				steps = append(steps, "run")
				if req.Command != command || req.Timeout != 9*time.Second {
					t.Fatalf("commande modifiée : %+v", req)
				}
				return ShellResult{Output: "ok"}, nil
			}}, "")
			args := map[string]any{"command": command, "timeout": 9}
			_, err := runTool(t.Context(), tool, args, "", ToolHooks{
				Approve: func(c ToolConsent) ToolDecision {
					steps = append(steps, "ask")
					want := ToolScope{Tool: name, Path: "/test/project", Command: command, TimeoutSec: 9}
					if c.Scope != want {
						t.Fatalf("accord : %+v, attendu %+v", c.Scope, want)
					}
					return ToolApproved
				},
				Progress: func(ToolProgress) { steps = append(steps, "progress") },
			})
			if err != nil || !slices.Equal(steps, []string{"ask", "progress", "run"}) {
				t.Errorf("%s %q : %v, %v", name, command, steps, err)
			}
		}
	}
}

func TestShellWithoutApprovalNeverStarts(t *testing.T) {
	for _, name := range []string{bashName, powershellName} {
		tool := NewShellTool(name, fakeShellExecutor{run: func(context.Context, ShellRequest) (ShellResult, error) {
			t.Fatal("exécution sans accord")
			return ShellResult{}, nil
		}}, "")
		args := tool.parseArguments(`{"command":"pwd; echo suite"}`)
		if out, err := tool.Run(t.Context(), args, nil); err == nil || out != "" {
			t.Fatal("exécution sans interface")
		}
		ctx, cancel := context.WithCancel(t.Context())
		for _, tc := range []struct {
			approve func(ToolConsent) ToolDecision
			reason  string
		}{
			{nil, "Approval unavailable"},
			{func(ToolConsent) ToolDecision { return ToolRefused }, "Approval denied"},
			{func(ToolConsent) ToolDecision { cancel(); return ToolApproved }, "context canceled"},
		} {
			var event ToolExecution
			out, err := runTool(ctx, tool, args, "", ToolHooks{
				Approve:  tc.approve,
				Observe:  func(e ToolExecution) { event = e },
				Progress: func(ToolProgress) { t.Fatal("progression sans accord") },
			})
			if err == nil || !strings.Contains(err.Error(), tc.reason) || out != "" || !event.Refused || event.Output != "" {
				t.Fatalf("%s : %q, %v, %+v", name, out, err, event)
			}
		}
		cancel()
	}
}

func TestDirectShellQueryStillRequiresAValidCall(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, name := range []string{bashName, powershellName} {
		tool := NewShellTool(name, fakeShellExecutor{}, "")
		args := tool.parseArguments(`{"command":"pwd"}`)
		if out, err := tool.Run(ctx, args, nil); !errors.Is(err, context.Canceled) || out != "" {
			t.Fatalf("appel annulé : %q, %v", out, err)
		}
		if out, err := tool.Run(t.Context(), map[string]any{"command": "pwd", "timeout": 0}, nil); !errors.Is(err, errShellInvalidCommand) || out != "" {
			t.Fatalf("délai invalide : %q, %v", out, err)
		}
		for _, unavailable := range []Tool{NewShellTool(name, fakeShellExecutor{}, "missing"), NewShellTool(name, nativeShell{}, "")} {
			if out, err := unavailable.Run(t.Context(), args, nil); !errors.Is(err, errShellUnavailable) || out != "" {
				t.Fatalf("outil indisponible : %q, %v", out, err)
			}
		}
	}
}
