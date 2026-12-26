package agent

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestShellNormalVsYOLOMode(t *testing.T) {
	for _, name := range []string{bashName, powershellName} {
		t.Run(name, func(t *testing.T) {
			launches := 0
			tool := NewShellTool(name, fakeShellExecutor{run: func(_ context.Context, req ShellRequest) (ShellResult, error) {
				launches++
				return ShellResult{Output: "RAN:" + req.Command + "\n"}, nil
			}}, "")
			selection, err := SelectTools([]Tool{tool}, nil)
			if err != nil {
				t.Fatal(err)
			}

			runTurn := func(cmd string, hooks ToolHooks) (string, error) {
				sends := 0
				var got string
				p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
					InferenceDispatched(ctx)
					sends++
					if sends == 1 {
						return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: name, Arguments: `{"command":"` + cmd + `"}`}}}
					}
					got = prompt.Messages[1].Batch.Exchanges[0].Output
					_, err := io.WriteString(out, "OK")
					return Usage{}, err
				})
				a := NewFromCatalog(p, "fictif")
				_, err := a.AskWithTools(t.Context(), NewConversation(), "Essai", io.Discard, selection, hooks)
				return got, err
			}

			asked := 0
			if _, err := runTurn("echo maki", ToolHooks{
				Mode: ToolModeNormal,
				Approve: func(ToolConsent) ToolDecision {
					asked++
					return ToolRefused
				},
			}); err == nil || asked != 1 || launches != 0 {
				t.Fatalf("mode normal refusé : err=%v asked=%d launches=%d", err, asked, launches)
			}

			asked = 0
			got, err := runTurn("echo maki", ToolHooks{
				Mode: ToolModeYOLO,
				Approve: func(ToolConsent) ToolDecision {
					asked++
					return ToolRefused
				},
			})
			if err != nil || asked != 0 || launches != 1 || !strings.Contains(got, "RAN:echo maki") {
				t.Fatalf("mode YOLO ASK : err=%v asked=%d launches=%d got=%q", err, asked, launches, got)
			}

			// ALLOW (pwd) reste servi directement sans démarrer le shell.
			got, err = runTurn("pwd", ToolHooks{Mode: ToolModeYOLO})
			if err != nil || launches != 1 || !strings.Contains(got, "/test/project") {
				t.Fatalf("mode YOLO ALLOW : err=%v launches=%d got=%q", err, launches, got)
			}
		})
	}
}

func TestYOLORespectsDisabledUnavailableInvalidAndCanceledCalls(t *testing.T) {
	launches := 0
	tool := NewShellTool(bashName, fakeShellExecutor{run: func(context.Context, ShellRequest) (ShellResult, error) {
		launches++
		return ShellResult{Output: "NEVER"}, nil
	}}, "")

	// Outil désactivé.
	empty := ""
	selection, err := SelectTools([]Tool{tool}, &empty)
	if err != nil {
		t.Fatal(err)
	}
	p := loopProvider(func(ctx context.Context, _ Prompt, _ io.Writer) (Usage, error) {
		InferenceDispatched(ctx)
		return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: bashName, Arguments: `{"command":"echo x"}`}}}
	})
	if _, err := NewFromCatalog(p, "fictif").AskWithTools(t.Context(), NewConversation(), "Essai", io.Discard, selection, ToolHooks{Mode: ToolModeYOLO}); err == nil {
		t.Fatal("outil désactivé exécuté en YOLO")
	}

	// Outil indisponible.
	unavailable := NewShellTool(bashName, nil, "absent")
	if _, err := runTool(t.Context(), unavailable, map[string]any{"command": "echo x", "timeout": 10}, "", ToolHooks{Mode: ToolModeYOLO}); err == nil {
		t.Fatal("outil indisponible exécuté en YOLO")
	}

	// Arguments invalides.
	if _, err := runTool(t.Context(), tool, map[string]any{"command": "   ", "timeout": 10}, "", ToolHooks{Mode: ToolModeYOLO}); err == nil {
		t.Fatal("commande invalide exécutée en YOLO")
	}

	// Contexte annulé avant lancement.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := runTool(ctx, tool, map[string]any{"command": "echo x", "timeout": 10}, "", ToolHooks{Mode: ToolModeYOLO}); err == nil {
		t.Fatal("appel annulé exécuté en YOLO")
	}

	if launches != 0 {
		t.Fatalf("%d exécutions inattendues", launches)
	}
}
