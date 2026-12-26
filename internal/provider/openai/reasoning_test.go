package openai

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestOpenAIReasoningCapabilitiesAndEncoding(t *testing.T) {
	p := testProvider(t)
	simulateLogin(t, p, nil, testScopes)
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	var payloads []map[string]json.RawMessage
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			return reply(200, `{"models":[
				{"slug":"reasoner","visibility":"list","supported_reasoning_levels":[{"effort":"high"},{"effort":"low"},{"effort":"unknown"}]},
				{"slug":"plain","visibility":"list"}
			]}`)
		case "POST /v1/responses":
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			payloads = append(payloads, body)
			return reply(200, fragment+`data: {"type":"response.completed","response":{"status":"completed"}}`+"\n\n")
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
			return nil, nil
		}
	})

	if _, err := p.ListModels(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []agent.ReasoningEffort{agent.ReasoningLow, agent.ReasoningHigh}
	if got, known := p.KnownReasoningEfforts("reasoner"); !known || !slices.Equal(got, want) {
		t.Fatalf("reasoner catalog efforts: %v, known=%t", got, known)
	}
	if got, known := p.KnownReasoningEfforts("plain"); !known || len(got) != 0 {
		t.Fatalf("plain catalog efforts: %v, known=%t", got, known)
	}

	caps, err := p.CheckModel(t.Context(), "reasoner")
	if err != nil || !slices.Equal(caps.ReasoningEfforts, want) {
		t.Fatalf("reasoner caps: %+v, %v", caps, err)
	}
	for _, effort := range []agent.ReasoningEffort{agent.ReasoningDefault, agent.ReasoningLow} {
		_, err := p.Chat(t.Context(), "reasoner", agent.Prompt{
			Messages:  []agent.Message{{Role: "user", Content: "Q"}},
			Reasoning: effort,
		}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, has := payloads[0]["reasoning"]; has {
		t.Fatalf("default must omit reasoning: %s", payloads[0]["reasoning"])
	}
	if string(payloads[1]["reasoning"]) != `{"effort":"low"}` {
		t.Fatalf("explicit reasoning = %s", payloads[1]["reasoning"])
	}
}
