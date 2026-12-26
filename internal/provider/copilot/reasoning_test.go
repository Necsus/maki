package copilot

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestCopilotReasoningByProtocol(t *testing.T) {
	const catalogJSON = `{"data":[
		{"id":"resp","capabilities":{"type":"chat","supports":{"reasoning_effort":["high","low","medium","bogus"]}},"model_picker_enabled":true,"supported_endpoints":["/responses"]},
		{"id":"chat","capabilities":{"type":"chat","supports":{"reasoning_effort":["high","low"]}},"model_picker_enabled":true,"supported_endpoints":["/chat/completions"]},
		{"id":"claude","capabilities":{"type":"chat","limits":{"max_output_tokens":2048},"supports":{"reasoning_effort":["medium","high"]}},"model_picker_enabled":true,"supported_endpoints":["/v1/messages"]}
	]}`

	var captured map[string]map[string]json.RawMessage
	p := connected(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/models":
			return reply(200, catalogJSON)
		case responsesPath:
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			captured[r.URL.Path+":"+string(body["reasoning"])] = body
			return reply(200, delta+completed)
		case completionsPath:
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			captured[r.URL.Path+":"+string(body["reasoning_effort"])] = body
			return reply(200, chatText+chatStop+chatDone)
		case messagesPath:
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			captured[r.URL.Path] = body
			return reply(200, messageStart+messageText+blockStop+messageFinish+messageStop)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
			return nil, nil
		}
	})
	captured = make(map[string]map[string]json.RawMessage)

	if _, err := p.ListModels(t.Context()); err != nil {
		t.Fatal(err)
	}
	// ListModels must expose efforts without fixing routes before CheckModel.
	if _, err := p.Chat(t.Context(), "resp", agent.Prompt{}, io.Discard); err == nil {
		t.Fatal("route must remain unverified before CheckModel")
	}

	wantResp := []agent.ReasoningEffort{agent.ReasoningLow, agent.ReasoningMedium, agent.ReasoningHigh}
	wantChat := []agent.ReasoningEffort{agent.ReasoningLow, agent.ReasoningHigh}
	if got, known := p.KnownReasoningEfforts("resp"); !known || !slices.Equal(got, wantResp) {
		t.Fatalf("resp catalog efforts: %v, known=%t", got, known)
	}
	if got, known := p.KnownReasoningEfforts("chat"); !known || !slices.Equal(got, wantChat) {
		t.Fatalf("chat catalog efforts: %v, known=%t", got, known)
	}
	if got, known := p.KnownReasoningEfforts("claude"); !known || len(got) != 0 {
		t.Fatalf("messages route must not announce efforts: %v, known=%t", got, known)
	}

	caps, err := p.CheckModel(t.Context(), "resp")
	if err != nil || !slices.Equal(caps.ReasoningEfforts, wantResp) {
		t.Fatalf("resp caps: %+v, %v", caps, err)
	}
	if _, err := p.Chat(t.Context(), "resp", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Chat(t.Context(), "resp", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}, Reasoning: agent.ReasoningMedium}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, has := captured[responsesPath+":"]["reasoning"]; has {
		t.Fatal("default responses request must omit reasoning")
	}
	if string(captured[responsesPath+`:{"effort":"medium"}`]["reasoning"]) != `{"effort":"medium"}` {
		t.Fatalf("missing responses reasoning payload: %v", captured)
	}

	caps, err = p.CheckModel(t.Context(), "chat")
	if err != nil || !slices.Equal(caps.ReasoningEfforts, wantChat) {
		t.Fatalf("chat caps: %+v, %v", caps, err)
	}
	if _, err := p.Chat(t.Context(), "chat", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Chat(t.Context(), "chat", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}, Reasoning: agent.ReasoningHigh}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, has := captured[completionsPath+":"]["reasoning_effort"]; has {
		t.Fatal("default completions request must omit reasoning_effort")
	}
	if string(captured[completionsPath+`:"high"`]["reasoning_effort"]) != `"high"` {
		t.Fatalf("missing completions reasoning_effort payload: %v", captured)
	}

	caps, err = p.CheckModel(t.Context(), "claude")
	if err != nil || len(caps.ReasoningEfforts) != 0 {
		t.Fatalf("claude caps: %+v, %v", caps, err)
	}
	if _, err := p.Chat(t.Context(), "claude", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}, Reasoning: agent.ReasoningHigh}, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"reasoning", "reasoning_effort", "output_config", "thinking"} {
		if _, has := captured[messagesPath][key]; has {
			t.Fatalf("messages request must not include %s", key)
		}
	}
}
