package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestEditTurnStopsAfterOneMutation(t *testing.T) {
	checkMutationTurn(t, editDefinition(), `{"path":"synthetic.go","old_text":"ancien","new_text":"nouveau"}`, editApplied)
}

func TestWriteTurnStopsAfterOneMutation(t *testing.T) {
	checkMutationTurn(t, writeDefinition(), `{"path":"synthetic.go","operation":"replace","content":"nouveau"}`, writeApplied)
}

func checkMutationTurn(t *testing.T, definition Tool, arguments, status string) {
	t.Helper()
	for _, mode := range []string{"réponse", "appel à la relance", "erreur de relance", "annulation après écriture", "lot interdit"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "synthetic.go")
			if err := os.WriteFile(path, []byte("ancien"), 0600); err != nil {
				t.Fatal(err)
			}
			tool := definition
			tool.Unavailable = ""
			var writes, sends int
			tool.mutate = func(context.Context, map[string]any, ToolAuthorize) (MutationResult, error) {
				writes++
				return MutationResult{Preview: `- "ancien"` + "\n" + `+ "nouveau"`, status: status}, os.WriteFile(path, []byte("nouveau"), 0600)
			}
			selection, err := SelectTools([]Tool{tool}, nil)
			if err != nil {
				t.Fatal(err)
			}
			call := ToolCall{CallID: "c1", Name: tool.Name, Arguments: arguments}
			second := ToolCall{CallID: "c2", Name: call.Name, Arguments: call.Arguments}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
				InferenceDispatched(ctx)
				sends++
				if sends == 1 {
					calls := []ToolCall{call}
					if mode == "lot interdit" {
						calls = append(calls, second)
					}
					return Usage{}, &ToolRequests{Calls: calls}
				}
				if sends != 2 || len(prompt.Messages) != 2 || prompt.Messages[1].Batch == nil ||
					len(prompt.Messages[1].Batch.Exchanges) != 1 || prompt.Messages[1].Batch.Exchanges[0] != (ToolExchange{call, status}) {
					t.Fatalf("relance : %+v", prompt)
				}
				switch mode {
				case "appel à la relance":
					return Usage{}, &ToolRequests{Calls: []ToolCall{second}}
				case "erreur de relance":
					return Usage{}, io.ErrUnexpectedEOF
				default:
					_, err := io.WriteString(out, "Réponse finale")
					return Usage{}, err
				}
			})
			a := NewFromCatalog(p, "fictif")
			current := NewConversation()
			next, err := a.AskWithTools(ctx, current, "Applique le plan", io.Discard, selection, ToolHooks{Observe: func(e ToolExecution) {
				if e.Mutation == nil || e.Mutation.Preview == "" {
					t.Fatal("comparaison locale absente")
				}
				if mode == "annulation après écriture" {
					cancel()
				}
			}})
			data, fileErr := os.ReadFile(path)
			if mode == "lot interdit" {
				if err == nil || next != nil || sends != 1 || writes != 0 || fileErr != nil || string(data) != "ancien" {
					t.Fatalf("lot non bloqué : %v, %d envois, %d écritures", err, sends, writes)
				}
				return
			}
			if next == nil || len(current.Messages) != 0 || (err == nil) != (mode == "réponse") || writes != 1 || fileErr != nil || string(data) != "nouveau" {
				t.Fatalf("perte de contexte ou seconde écriture : %v, %d écritures, %s", err, writes, data)
			}
			wantSends, wantMessages := 2, 2
			if mode == "annulation après écriture" {
				wantSends = 1
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			}
			if mode == "réponse" {
				wantMessages++
			}
			if sends != wantSends || len(next.Messages) != wantMessages || next.Messages[1].Batch.Exchanges[0].Output != status {
				t.Fatalf("état après édition : %d envois, %+v", sends, next)
			}
			checkMutationHistoryOnOtherProvider(t, next, status)
		})
	}
}

func checkMutationHistoryOnOtherProvider(t *testing.T, previous *Conversation, status string) {
	t.Helper()
	p := loopProvider(func(_ context.Context, prompt Prompt, _ io.Writer) (Usage, error) {
		if len(prompt.Tools) != 0 || prompt.HasToolHistory() || len(prompt.Messages) != len(previous.Messages)+2 ||
			prompt.Messages[2].Content != "Données renvoyées par l’outil lors d’un tour précédent :\n"+status {
			t.Fatalf("historique après changement de fournisseur : %+v", prompt)
		}
		return Usage{}, nil
	})
	a := NewFromCatalog(p, "autre")
	if _, err := a.Ask(t.Context(), previous, "Récapitule", io.Discard); err != nil {
		t.Fatal(err)
	}
}
