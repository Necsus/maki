package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type fakeShellExecutor struct {
	run func(context.Context, ShellRequest) (ShellResult, error)
}

func (fakeShellExecutor) LaunchDir() string { return "/test/project" }

func (f fakeShellExecutor) Run(ctx context.Context, req ShellRequest) (ShellResult, error) {
	return f.run(ctx, req)
}

func TestShellArgumentValidation(t *testing.T) {
	tool := NewShellTool(bashName, fakeShellExecutor{run: func(context.Context, ShellRequest) (ShellResult, error) {
		return ShellResult{Output: "ok\n"}, nil
	}}, "")
	if args := tool.parseArguments(`{"command":"echo ok"}`); args == nil || args["timeout"] != defaultShellTimeoutSec {
		t.Fatalf("défaut timeout manquant : %+v", args)
	}
	if args := tool.parseArguments(`{"command":"echo ok","timeout":12}`); args == nil || args["timeout"] != 12 {
		t.Fatalf("timeout explicite refusé : %+v", args)
	}
	for _, raw := range []string{
		`{}`, `{"command":123}`, `{"command":"echo ok","timeout":0}`,
		`{"command":"echo ok","timeout":601}`, `{"command":"echo ok","extra":true}`,
	} {
		if args := tool.parseArguments(raw); args != nil {
			t.Errorf("arguments invalides acceptés : %s", raw)
		}
	}
	for _, bad := range []string{"", "   \n\t ", "echo \x00", strings.Repeat("a", maxShellCommandBytes+1)} {
		if _, err := tool.Run(t.Context(), map[string]any{"command": bad, "timeout": 10}, func(ToolConsent) error {
			t.Fatal("demande d’accord pour une commande invalide")
			return nil
		}); !errors.Is(err, errShellInvalidCommand) {
			t.Errorf("commande invalide %q : err=%v", bad[:min(len(bad), 20)], err)
		}
	}
}

func TestShellOutputBufferTailAndUTF8(t *testing.T) {
	t.Run("plafond après conversion UTF-8", func(t *testing.T) {
		for _, unit := range []string{"\x00", "\xffa"} {
			buf := newShellOutputBuffer(nil)
			raw := strings.Repeat(unit, maxShellOutputBytes/2-4) + "fin\n"
			_, _ = buf.Write([]byte(raw))
			got := buf.snapshot()
			if !got.Truncated || !got.PartialLine || got.TotalBytes != int64(len(raw)) || got.KeptBytes != len(got.Output) || len(got.Output) > maxShellOutputBytes || !utf8.ValidString(got.Output) || !strings.HasSuffix(got.Output, "fin\n") {
				t.Fatalf("unité %q : tronquée=%v partielle=%v reçus=%d conservés=%d", unit, got.Truncated, got.PartialLine, got.TotalBytes, got.KeptBytes)
			}
		}
	})

	t.Run("troncature par nombre de lignes", func(t *testing.T) {
		buf := newShellOutputBuffer(nil)
		for i := 1; i <= maxShellOutputLines+150; i++ {
			fmt.Fprintf(buf, "ligne-%04d\n", i)
		}
		got := buf.snapshot()
		if !got.Truncated || got.PartialLine || got.TotalLines != maxShellOutputLines+150 || got.KeptLines != maxShellOutputLines {
			t.Fatalf("troncature lignes : %+v", got)
		}
		if strings.Contains(got.Output, "ligne-0001") || !strings.Contains(got.Output, fmt.Sprintf("ligne-%04d", maxShellOutputLines+150)) {
			t.Fatal("la fin des lignes n’a pas été conservée")
		}
	})

	t.Run("ligne géante UTF-8 sans couper de rune", func(t *testing.T) {
		buf := newShellOutputBuffer(nil)
		// Écrire des fragments décalés sur des runes multi-octets ("é" = 2 octets, "€" = 3 octets).
		chunk := []byte(strings.Repeat("é€", 4096))
		for range 12 {
			_, _ = buf.Write(chunk[:7])
			_, _ = buf.Write(chunk[7:])
		}
		got := buf.snapshot()
		if !got.Truncated || !got.PartialLine || got.KeptBytes > maxShellOutputBytes || !utf8.ValidString(got.Output) {
			t.Fatalf("troncature UTF-8 invalide : truncated=%v partial=%v kept=%d valid=%v",
				got.Truncated, got.PartialLine, got.KeptBytes, utf8.ValidString(got.Output))
		}
	})

	t.Run("octets invalides et NUL neutralisés", func(t *testing.T) {
		buf := newShellOutputBuffer(nil)
		_, _ = buf.Write([]byte("avant\x00\xffaprès\n"))
		got := buf.snapshot()
		if !utf8.ValidString(got.Output) || strings.ContainsRune(got.Output, 0) || !strings.Contains(got.Output, "avant") || !strings.Contains(got.Output, "après") {
			t.Fatalf("sortie non assainie : %q", got.Output)
		}
	})
}

func TestShellTwoSuccessiveCommandsInOneTurn(t *testing.T) {
	var launches int
	var progressSeen []string
	tool := NewShellTool(bashName, fakeShellExecutor{run: func(_ context.Context, req ShellRequest) (ShellResult, error) {
		launches++
		if req.OnOutput != nil {
			req.OnOutput("progression-intermediaire")
		}
		if launches == 1 {
			if req.Timeout != 15*time.Second {
				t.Errorf("timeout 1 = %v", req.Timeout)
			}
			return ShellResult{Output: "JETON_ETAPE_1\n"}, nil
		}
		return ShellResult{Output: "ETAPE_2:" + req.Command + "\n"}, nil
	}}, "")
	selection, err := SelectTools([]Tool{tool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []Prompt
	p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
		InferenceDispatched(ctx)
		prompts = append(prompts, prompt)
		switch len(prompts) {
		case 1:
			return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: bashName, Arguments: `{"command":"echo JETON_ETAPE_1","timeout":15}`}}}
		case 2:
			return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c2", Name: bashName, Arguments: `{"command":"echo suite-JETON_ETAPE_1"}`}}}
		default:
			_, err := io.WriteString(out, "Terminé.")
			return Usage{}, err
		}
	})
	a := NewFromCatalog(p, "fictif")
	conv, err := a.AskWithTools(t.Context(), NewConversation(), "Deux commandes", io.Discard, selection, ToolHooks{
		Approve:  func(ToolConsent) ToolDecision { return ToolApproved },
		Progress: func(tp ToolProgress) { progressSeen = append(progressSeen, tp.Output) },
	})
	if err != nil || launches != 2 || len(prompts) != 3 || !slices.Equal(progressSeen, []string{"", "progression-intermediaire", "", "progression-intermediaire"}) {
		t.Fatalf("err=%v launches=%d prompts=%d progress=%v", err, launches, len(prompts), progressSeen)
	}
	// Aucun fragment de progression en double dans les requêtes envoyées au modèle.
	lastMsg := prompts[2].Messages
	if len(lastMsg) != 3 || lastMsg[1].Batch == nil || lastMsg[2].Batch == nil {
		t.Fatalf("historique inattendu : %+v", lastMsg)
	}
	out1 := lastMsg[1].Batch.Exchanges[0].Output
	out2 := lastMsg[2].Batch.Exchanges[0].Output
	if !strings.Contains(out1, "JETON_ETAPE_1") || strings.Contains(out1, "progression-intermediaire") ||
		!strings.Contains(out2, "ETAPE_2:echo suite-JETON_ETAPE_1") || len(conv.Messages) != 4 {
		t.Fatalf("résultats inattendus : %q / %q", out1, out2)
	}
}

func TestShellAllowedInSequentialBatch(t *testing.T) {
	t.Run("executes in order with one approval per call", func(t *testing.T) {
		var events []string
		tool := NewShellTool(bashName, fakeShellExecutor{run: func(_ context.Context, req ShellRequest) (ShellResult, error) {
			events = append(events, "run:"+req.Command)
			return ShellResult{Output: "out:" + req.Command + "\n"}, nil
		}}, "")
		selection, err := SelectTools([]Tool{tool}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var prompts []Prompt
		p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
			InferenceDispatched(ctx)
			events = append(events, "send")
			prompts = append(prompts, prompt)
			if len(prompts) == 1 {
				return Usage{}, &ToolRequests{Calls: []ToolCall{
					{CallID: "c1", Name: bashName, Arguments: `{"command":"echo 1"}`},
					{CallID: "c2", Name: bashName, Arguments: `{"command":"echo 2"}`},
				}}
			}
			_, err := io.WriteString(out, "Terminé.")
			return Usage{}, err
		})
		a := NewFromCatalog(p, "fictif")
		conv, err := a.AskWithTools(t.Context(), NewConversation(), "Lot", io.Discard, selection, ToolHooks{
			Approve: func(c ToolConsent) ToolDecision {
				events = append(events, "approve:"+c.Scope.Command)
				return ToolApproved
			},
		})
		want := []string{"send", "approve:echo 1", "run:echo 1", "approve:echo 2", "run:echo 2", "send"}
		if err != nil || !slices.Equal(events, want) {
			t.Fatalf("events=%v want=%v err=%v", events, want, err)
		}
		if len(prompts) != 2 || len(prompts[1].Messages) != 2 || prompts[1].Messages[1].Batch == nil || len(prompts[1].Messages[1].Batch.Exchanges) != 2 {
			t.Fatalf("résultats de lot absents : %+v", prompts)
		}
		if conv.LastToolResultCount() != 2 || len(conv.UsageBeforeTools) != 1 || !conv.UsageBeforeTools[0].mutation {
			t.Fatalf("suivi du lot inattendu : %+v", conv)
		}
		if !strings.Contains(prompts[1].Messages[1].Batch.Exchanges[0].Output, "out:echo 1") ||
			!strings.Contains(prompts[1].Messages[1].Batch.Exchanges[1].Output, "out:echo 2") {
			t.Fatalf("ordre des sorties inattendu : %+v", prompts[1].Messages[1].Batch.Exchanges)
		}
	})

	t.Run("preflight rejects invalid command before any approval or launch", func(t *testing.T) {
		launches := 0
		tool := NewShellTool(bashName, fakeShellExecutor{run: func(context.Context, ShellRequest) (ShellResult, error) {
			launches++
			return ShellResult{}, nil
		}}, "")
		selection, err := SelectTools([]Tool{tool}, nil)
		if err != nil {
			t.Fatal(err)
		}
		p := loopProvider(func(ctx context.Context, _ Prompt, _ io.Writer) (Usage, error) {
			InferenceDispatched(ctx)
			return Usage{}, &ToolRequests{Calls: []ToolCall{
				{CallID: "c1", Name: bashName, Arguments: `{"command":"echo 1"}`},
				{CallID: "c2", Name: bashName, Arguments: `{"command":"   "}`},
			}}
		})
		a := NewFromCatalog(p, "fictif")
		hooks := ToolHooks{Approve: func(ToolConsent) ToolDecision {
			t.Fatal("demande d’accord avant rejet du lot")
			return ToolRefused
		}}
		if _, err := a.AskWithTools(t.Context(), NewConversation(), "Lot invalide", io.Discard, selection, hooks); err == nil || launches != 0 {
			t.Fatalf("lot invalide non bloqué : err=%v launches=%d", err, launches)
		}
	})

	t.Run("second shell refused stops batch without sending results", func(t *testing.T) {
		var launched []string
		approvals := 0
		tool := NewShellTool(bashName, fakeShellExecutor{run: func(_ context.Context, req ShellRequest) (ShellResult, error) {
			launched = append(launched, req.Command)
			return ShellResult{Output: "ok"}, nil
		}}, "")
		selection, err := SelectTools([]Tool{tool}, nil)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		p := loopProvider(func(ctx context.Context, _ Prompt, _ io.Writer) (Usage, error) {
			InferenceDispatched(ctx)
			calls++
			return Usage{}, &ToolRequests{Calls: []ToolCall{
				{CallID: "c1", Name: bashName, Arguments: `{"command":"echo 1"}`},
				{CallID: "c2", Name: bashName, Arguments: `{"command":"echo 2"}`},
			}}
		})
		a := NewFromCatalog(p, "fictif")
		conv, err := a.AskWithTools(t.Context(), NewConversation(), "Refus partiel", io.Discard, selection, ToolHooks{
			Approve: func(ToolConsent) ToolDecision {
				approvals++
				if approvals == 1 {
					return ToolApproved
				}
				return ToolRefused
			},
		})
		var turnErr *ToolTurnError
		if conv != nil || calls != 1 || !slices.Equal(launched, []string{"echo 1"}) || !errors.As(err, &turnErr) || turnErr.Transfer.Unsent != 1 {
			t.Fatalf("refus partiel inattendu : conv=%v calls=%d launched=%v err=%v", conv, calls, launched, err)
		}
	})

	t.Run("mixed read then shell marks batch as side effect", func(t *testing.T) {
		readTool := readDefinition()
		readTool.Unavailable = ""
		readTool.Run = func(context.Context, map[string]any, ToolAuthorize) (string, error) {
			return "contenu", nil
		}
		shellTool := NewShellTool(bashName, fakeShellExecutor{run: func(context.Context, ShellRequest) (ShellResult, error) {
			return ShellResult{Output: "shell-ok"}, nil
		}}, "")
		selection, err := SelectTools([]Tool{readTool, shellTool}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		step := 0
		p := loopProvider(func(ctx context.Context, _ Prompt, _ io.Writer) (Usage, error) {
			InferenceDispatched(ctx)
			step++
			if step == 1 {
				return Usage{}, &ToolRequests{Calls: []ToolCall{
					{CallID: "c1", Name: readName, Arguments: `{"path":"a.txt"}`},
					{CallID: "c2", Name: bashName, Arguments: `{"command":"echo ok"}`},
				}}
			}
			cancel()
			return Usage{}, context.Canceled
		})
		a := NewFromCatalog(p, "fictif")
		conv, err := a.AskWithTools(ctx, NewConversation(), "Mixte", io.Discard, selection, ToolHooks{
			Approve: func(ToolConsent) ToolDecision { return ToolApproved },
		})
		if err == nil || conv == nil || len(conv.UsageBeforeTools) != 1 || !conv.UsageBeforeTools[0].mutation {
			t.Fatalf("lot mixte avec shell non marqué comme effet de bord : conv=%+v err=%v", conv, err)
		}
	})
}

func TestShellOutcomesAndNoReplay(t *testing.T) {
	for _, tc := range []struct {
		name            string
		result          ShellResult
		runErr          error
		providerFail2   bool
		wantErr         bool
		wantInOutput    string
		wantSends       int
		wantContextKept bool
	}{
		{"code non nul", ShellResult{Output: "err\n", ExitCode: 2, Outcome: ShellCompleted}, nil, false, false, "exit code 2", 2, true},
		{"délai dépassé arrêté", ShellResult{Output: "partiel\n", Outcome: ShellTimedOut}, nil, false, false, "timed out after 5s (descendants stopped)", 2, true},
		{"délai dépassé arrêt incertain", ShellResult{Outcome: ShellTimedOut, StopUncertain: true}, nil, false, true, "", 1, false},
		{"interruption", ShellResult{Outcome: ShellInterrupted}, nil, false, true, "", 1, false},
		{"shell indisponible", ShellResult{}, errShellUnavailable, false, true, "", 1, false},
		{"erreur fournisseur sans rejeu", ShellResult{Output: "fait\n"}, nil, true, true, "", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			launches, sends := 0, 0
			tool := NewShellTool(bashName, fakeShellExecutor{run: func(context.Context, ShellRequest) (ShellResult, error) {
				launches++
				return tc.result, tc.runErr
			}}, "")
			selection, err := SelectTools([]Tool{tool}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var gotOutput string
			p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
				InferenceDispatched(ctx)
				sends++
				if sends == 1 {
					return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: bashName, Arguments: `{"command":"test","timeout":5}`}}}
				}
				gotOutput = prompt.Messages[1].Batch.Exchanges[0].Output
				if tc.providerFail2 {
					return Usage{}, io.ErrUnexpectedEOF
				}
				_, err := io.WriteString(out, "OK")
				return Usage{}, err
			})
			a := NewFromCatalog(p, "fictif")
			conv, err := a.AskWithTools(t.Context(), NewConversation(), "Essai", io.Discard, selection, ToolHooks{
				Approve: func(ToolConsent) ToolDecision { return ToolApproved },
			})
			if (err != nil) != tc.wantErr || launches != 1 || sends != tc.wantSends {
				t.Fatalf("err=%v (wantErr=%v), launches=%d, sends=%d (want %d)", err, tc.wantErr, launches, sends, tc.wantSends)
			}
			if tc.wantInOutput != "" && !strings.Contains(gotOutput, tc.wantInOutput) {
				t.Fatalf("sortie %q sans %q", gotOutput, tc.wantInOutput)
			}
			if tc.wantContextKept && conv == nil || !tc.wantContextKept && conv != nil {
				t.Fatalf("contexte=%v, attendu conservé=%v", conv != nil, tc.wantContextKept)
			}
		})
	}
}

func TestShellUnavailableNeverOfferedEvenIfSelected(t *testing.T) {
	tool := NewShellTool(bashName, nil, "shell indisponible")
	opt := bashName
	selection, err := SelectTools([]Tool{tool}, &opt)
	if err != nil {
		t.Fatal(err)
	}
	a := &Agent{}
	a.capabilities.Store(&ModelCapabilities{Tools: ToolsSupported})
	if defs := selection.Definitions(a); len(defs) != 0 {
		t.Fatalf("bash proposé alors qu’indisponible : %+v", defs)
	}
	status := selection.Status(a, "")
	if len(status) != 1 || !strings.Contains(status[0], "shell indisponible") {
		t.Fatalf("motif local absent : %v", status)
	}
}

func TestPowerShellToolContract(t *testing.T) {
	var gotCmd string
	tool := NewShellTool(powershellName, fakeShellExecutor{
		run: func(_ context.Context, req ShellRequest) (ShellResult, error) {
			gotCmd = req.Command
			return ShellResult{Output: "PS_OK\n"}, nil
		},
	}, "")
	args := tool.parseArguments(`{"command":"Write-Output PS_OK"}`)
	if args == nil || args["timeout"] != defaultShellTimeoutSec {
		t.Fatalf("arguments powershell invalides : %+v", args)
	}
	out, err := tool.Run(t.Context(), args, func(ToolConsent) error { return nil })
	if err != nil || gotCmd != "Write-Output PS_OK" || !strings.Contains(out, "PS_OK") {
		t.Fatalf("powershell : out=%q err=%v", out, err)
	}
}
