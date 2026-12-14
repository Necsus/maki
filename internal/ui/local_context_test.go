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
}

func (tr *localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	var body string
	switch r.Method + " " + r.URL.Path {
	case "POST /api/show":
		body = `{}`
	case "GET /v1/models":
		body = `{"data":[{"id":"test"}]}`
	case "POST /v1/responses":
		var req responses.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		tr.requests = append(tr.requests, req)
		body = `data: {"type":"response.output_text.delta","delta":" R1\n suite "}` + "\n\n"
		switch len(tr.requests) {
		case 1:
			body += `data: {"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":8,"input_tokens_details":{"cached_tokens":0}}}}` + "\n\n"
		case 2:
			// Coupure après le premier fragment, sans response.completed.
		case 3:
			body += `data: {"type":"response.completed","response":{"usage":{"input_tokens":42}}}` + "\n\n"
		default:
			body += `data: {"type":"response.completed"}` + "\n\n"
		}
	default:
		return nil, fmt.Errorf("requête inattendue : %s %s", r.Method, r.URL.Path)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestLocalContextRequests(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "")
	for _, name := range []string{"ollama", "omlx"} {
		t.Run(name, func(t *testing.T) {
			tr := &localTransport{}
			p, err := provider.New(name, "", &http.Client{Transport: tr}, nil)
			if err != nil {
				t.Fatal(err)
			}
			a, err := agent.New(t.Context(), p, "test")
			if err != nil {
				t.Fatal(err)
			}
			var output strings.Builder
			out := &terminalText{file: &output, conversation: initialContext(true)}
			input := " Q1 \n/context\ncoupure\n/context\nQ2\n/context\n/clear\nQ3\n/context\n"
			if err := out.runText(t.Context(), a, strings.NewReader(input), true); err != nil {
				t.Fatal(err)
			}
			q1 := agent.Message{Role: "user", Content: " Q1 "}
			r1 := agent.Message{Role: "assistant", Content: " R1\n suite "}
			inputs := [][]agent.Message{
				{q1},
				{q1, r1, {Role: "user", Content: "coupure"}},
				{q1, r1, {Role: "user", Content: "Q2"}},
				{{Role: "user", Content: "Q3"}},
			}
			if len(tr.requests) != len(inputs) {
				t.Fatalf("%d appels au lieu de %d", len(tr.requests), len(inputs))
			}
			for i, req := range tr.requests {
				if !slices.Equal(req.Input, inputs[i]) {
					t.Fatalf("envoi %d : input = %#v, attendu %#v", i+1, req.Input, inputs[i])
				}
			}
			text := output.String()
			if strings.Count(text, "Entrée : 20   Sortie : 8   Cache : 0   Taux : 0.0%") != 2 ||
				strings.Count(text, "user :\n Q1 \n\nassistant :\n R1\n suite ") != 3 ||
				!strings.Contains(text, "Entrée : 42   Sortie : —   Cache : —   Taux : —") ||
				!strings.Contains(text, "Entrée : —   Sortie : —   Cache : —   Taux : —") {
				t.Fatalf("inspection incompatible avec les envois : %q", text)
			}
		})
	}
}
