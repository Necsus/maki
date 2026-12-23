package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"
)

type loopProvider func(context.Context, Prompt, io.Writer) (Usage, error)

func (loopProvider) CheckModel(context.Context, string) (ModelCapabilities, error) {
	return ModelCapabilities{Tools: ToolsSupported}, nil
}

func (p loopProvider) Chat(ctx context.Context, _ string, prompt Prompt, out io.Writer) (Usage, error) {
	return p(ctx, prompt, out)
}

func TestToolLoopAccessAndSendOrder(t *testing.T) {
	first := ToolCall{CallID: "c1", Name: "read", Arguments: `{"path":"a.txt"}`}
	second := ToolCall{CallID: "c2", Name: "read", Arguments: `{"path":"b.txt"}`}
	disabled := ToolCall{CallID: "c2", Name: "ls", Arguments: `{"path":"."}`}
	failure := errors.New("lecture impossible")
	for _, tc := range []struct {
		name     string
		requests *ToolRequests
		fault    error
		want     []string
	}{
		{"succès", &ToolRequests{Calls: []ToolCall{second}}, nil, []string{"envoi 1", "a.txt", "envoi 2", "b.txt", "envoi 3"}},
		{"lecture impossible", &ToolRequests{Calls: []ToolCall{second}}, failure, []string{"envoi 1", "a.txt", "envoi 2", "b.txt"}},
		{"outil désactivé", &ToolRequests{Calls: []ToolCall{disabled}}, nil, []string{"envoi 1", "a.txt", "envoi 2"}},
		{"lot refusé", &ToolRequests{Calls: []ToolCall{second, disabled}}, nil, []string{"envoi 1", "a.txt", "envoi 2"}},
		{"flux ambigu", &ToolRequests{Calls: []ToolCall{second}, Cause: io.ErrUnexpectedEOF}, nil, []string{"envoi 1", "a.txt", "envoi 2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			run := func(_ context.Context, args map[string]any, _ ToolAuthorize) (string, error) {
				path := args["path"].(string)
				events = append(events, path)
				if path == "b.txt" && tc.fault != nil {
					return "", tc.fault
				}
				return path + " fictif", nil
			}
			tools := []Tool{
				{ToolDefinition: ToolDefinition{Name: "read", Description: "Lecture fictive", Parameters: map[string]ToolParameter{"path": {Type: "string"}}}, Run: run},
				{ToolDefinition: ToolDefinition{Name: "ls", Description: "Liste fictive", Parameters: map[string]ToolParameter{"path": {Type: "string"}}}, Run: run},
			}
			only := "read"
			selection, err := SelectTools(tools, &only)
			if err != nil {
				t.Fatal(err)
			}
			sends := 0
			p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
				InferenceDispatched(ctx)
				sends++
				events = append(events, fmt.Sprintf("envoi %d", sends))
				switch sends {
				case 1:
					return Usage{}, &ToolRequests{Calls: []ToolCall{first}}
				case 2:
					return Usage{}, tc.requests
				default:
					_, err := io.WriteString(out, "Réponse finale")
					return Usage{}, err
				}
			})
			a := NewFromCatalog(p, "fictif")
			current := NewConversation()
			next, err := a.AskWithTools(t.Context(), current, "Vérifie", io.Discard, selection, ToolHooks{})
			if !slices.Equal(events, tc.want) || len(current.Messages) != 0 {
				t.Fatalf("ordre ou contexte initial : %v, %+v", events, current)
			}
			if tc.name == "succès" {
				if err != nil || len(next.Messages) != 4 || len(next.UsageBeforeTools) != 2 {
					t.Fatalf("tour complet : %+v, %v", next, err)
				}
				return
			}
			var failed *ToolTurnError
			want := ToolTransfer{Confirmed: 1}
			if tc.requests.Cause != nil {
				want = ToolTransfer{Unconfirmed: 1}
			}
			if next != nil || !errors.As(err, &failed) || failed.Transfer != want || tc.fault != nil && !errors.Is(err, tc.fault) {
				t.Fatalf("tour arrêté : %+v, %v", next, err)
			}
			if tc.name == "outil désactivé" {
				var requests *ToolRequests
				if !errors.As(err, &requests) || requests.Calls[0].Problem != "outil non proposé pour cette inférence" {
					t.Fatalf("permission non vérifiée : %v", err)
				}
			}
		})
	}
}
