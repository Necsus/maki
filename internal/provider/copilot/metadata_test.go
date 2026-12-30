package copilot

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func captureCopilotMetadata(t *testing.T) (context.Context, func() *agent.EncodedRequest) {
	t.Helper()
	var captured *agent.EncodedRequest
	ctx := agent.ObserveEncodedRequest(context.Background(), func(request agent.EncodedRequest) {
		request.Segments = append([]agent.EncodedSegment(nil), request.Segments...)
		captured = &request
	})
	return ctx, func() *agent.EncodedRequest { return captured }
}

func copilotKinds(request *agent.EncodedRequest) string {
	if request == nil {
		return ""
	}
	parts := make([]string, len(request.Segments))
	for i, segment := range request.Segments {
		parts[i] = string(segment.Kind)
	}
	return strings.Join(parts, ",")
}

func TestFinalizedMetadataAllCopilotRoutes(t *testing.T) {
	const catalog = `{"data":[
		{"id":"r","capabilities":{"type":"chat","supports":{"tool_calls":true,"reasoning_effort":["low","high"]}},"model_picker_enabled":true,"supported_endpoints":["/responses"]},
		{"id":"c","capabilities":{"type":"chat","supports":{"tool_calls":true,"reasoning_effort":["low","high"]}},"model_picker_enabled":true,"supported_endpoints":["/chat/completions"]},
		{"id":"m","capabilities":{"type":"chat","supports":{"tool_calls":true}},"model_picker_enabled":true,"supported_endpoints":["/v1/messages"]}
	]}`
	p := connected(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/models":
			return reply(200, catalog)
		case responsesPath:
			return reply(200, delta+completed)
		case completionsPath:
			return reply(200, chatText+chatStop+chatDone)
		case messagesPath:
			return reply(200, messageStart+messageText+blockStop+messageFinish+messageStop)
		default:
			t.Fatalf("route inattendue : %s", r.URL.Path)
			return nil, nil
		}
	})
	basePrompt := agent.Prompt{
		Instructions: "instructions secrètes",
		Messages:     []agent.Message{{Role: "user", Content: "question secrète"}},
		Tools:        []agent.ToolDefinition{{Name: "read", Description: "lire", Parameters: map[string]agent.ToolParameter{"path": {Type: "string"}}}},
	}
	for _, tc := range []struct {
		model, route, kinds string
	}{
		{"r", agent.RouteResponses, "parameters,instructions,tools,message"},
		{"c", agent.RouteChatCompletions, "parameters,instructions,tools,message"},
		{"m", agent.RouteMessages, "parameters,instructions,tools,message"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			if _, err := p.CheckModel(t.Context(), tc.model); err != nil {
				t.Fatal(err)
			}
			prompt := basePrompt
			prompt.Reasoning = agent.ReasoningHigh
			ctx, captured := captureCopilotMetadata(t)
			if _, err := p.Chat(ctx, tc.model, prompt, io.Discard); err != nil {
				t.Fatal(err)
			}
			got := captured()
			if got == nil || got.Route != tc.route || copilotKinds(got) != tc.kinds {
				t.Fatalf("métadonnées %s : %+v", tc.model, got)
			}
			if wire := fmt.Sprintf("%+v", got); strings.Contains(wire, "secrète") || strings.Contains(wire, "read") {
				t.Fatalf("contenu exposé : %s", wire)
			}
			if tc.model == "m" {
				// Reasoning n'est pas encodé sur Messages : changer le réglage
				// ne doit pas modifier les empreintes.
				prompt.Reasoning = agent.ReasoningDefault
				ctx, captured = captureCopilotMetadata(t)
				if _, err := p.Chat(ctx, tc.model, prompt, io.Discard); err != nil {
					t.Fatal(err)
				}
				plain := captured()
				if len(plain.Segments) != len(got.Segments) {
					t.Fatalf("segments Messages : %+v / %+v", plain, got)
				}
				for i := range plain.Segments {
					if plain.Segments[i] != got.Segments[i] {
						t.Fatalf("raisonnement non pris en charge a modifié le segment %d", i)
					}
				}
			}
		})
	}
}
