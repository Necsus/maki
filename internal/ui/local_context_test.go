package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/responses"
)

// Capturer le JSON après le passage par l’adaptateur Ollama ou oMLX.
type localTransport struct {
	requests []responses.Request
	lookups  []int
	show     string
	checks   int
	window   int // Si renseignée, fenêtre constante dès le premier tour.
	streams  []string
}

func (tr *localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	var body string
	switch r.Method + " " + r.URL.Path {
	case "POST /api/show":
		tr.checks++
		body = tr.show
		if body == "" {
			body = `{}`
		}
	case "GET /v1/models", "GET /api/ps":
		if (r.URL.Port() == "11434") != (r.URL.Path == "/api/ps") || r.Body != nil && r.Body != http.NoBody {
			return nil, fmt.Errorf("lecture de fenêtre incorrecte : %s", r.URL)
		}
		if len(tr.requests) == 0 {
			body = `{"data":[{"id":"test","max_model_len":65536}]}`
			break
		}
		tr.lookups = append(tr.lookups, len(tr.requests))
		if _, ok := r.Context().Deadline(); !ok {
			return nil, fmt.Errorf("lecture de fenêtre sans délai")
		}
		window := tr.window
		if window == 0 {
			if len(tr.requests) == 1 {
				return nil, fmt.Errorf("fenêtre indisponible")
			}
			window = 32768
		}
		if r.URL.Path == "/api/ps" {
			body = fmt.Sprintf(`{"models":[{"name":"other","context_length":512},{"name":"test:latest","context_length":%d}]}`, window)
		} else {
			body = fmt.Sprintf(`{"data":[{"id":"other","max_model_len":512},{"id":"test","max_model_len":%d}]}`, window)
		}
	case "POST /v1/responses":
		var req responses.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		i := len(tr.requests)
		tr.requests = append(tr.requests, req)
		if i < len(tr.streams) {
			body = tr.streams[i]
			break
		}
		body = `data: {"type":"response.output_text.delta","delta":" R1\n suite "}` + "\n\n"
		switch len(tr.requests) {
		case 1:
			body += `data: {"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":8,"input_tokens_details":{"cached_tokens":0}}}}` + "\n\n"
		case 2:
			// Coupure après le premier fragment, sans response.completed.
		case 3:
			body += `data: {"type":"response.completed","response":{"usage":{"input_tokens":12000,"output_tokens":2000,"input_tokens_details":{"cached_tokens":10000}}}}` + "\n\n"
		case 4:
			body += `data: {"type":"response.completed","response":{"usage":{"input_tokens":42}}}` + "\n\n"
		default:
			body += `data: {"type":"response.completed"}` + "\n\n"
		}
	default:
		return nil, fmt.Errorf("requête inattendue : %s %s", r.Method, r.URL.Path)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestLocalContextFooter(t *testing.T) {
	tr := &localTransport{}
	p, err := provider.New("ollama", "", "", &http.Client{Transport: tr}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test"}, false)
	finishModelTurn(t, m, "Q1")
	finishModelTurn(t, m, "coupure")
	finishModelTurn(t, m, "Q2")
	for _, width := range []int{80, 48} {
		m.resize(width, 24)
		if !strings.HasSuffix(m.footer(), "Cache 83.3%  Context ≈14.0k 42.7%") {
			t.Fatal(m.footer())
		}
	}
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Q2") || strings.Contains(m.inspection, "coupure") ||
		strings.Contains(m.inspection, "Estimated") || strings.Contains(m.inspection, "Input:") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Estimated remaining: 18768") ||
		!strings.Contains(m.inspection, "Current occupancy: 14000 tokens · Window: 32768 · Usage: 42.7%") {
		t.Fatal(m.inspection)
	}
	if _, err := a.Ask(t.Context(), nil, "script", io.Discard); err != nil || !slices.Equal(tr.lookups, []int{1, 3}) {
		t.Fatalf("mode indépendant : %v, lectures de fenêtre %v", err, tr.lookups)
	}
}

func TestLocalContextRequests(t *testing.T) {
	names := []string{"ollama", "omlx"}
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			tr := &localTransport{}
			p, err := provider.New(name, "", "", &http.Client{Transport: tr}, nil)
			if err != nil {
				t.Fatal(err)
			}
			a, err := agent.New(t.Context(), p, "test")
			if err != nil {
				t.Fatal(err)
			}
			var output strings.Builder
			out := &terminalText{file: &output, conversation: initialContext(true)}
			input := " Q1 \n/context\ncoupure\n/context\nQ2\n/context\n/clear\n/context\nQ3\n/context\n/clear\nQ4\n/context\n"
			if err := out.runText(t.Context(), a, strings.NewReader(input), true); err != nil {
				t.Fatal(err)
			}
			q1 := responses.InputItem{Role: "user", Content: " Q1 "}
			r1 := responses.InputItem{Role: "assistant", Content: " R1\n suite "}
			inputs := [][]responses.InputItem{
				{q1},
				{q1, r1, {Role: "user", Content: "coupure"}},
				{q1, r1, {Role: "user", Content: "Q2"}},
				{{Role: "user", Content: "Q3"}},
				{{Role: "user", Content: "Q4"}},
			}
			if len(tr.requests) != len(inputs) {
				t.Fatalf("%d appels au lieu de %d", len(tr.requests), len(inputs))
			}
			for i, req := range tr.requests {
				if req.Instructions != agent.SystemInstructions || !slices.Equal(req.Input, inputs[i]) {
					t.Fatalf("envoi %d : %+v, attendu instruction fixe et input %#v", i+1, req, inputs[i])
				}
			}
			if !slices.Equal(tr.lookups, []int{1, 3, 4, 5}) {
				t.Fatalf("lectures de fenêtre après les envois %v", tr.lookups)
			}
			text := output.String()
			for want, occurrences := range map[string]int{
				"Maki instructions:\n" + agent.SystemInstructions:       6,
				agent.SystemInstructions + "\n\nNo messages in memory.": 1,
				"Last successful turn (tokens)\nInference 1\n":          5,
				"Inference 2": 0,
				"Input: 20   Output: 8\nCached: 0   Cache rate: 0.0%":                                 2,
				"Estimated context: 28   Window: —   Usage: —\nEstimated remaining: —":                2,
				"Cached: 10000   Cache rate: 83.3%   Uncached: 2000":                                  1,
				"Estimated context: 14000   Window: 32768   Usage: 42.7%\nEstimated remaining: 18768": 1,
				"Estimated context: —   Window: 32768   Usage: —\nEstimated remaining: —":             2,
				"user:\n Q1 \n\nassistant:\n R1\n suite ":                                             3,
				"Input: 42   Output: —\nCached: —   Cache rate: —":                                    1,
				"Input: —   Output: —\nCached: —   Cache rate: —":                                     1,
			} {
				if strings.Count(text, want) != occurrences {
					t.Errorf("attendu %d fois %q dans %q", occurrences, want, text)
				}
			}
			checkLocalProviderChange(t, names[1-i], out.conversation, r1)
		})
	}
}

func checkLocalProviderChange(t *testing.T, name string, current *agent.Conversation, reply responses.InputItem) {
	t.Helper()
	tr := &localTransport{}
	p, err := provider.New(name, "", "", &http.Client{Transport: tr}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Ask(t.Context(), current, "Q5", io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []responses.InputItem{{Role: "user", Content: "Q4"}, reply, {Role: "user", Content: "Q5"}}
	if len(tr.requests) != 1 || tr.requests[0].Instructions != agent.SystemInstructions || !slices.Equal(tr.requests[0].Input, want) {
		t.Fatalf("envoi après passage à %s : %+v", name, tr.requests)
	}
}
