package agent

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

type fakeClock struct{ now time.Time }

func newFakeClock() *fakeClock               { return &fakeClock{now: time.Unix(1000, 0)} }
func (c *fakeClock) Now() time.Time          { return c.now }
func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func TestInferenceFirstTextAndDurationTiming(t *testing.T) {
	for _, tc := range []struct {
		name   string
		chunks []string
	}{
		{name: "un fragment", chunks: []string{"Bonjour"}},
		{name: "plusieurs fragments", chunks: []string{"", " ", "Bon", "jour"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := newFakeClock()
			p := loopProvider(func(ctx context.Context, _ Prompt, out io.Writer) (Usage, error) {
				InferenceDispatched(ctx)
				clock.Advance(300 * time.Millisecond)
				for i, chunk := range tc.chunks {
					if i == len(tc.chunks)-1 && len(tc.chunks) > 1 {
						clock.Advance(10 * time.Millisecond)
					}
					if _, err := io.WriteString(out, chunk); err != nil {
						return Usage{}, err
					}
				}
				elapsed := 300 * time.Millisecond
				if len(tc.chunks) > 1 {
					elapsed += 10 * time.Millisecond
				}
				clock.Advance(2*time.Second - elapsed)
				output := 80
				return Usage{Output: &output}, nil
			})
			a := NewFromCatalog(p, "fictif")
			var inference Inference
			ctx := WithClock(t.Context(), clock.Now)
			ctx = ObserveInferences(ctx, func(in Inference) { inference = in })
			if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, nil, ToolHooks{}); err != nil {
				t.Fatal(err)
			}
			if !inference.Attempted || !inference.Confirmed || inference.FirstText == nil ||
				*inference.FirstText != 300*time.Millisecond || inference.Duration == nil || *inference.Duration != 2*time.Second {
				t.Fatalf("mesures : %+v", inference)
			}
		})
	}
}

func TestInferenceTimingIgnoresWhitespace(t *testing.T) {
	clock := newFakeClock()
	p := loopProvider(func(ctx context.Context, _ Prompt, out io.Writer) (Usage, error) {
		InferenceDispatched(ctx)
		clock.Advance(100 * time.Millisecond)
		if _, err := io.WriteString(out, " \n"); err != nil {
			return Usage{}, err
		}
		clock.Advance(200 * time.Millisecond)
		if _, err := io.WriteString(out, "texte"); err != nil {
			return Usage{}, err
		}
		clock.Advance(300 * time.Millisecond)
		return Usage{}, nil
	})
	a := NewFromCatalog(p, "fictif")
	var inference Inference
	ctx := WithClock(t.Context(), clock.Now)
	ctx = ObserveInferences(ctx, func(in Inference) { inference = in })
	if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, nil, ToolHooks{}); err != nil {
		t.Fatal(err)
	}
	if inference.FirstText == nil || *inference.FirstText != 300*time.Millisecond ||
		inference.Duration == nil || *inference.Duration != 600*time.Millisecond {
		t.Fatalf("mesures : %+v", inference)
	}
}

func TestInferenceToolCallWithoutTextAndInterruption(t *testing.T) {
	t.Run("outil sans texte", func(t *testing.T) {
		clock := newFakeClock()
		p := loopProvider(func(ctx context.Context, _ Prompt, out io.Writer) (Usage, error) {
			InferenceDispatched(ctx)
			clock.Advance(500 * time.Millisecond)
			return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: "inconnu", Arguments: "{}"}}}
		})
		a := NewFromCatalog(p, "fictif")
		var inference Inference
		ctx := WithClock(t.Context(), clock.Now)
		ctx = ObserveInferences(ctx, func(in Inference) { inference = in })
		_, _, err := a.chat(ctx, Prompt{}, io.Discard)
		var requests *ToolRequests
		if err == nil || !errors.As(err, &requests) {
			t.Fatalf("erreur attendue : %v", err)
		}
		if inference.FirstText != nil || inference.Duration == nil ||
			*inference.Duration != 500*time.Millisecond || !inference.Confirmed {
			t.Fatalf("mesures : %+v", inference)
		}
	})
	t.Run("interruption après premier fragment", func(t *testing.T) {
		clock := newFakeClock()
		p := loopProvider(func(ctx context.Context, _ Prompt, out io.Writer) (Usage, error) {
			InferenceDispatched(ctx)
			clock.Advance(300 * time.Millisecond)
			if _, err := io.WriteString(out, "partiel"); err != nil {
				return Usage{}, err
			}
			clock.Advance(500 * time.Millisecond)
			return Usage{}, context.Canceled
		})
		a := NewFromCatalog(p, "fictif")
		var inference Inference
		ctx := WithClock(t.Context(), clock.Now)
		ctx = ObserveInferences(ctx, func(in Inference) { inference = in })
		_, _, _ = a.chat(ctx, Prompt{}, io.Discard)
		if inference.FirstText == nil || *inference.FirstText != 300*time.Millisecond ||
			inference.Duration != nil || inference.Confirmed {
			t.Fatalf("mesures : %+v", inference)
		}
	})
	t.Run("durée nulle", func(t *testing.T) {
		p := loopProvider(func(ctx context.Context, _ Prompt, out io.Writer) (Usage, error) {
			InferenceDispatched(ctx)
			if _, err := io.WriteString(out, "ok"); err != nil {
				return Usage{}, err
			}
			return Usage{}, nil
		})
		a := NewFromCatalog(p, "fictif")
		var inference Inference
		ctx := WithClock(t.Context(), newFakeClock().Now)
		ctx = ObserveInferences(ctx, func(in Inference) { inference = in })
		if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, nil, ToolHooks{}); err != nil {
			t.Fatal(err)
		}
		if inference.Duration == nil || *inference.Duration != 0 || inference.FirstText == nil || *inference.FirstText != 0 {
			t.Fatalf("mesures : %+v", inference)
		}
	})
}

func TestRunToolObservationApprovalTimingAndBytes(t *testing.T) {
	clock := newFakeClock()
	tool := Tool{
		ToolDefinition: ToolDefinition{Name: "echo_test", Description: "test", Parameters: map[string]ToolParameter{"v": {Type: "string"}}},
		Run: func(ctx context.Context, _ map[string]any, authorize ToolAuthorize) (string, error) {
			if err := authorize(ToolConsent{Warning: "test"}); err != nil {
				return "", err
			}
			clock.Advance(20 * time.Millisecond)
			return "é", nil
		},
	}
	report := &TurnReport{}
	ctx := withTurnReport(WithClock(t.Context(), clock.Now), report)
	out, err := runTool(ctx, tool, map[string]any{"v": "x"}, "{}", ToolHooks{
		Approve: func(ToolConsent) ToolDecision {
			clock.Advance(100 * time.Millisecond)
			return ToolApproved
		},
	})
	if err != nil || out != "é" {
		t.Fatalf("exécution : %q, %v", out, err)
	}
	if len(report.Steps) != 1 || report.Steps[0].Tool == nil {
		t.Fatalf("notation absente : %+v", report.Steps)
	}
	rec := report.Steps[0].Tool
	if rec.Name != "echo_test" || rec.Rule != ToolRuleApprovalOnce || rec.Outcome != ToolOutcomeSucceeded ||
		rec.ApprovalWait == nil || *rec.ApprovalWait != 100*time.Millisecond ||
		rec.Execution == nil || *rec.Execution != 20*time.Millisecond ||
		rec.ResultBytes != 2 || rec.ResultEmpty || rec.Truncated || rec.Delivery != DeliveryNotSent {
		t.Fatalf("notation : %+v", rec)
	}
}

func TestRunToolObservationRefusedAutomaticAndYOLO(t *testing.T) {
	tool := Tool{
		ToolDefinition: ToolDefinition{Name: "read", Description: "test", Parameters: map[string]ToolParameter{"v": {Type: "string"}}},
		Run: func(ctx context.Context, _ map[string]any, authorize ToolAuthorize) (string, error) {
			if err := authorize(ToolConsent{Scope: ToolScope{Tool: "read", Path: "/outside", Outside: true}}); err != nil {
				return "", err
			}
			return "ok", nil
		},
	}
	t.Run("refus", func(t *testing.T) {
		clock := newFakeClock()
		report := &TurnReport{}
		var observed ToolExecution
		ctx := withTurnReport(WithClock(t.Context(), clock.Now), report)
		_, err := runTool(ctx, tool, map[string]any{"v": "x"}, "{}", ToolHooks{
			Approve: func(ToolConsent) ToolDecision {
				clock.Advance(40 * time.Millisecond)
				return ToolRefused
			},
			Observe: func(e ToolExecution) { observed = e },
		})
		if err == nil || !observed.Refused {
			t.Fatalf("refus attendu : %v, %+v", err, observed)
		}
		rec := report.Steps[0].Tool
		if rec.Rule != ToolRuleRefused || rec.Outcome != ToolOutcomeNotExecuted ||
			rec.ApprovalWait == nil || *rec.ApprovalWait != 40*time.Millisecond ||
			rec.Execution != nil || rec.ResultBytes != 0 {
			t.Fatalf("notation : %+v", rec)
		}
	})
	t.Run("YOLO", func(t *testing.T) {
		clock := newFakeClock()
		report := &TurnReport{}
		ctx := withTurnReport(WithClock(t.Context(), clock.Now), report)
		if _, err := runTool(ctx, tool, map[string]any{"v": "x"}, "{}", ToolHooks{Mode: ToolModeYOLO}); err != nil {
			t.Fatal(err)
		}
		rec := report.Steps[0].Tool
		if rec.Rule != ToolRuleYOLO || rec.Outcome != ToolOutcomeSucceeded || rec.ApprovalWait != nil ||
			rec.Execution == nil || *rec.Execution != 0 {
			t.Fatalf("notation : %+v", rec)
		}
	})
	t.Run("automatique", func(t *testing.T) {
		clock := newFakeClock()
		report := &TurnReport{}
		ctx := withTurnReport(WithClock(t.Context(), clock.Now), report)
		auto := Tool{
			ToolDefinition: ToolDefinition{Name: "read", Description: "test", Parameters: map[string]ToolParameter{"v": {Type: "string"}}},
			Run: func(context.Context, map[string]any, ToolAuthorize) (string, error) {
				clock.Advance(7 * time.Millisecond)
				return "", nil
			},
		}
		if _, err := runTool(ctx, auto, map[string]any{"v": "x"}, "{}", ToolHooks{}); err != nil {
			t.Fatal(err)
		}
		rec := report.Steps[0].Tool
		if rec.Rule != ToolRuleAutomatic || rec.Outcome != ToolOutcomeSucceeded || rec.ApprovalWait != nil ||
			rec.Execution == nil || *rec.Execution != 7*time.Millisecond || !rec.ResultEmpty || rec.ResultBytes != 0 {
			t.Fatalf("notation : %+v", rec)
		}
	})
}

type promptSequence struct {
	fn   func(context.Context, int, Prompt, io.Writer) (Usage, error)
	call int
}

func (p *promptSequence) CheckModel(context.Context, string) (ModelCapabilities, error) {
	return ModelCapabilities{Tools: ToolsSupported}, nil
}

func (p *promptSequence) Chat(ctx context.Context, _ string, prompt Prompt, out io.Writer) (Usage, error) {
	p.call++
	return p.fn(ctx, p.call, prompt, out)
}

func testEchoTool(run func(context.Context, map[string]any, ToolAuthorize) (string, error)) Tool {
	return Tool{
		ToolDefinition: ToolDefinition{Name: "echo_test", Description: "test", Parameters: map[string]ToolParameter{"v": {Type: "string"}}},
		Run:            run,
	}
}

func TestTurnReportCompleteNotEvaluatedAndFailures(t *testing.T) {
	t.Run("succès et livraison confirmée", func(t *testing.T) {
		tool := testEchoTool(func(context.Context, map[string]any, ToolAuthorize) (string, error) {
			return "ok", nil
		})
		opt := "echo_test"
		selection, err := SelectTools([]Tool{tool}, &opt)
		if err != nil {
			t.Fatal(err)
		}
		var reports []TurnReport
		ctx := ObserveTurn(t.Context(), func(r TurnReport) { reports = append(reports, r) })
		provider := &promptSequence{}
		provider.fn = func(callCtx context.Context, call int, _ Prompt, out io.Writer) (Usage, error) {
			InferenceDispatched(callCtx)
			if call == 1 {
				return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: "echo_test", Arguments: `{"v":"x"}`}}}
			}
			_, err := io.WriteString(out, "fini")
			return Usage{}, err
		}
		a := NewFromCatalog(provider, "fictif")
		if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, selection, ToolHooks{}); err != nil {
			t.Fatal(err)
		}
		if len(reports) != 1 || reports[0].Stop != StopComplete {
			t.Fatalf("bilan : %+v", reports)
		}
		if len(reports[0].Steps) != 3 || reports[0].Steps[0].Inference == nil ||
			reports[0].Steps[1].Tool == nil || reports[0].Steps[2].Inference == nil {
			t.Fatalf("étapes : %+v", reports[0].Steps)
		}
		rec := reports[0].Steps[1].Tool
		if rec.Rule != ToolRuleAutomatic || rec.Outcome != ToolOutcomeSucceeded ||
			rec.Delivery != DeliveryConfirmed || rec.ResultBytes != 2 {
			t.Fatalf("outil : %+v", rec)
		}
	})
	t.Run("appel inconnu non évalué", func(t *testing.T) {
		var reports []TurnReport
		ctx := ObserveTurn(t.Context(), func(r TurnReport) { reports = append(reports, r) })
		provider := &promptSequence{fn: func(callCtx context.Context, _ int, _ Prompt, _ io.Writer) (Usage, error) {
			InferenceDispatched(callCtx)
			return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: "outil_inconnu", Arguments: "{}"}}}
		}}
		a := NewFromCatalog(provider, "fictif")
		if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, nil, ToolHooks{}); err == nil {
			t.Fatal("arrêt attendu")
		}
		if len(reports) != 1 || reports[0].Stop != StopLocalError || len(reports[0].Steps) != 2 ||
			reports[0].Steps[1].Tool == nil || reports[0].Steps[1].Tool.Name != "outil_inconnu" ||
			reports[0].Steps[1].Tool.Rule != ToolRuleNotEvaluated ||
			reports[0].Steps[1].Tool.Outcome != ToolOutcomeNotExecuted {
			t.Fatalf("bilan : %+v", reports)
		}
	})
	t.Run("refus d'accord", func(t *testing.T) {
		tool := testEchoTool(func(ctx context.Context, _ map[string]any, authorize ToolAuthorize) (string, error) {
			if err := authorize(ToolConsent{Warning: "accord requis"}); err != nil {
				return "", err
			}
			return "ok", nil
		})
		opt := "echo_test"
		selection, err := SelectTools([]Tool{tool}, &opt)
		if err != nil {
			t.Fatal(err)
		}
		var reports []TurnReport
		ctx := ObserveTurn(t.Context(), func(r TurnReport) { reports = append(reports, r) })
		provider := &promptSequence{fn: func(callCtx context.Context, _ int, _ Prompt, _ io.Writer) (Usage, error) {
			InferenceDispatched(callCtx)
			return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: "echo_test", Arguments: `{"v":"x"}`}}}
		}}
		a := NewFromCatalog(provider, "fictif")
		if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, selection, ToolHooks{
			Approve: func(ToolConsent) ToolDecision { return ToolRefused },
		}); err == nil {
			t.Fatal("refus attendu")
		}
		if len(reports) != 1 || reports[0].Stop != StopApprovalRefused || len(reports[0].Steps) < 2 {
			t.Fatalf("bilan : %+v", reports)
		}
		rec := reports[0].Steps[1].Tool
		if rec.Rule != ToolRuleRefused || rec.Outcome != ToolOutcomeNotExecuted || rec.Delivery != DeliveryNotSent {
			t.Fatalf("outil : %+v", rec)
		}
	})
	t.Run("échec fournisseur après exécution", func(t *testing.T) {
		tool := testEchoTool(func(context.Context, map[string]any, ToolAuthorize) (string, error) {
			return "ok", nil
		})
		opt := "echo_test"
		selection, err := SelectTools([]Tool{tool}, &opt)
		if err != nil {
			t.Fatal(err)
		}
		var reports []TurnReport
		ctx := ObserveTurn(t.Context(), func(r TurnReport) { reports = append(reports, r) })
		provider := &promptSequence{}
		provider.fn = func(callCtx context.Context, call int, _ Prompt, _ io.Writer) (Usage, error) {
			InferenceDispatched(callCtx)
			if call == 1 {
				return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: "echo_test", Arguments: `{"v":"x"}`}}}
			}
			return Usage{}, errors.New("flux interrompu")
		}
		a := NewFromCatalog(provider, "fictif")
		if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, selection, ToolHooks{}); err == nil {
			t.Fatal("échec attendu")
		}
		if len(reports) != 1 || reports[0].Stop != StopProviderErrorAfterExecution || len(reports[0].Steps) < 2 {
			t.Fatalf("bilan : %+v", reports)
		}
		rec := reports[0].Steps[1].Tool
		if rec.Outcome != ToolOutcomeSucceeded || rec.Delivery != DeliveryUnconfirmed {
			t.Fatalf("outil : %+v", rec)
		}
	})
	t.Run("troncature shell structurée", func(t *testing.T) {
		tool := NewShellTool(bashName, fakeShellExecutor{run: func(context.Context, ShellRequest) (ShellResult, error) {
			return ShellResult{Output: "a\nb\n", Truncated: true, KeptLines: 1, TotalLines: 10, KeptBytes: 4}, nil
		}}, "")
		report := &TurnReport{}
		ctx := withTurnReport(t.Context(), report)
		out, err := runTool(ctx, tool, map[string]any{"command": "commande fictive", "timeout": 5}, "", ToolHooks{
			Approve: func(ToolConsent) ToolDecision { return ToolApproved },
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := report.Steps[0].Tool
		if rec.Outcome != ToolOutcomeSucceeded || !rec.Truncated || rec.ResultBytes != len(out) {
			t.Fatalf("outil : %+v", rec)
		}
	})
	t.Run("troncature structurée", func(t *testing.T) {
		tool := testEchoTool(func(ctx context.Context, _ map[string]any, _ ToolAuthorize) (string, error) {
			markToolResultTruncated(ctx)
			return "extrait tronqué", nil
		})
		opt := "echo_test"
		selection, err := SelectTools([]Tool{tool}, &opt)
		if err != nil {
			t.Fatal(err)
		}
		var reports []TurnReport
		ctx := ObserveTurn(t.Context(), func(r TurnReport) { reports = append(reports, r) })
		provider := &promptSequence{}
		provider.fn = func(callCtx context.Context, call int, _ Prompt, out io.Writer) (Usage, error) {
			InferenceDispatched(callCtx)
			if call == 1 {
				return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: "echo_test", Arguments: `{"v":"x"}`}}}
			}
			_, err := io.WriteString(out, "fini")
			return Usage{}, err
		}
		a := NewFromCatalog(provider, "fictif")
		if _, err := a.AskWithTools(ctx, NewConversation(), "question", io.Discard, selection, ToolHooks{}); err != nil {
			t.Fatal(err)
		}
		rec := reports[0].Steps[1].Tool
		if !rec.Truncated || rec.ResultBytes != len("extrait tronqué") {
			t.Fatalf("outil : %+v", rec)
		}
	})
}

func TestTurnReportDoesNotCountHistoryAsExecution(t *testing.T) {
	conversation := NewConversation()
	conversation.Messages = []Message{
		{Role: "user", Content: "ancienne question"},
		{Batch: &ToolBatch{Exchanges: []ToolExchange{{
			Call:   ToolCall{CallID: "old", Name: "read", Arguments: `{"path":"ancien.txt"}`},
			Output: "ancien résultat",
		}}}},
	}
	var reports []TurnReport
	ctx := ObserveTurn(t.Context(), func(r TurnReport) { reports = append(reports, r) })
	provider := &promptSequence{}
	provider.fn = func(callCtx context.Context, _ int, _ Prompt, out io.Writer) (Usage, error) {
		InferenceDispatched(callCtx)
		_, err := io.WriteString(out, "nouvelle réponse")
		return Usage{}, err
	}
	a := NewFromCatalog(provider, "fictif")
	if _, err := a.AskWithTools(ctx, conversation, "nouvelle question", io.Discard, nil, ToolHooks{}); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].Stop != StopComplete || len(reports[0].Steps) != 1 ||
		reports[0].Steps[0].Inference == nil {
		t.Fatalf("reprise historique comptée comme exécution : %+v", reports)
	}
}
