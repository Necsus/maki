package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestOllamaReasoningCapabilitiesAndEncoding(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []agent.ReasoningEffort
	}{
		{
			name: "boolean thinking values",
			body: `{"capabilities":["completion","tools","thinking"],"thinking":{"values":[true,false],"default":true}}`,
			want: []agent.ReasoningEffort{agent.ReasoningOff, agent.ReasoningOn},
		},
		{
			name: "named effort values",
			body: `{"capabilities":["completion","thinking"],"thinking":{"values":["high","low","medium","custom"]}}`,
			want: []agent.ReasoningEffort{agent.ReasoningLow, agent.ReasoningMedium, agent.ReasoningHigh},
		},
		{
			name: "null thinking metadata",
			body: `{"capabilities":["completion","thinking"],"thinking":null}`,
			want: nil,
		},
		{
			name: "without thinking capability",
			body: `{"capabilities":["completion","tools"],"thinking":{"values":[false,true]}}`,
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path != "/api/show" {
					t.Fatalf("unexpected path %s", req.URL.Path)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			p, err := New("ollama", "", "", client, nil)
			if err != nil {
				t.Fatal(err)
			}
			checker, ok := p.(agent.ModelPickerChecker)
			if !ok || !checker.CheckModelOnPick() {
				t.Fatal("ollama must request capability check on pick")
			}
			caps, err := p.CheckModel(t.Context(), "gemma4:e4b")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(caps.ReasoningEfforts, tc.want) {
				t.Fatalf("got %v, want %v", caps.ReasoningEfforts, tc.want)
			}
		})
	}

	t.Run("chat encoding", func(t *testing.T) {
		encodeCases := []struct {
			effort   agent.ReasoningEffort
			wantKey  bool
			wantJSON string
		}{
			{agent.ReasoningDefault, false, ""},
			{agent.ReasoningOff, true, "false"},
			{agent.ReasoningOn, true, "true"},
			{agent.ReasoningHigh, true, `"high"`},
		}
		for _, tc := range encodeCases {
			var raw map[string]json.RawMessage
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				if err := json.NewDecoder(req.Body).Decode(&raw); err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(first + last))}, nil
			})}
			p, err := New("ollama", "", "", client, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Chat(t.Context(), "gemma4:e4b", agent.Prompt{
				Messages:  []agent.Message{{Role: "user", Content: "Q"}},
				Reasoning: tc.effort,
			}, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if _, hasReasoning := raw["reasoning"]; hasReasoning {
				t.Fatalf("ollama must not send reasoning object: %s", raw["reasoning"])
			}
			got, hasThink := raw["think"]
			if hasThink != tc.wantKey || (tc.wantKey && string(got) != tc.wantJSON) {
				t.Fatalf("effort %q: think present=%t value=%s, want present=%t value=%s", tc.effort, hasThink, got, tc.wantKey, tc.wantJSON)
			}
		}
	})
}

func TestOpenCodeReasoningCapabilitiesAndEncoding(t *testing.T) {
	const catalogJSON = `{"object":"list","data":[
		{"id":"with-effort","capabilities":{"tools":{"supported":true},"reasoning":{"supported":true,"effort":["high","low","max","medium","unknown"]}},` + paidChatFields + `},
		{"id":"budget-only","capabilities":{"tools":{"supported":true},"reasoning":{"supported":true,"budget":{"min":1024}}},` + paidChatFields + `},
		{"id":"no-reasoning","capabilities":{"tools":{"supported":true},"reasoning":{"supported":false,"effort":["low"]}},` + paidChatFields + `}
	]}`
	for _, offer := range []string{"opencode", "opencode-go"} {
		t.Run(offer, func(t *testing.T) {
			var payloads []map[string]json.RawMessage
			p := openCodeOfferForTest(t, offer, func(req *http.Request) (*http.Response, error) {
				if req.Method == http.MethodGet {
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(catalogJSON))}, nil
				}
				var body map[string]json.RawMessage
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				payloads = append(payloads, body)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(first + last))}, nil
			}, nil)

			if _, err := p.ListModels(t.Context()); err != nil {
				t.Fatal(err)
			}
			rc, ok := p.(agent.ReasoningCatalog)
			if !ok {
				t.Fatal("opencode must implement ReasoningCatalog")
			}
			want := []agent.ReasoningEffort{agent.ReasoningLow, agent.ReasoningMedium, agent.ReasoningHigh, agent.ReasoningMax}
			if got, known := rc.KnownReasoningEfforts("with-effort"); !known || !slices.Equal(got, want) {
				t.Fatalf("catalog with-effort: %v, known=%t", got, known)
			}
			if got, known := rc.KnownReasoningEfforts("budget-only"); !known || len(got) != 0 {
				t.Fatalf("catalog budget-only: %v, known=%t", got, known)
			}
			if got, known := rc.KnownReasoningEfforts("no-reasoning"); !known || len(got) != 0 {
				t.Fatalf("catalog no-reasoning: %v, known=%t", got, known)
			}

			caps, err := p.CheckModel(t.Context(), "with-effort")
			if err != nil || !slices.Equal(caps.ReasoningEfforts, want) {
				t.Fatalf("check with-effort: %+v, %v", caps, err)
			}

			for _, effort := range []agent.ReasoningEffort{agent.ReasoningDefault, agent.ReasoningHigh} {
				_, err := p.Chat(t.Context(), "with-effort", agent.Prompt{
					SessionID: fakeSession,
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
			if string(payloads[1]["reasoning"]) != `{"effort":"high"}` {
				t.Fatalf("explicit reasoning = %s", payloads[1]["reasoning"])
			}
		})
	}
}

func TestOMLXReasoningUnavailableAndUnchanged(t *testing.T) {
	var body map[string]json.RawMessage
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"local"}]}`))}, nil
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(first + last))}, nil
	})}
	p, err := New("omlx", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	rc, ok := p.(agent.ReasoningCatalog)
	if !ok {
		t.Fatal("omlx must implement ReasoningCatalog")
	}
	if levels, known := rc.KnownReasoningEfforts("local"); !known || len(levels) != 0 {
		t.Fatalf("got %v, known=%t", levels, known)
	}
	caps, err := p.CheckModel(t.Context(), "local")
	if err != nil || len(caps.ReasoningEfforts) != 0 {
		t.Fatalf("got %+v, %v", caps, err)
	}
	if _, err := p.Chat(t.Context(), "local", agent.Prompt{
		Messages:  []agent.Message{{Role: "user", Content: "Q"}},
		Reasoning: agent.ReasoningHigh,
	}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, hasR := body["reasoning"]; hasR {
		t.Fatalf("omlx must not send reasoning: %s", body["reasoning"])
	}
	if _, hasT := body["think"]; hasT {
		t.Fatalf("omlx must not send think: %s", body["think"])
	}
}
