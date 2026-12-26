package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"
)

func batchReads(n int) []ToolCall {
	calls := make([]ToolCall, n)
	for i := range calls {
		calls[i] = ToolCall{CallID: fmt.Sprint(i), Name: "read", Arguments: fmt.Sprintf(`{"path":"%d.txt"}`, i)}
	}
	return calls
}

func simulatedBatchRead(t *testing.T, run func(context.Context, map[string]any) (string, error)) *ToolSelection {
	t.Helper()
	tool := readDefinition()
	tool.Unavailable = ""
	tool.Run = func(ctx context.Context, args map[string]any, _ ToolAuthorize) (string, error) {
		return run(ctx, args)
	}
	only := readName
	selection, err := SelectTools([]Tool{tool, lsDefinition()}, &only)
	if err != nil {
		t.Fatal(err)
	}
	return selection
}

func TestToolBatchBoundsAndOrder(t *testing.T) {
	for _, n := range []int{1, 2, 6, 8, 9} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			calls := batchReads(n)
			var events []string
			selection := simulatedBatchRead(t, func(_ context.Context, args map[string]any) (string, error) {
				path := args["path"].(string)
				events = append(events, path)
				return "extrait " + path, nil
			})
			p := loopProvider(func(_ context.Context, prompt Prompt, out io.Writer) (Usage, error) {
				events = append(events, "envoi")
				if len(events) == 1 {
					return Usage{}, &ToolRequests{Calls: calls}
				}
				if len(prompt.Messages) != 2 || prompt.Messages[1].Batch == nil || len(prompt.Messages[1].Batch.Exchanges) != n {
					t.Fatalf("lot absent en une seule demande : %+v", prompt.Messages)
				}
				for i, e := range prompt.Messages[1].Batch.Exchanges {
					if e.Call != calls[i] || e.Output != fmt.Sprintf("extrait %d.txt", i) {
						t.Fatalf("échange %d : %+v", i, e)
					}
				}
				_, err := io.WriteString(out, "Réponse finale")
				return Usage{}, err
			})
			next, err := runBatchTest(t, p, selection, ToolHooks{})
			if n == 9 {
				var rejected *ToolRequests
				if next != nil || !errors.As(err, &rejected) || !rejected.Overflow || len(events) != 1 {
					t.Fatalf("dépassement non bloqué : %v, %v", events, err)
				}
				return
			}
			want := []string{"envoi"}
			for i := range n {
				want = append(want, fmt.Sprintf("%d.txt", i))
			}
			want = append(want, "envoi")
			if err != nil || !slices.Equal(events, want) || next.LastToolResultCount() != n || len(next.UsageBeforeTools) != 1 {
				t.Fatalf("enchaînement : %v, %+v (%v)", events, next, err)
			}
		})
	}
}

func TestToolBatchWholeValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second ToolCall
		cause  error
	}{
		{"identifiant répété", ToolCall{CallID: "0", Name: "read", Arguments: `{"path":"second.txt"}`}, nil},
		{"non proposé", ToolCall{CallID: "1", Name: "ls", Arguments: `{"path":"."}`}, nil},
		{"arguments invalides", ToolCall{CallID: "1", Name: "read", Arguments: `{"path":true}`}, nil},
		{"hors racine", ToolCall{CallID: "1", Name: "read", Arguments: `{"path":"../second.txt"}`}, nil},
		{"flux non confirmé", batchReads(2)[1], io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			selection := simulatedBatchRead(t, func(context.Context, map[string]any) (string, error) {
				t.Fatal("le premier appel ne devait pas s’exécuter")
				return "", nil
			})
			p := loopProvider(func(_ context.Context, prompt Prompt, _ io.Writer) (Usage, error) {
				if len(prompt.Messages) != 1 {
					t.Fatal("requête de suivi inattendue")
				}
				return Usage{}, &ToolRequests{Calls: []ToolCall{batchReads(1)[0], tc.second}, Cause: tc.cause}
			})
			next, err := runBatchTest(t, p, selection, ToolHooks{})
			var rejected *ToolRequests
			if next != nil || !errors.As(err, &rejected) || len(rejected.Calls) != 2 || (tc.cause == nil && rejected.Calls[1].Problem == "") {
				t.Fatalf("demande non bloquée : %+v, %v", next, err)
			}
		})
	}
}

func TestToolBatchInterruptedBeforeOrDuringFollowUp(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(fmt.Sprint(during), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var ran, sends int
			selection := simulatedBatchRead(t, func(context.Context, map[string]any) (string, error) {
				ran++
				return "extrait fictif", nil
			})
			p := loopProvider(func(ctx context.Context, _ Prompt, _ io.Writer) (Usage, error) {
				sends++
				if sends == 1 {
					return Usage{}, &ToolRequests{Calls: batchReads(2)}
				}
				InferenceDispatched(ctx)
				cancel()
				return Usage{}, ctx.Err()
			})
			hooks := ToolHooks{Observe: func(ToolExecution) {
				if !during {
					cancel()
				}
			}}
			wantTransfer, wantSkipped, wantSends := ToolTransfer{Unsent: 1}, 1, 1
			if during {
				wantTransfer, wantSkipped, wantSends = ToolTransfer{Unconfirmed: 2}, 0, 2
			}
			a := NewFromCatalog(p, "fictif")
			next, err := a.AskWithTools(ctx, NewConversation(), "Lis", io.Discard, selection, hooks)
			var stopped *ToolTurnError
			if next != nil || !errors.Is(err, context.Canceled) || !errors.As(err, &stopped) || stopped.Transfer != wantTransfer ||
				len(stopped.Skipped) != wantSkipped || sends != wantSends || ran != wantSends {
				t.Fatalf("interruption : %d lectures, %d envois, %+v (%v)", ran, sends, stopped, err)
			}
		})
	}
}

func runBatchTest(t *testing.T, p loopProvider, tools *ToolSelection, hooks ToolHooks) (*Conversation, error) {
	t.Helper()
	a := NewFromCatalog(p, "fictif")
	current := NewConversation()
	next, err := a.AskWithTools(t.Context(), current, "Lis", io.Discard, tools, hooks)
	if len(current.Messages) != 0 {
		t.Fatal("le contexte initial a muté")
	}
	return next, err
}
