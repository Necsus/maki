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

type openCodeTurnRequest struct {
	responses.Request
	session string
}

type openCodeTransport struct {
	requests []openCodeTurnRequest
	checks   int
}

func (tr *openCodeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var body string
	switch r.Method + " " + r.URL.String() {
	case "GET https://opencode.ai/inference/v1/models":
		tr.checks++
		body = `{"data":[{"id":"exact","type":"chat","modalities":{"input":["text"],"output":["text"]},"cost":{"text":{"input":{"price":1},"output":{"price":2}}},"limit":{"context":65536},"api":{"messages":{"base_url":"https://ignore.example/"}}}]}`
	case "POST https://opencode.ai/inference/openai/v1/responses":
		defer r.Body.Close()
		req := openCodeTurnRequest{session: r.Header.Get("x-opencode-session")}
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields() // Aucun identifiant de session dans le JSON.
		if err := d.Decode(&req.Request); err != nil {
			return nil, err
		}
		tr.requests = append(tr.requests, req)
		body = `data: {"type":"response.output_text.delta","delta":"Réponse"}` + "\n\n"
		if len(req.Input) == 0 {
			return nil, fmt.Errorf("requête sans message")
		}
		switch req.Input[len(req.Input)-1].Content {
		case "coupure":
		case "Q1":
			body += `data: {"type":"response.completed","response":{"usage":{"input_tokens":8,"output_tokens":2,"input_tokens_details":{"cached_tokens":0}}}}` + "\n\n"
		default:
			body += `data: {"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":2}}}` + "\n\n"
		}
	default:
		return nil, fmt.Errorf("destination inattendue : %s %s", r.Method, r.URL)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestOpenCodeConversationRouting(t *testing.T) {
	t.Setenv("OPENCODE_API_KEY", "oc_sk_fictive-pour-conversation")
	tr := &openCodeTransport{}
	p, err := provider.New("opencode", "", &http.Client{Transport: tr}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "exact")
	if err != nil {
		t.Fatal(err)
	}
	info := SessionInfo{Provider: "opencode", Model: "exact"}
	m := newTUI(t.Context(), a, info, false)
	if !strings.Contains(m.header(), "OpenCode (à l’usage) · exact") {
		t.Fatal(m.header())
	}
	finishModelTurn(t, m, "coupure")
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Cache : 0") || !strings.Contains(m.inspection, "Contexte estimé : 10   Fenêtre : 65536") {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "coupure")
	finishModelTurn(t, m, "Q2")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Cache : —") || !strings.Contains(m.inspection, "Q2") || strings.Contains(m.inspection, "coupure") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/clear")
	finishModelTurn(t, m, "Q3")

	a2, err := agent.New(t.Context(), p, "exact")
	if err != nil {
		t.Fatal(err)
	}
	m2 := newTUI(t.Context(), a2, info, false)
	finishModelTurn(t, m2, "nouveau lancement")
	out := &terminalText{file: io.Discard, conversation: initialContext(false)}
	if err := out.runText(t.Context(), a2, strings.NewReader("ligne 1\nligne 2\n"), false); err != nil {
		t.Fatal(err)
	}
	checkOpenCodeConversations(t, tr)
}

func checkOpenCodeConversations(t *testing.T, tr *openCodeTransport) {
	t.Helper()
	user := func(text string) agent.Message { return agent.Message{Role: "user", Content: text} }
	answer := agent.Message{Role: "assistant", Content: "Réponse"}
	inputs := [][]agent.Message{
		{user("coupure")}, {user("Q1")}, {user("Q1"), answer, user("coupure")}, {user("Q1"), answer, user("Q2")},
		{user("Q3")}, {user("nouveau lancement")}, {user("ligne 1")}, {user("ligne 2")},
	}
	if tr.checks != 2 || len(tr.requests) != len(inputs) {
		t.Fatalf("%d vérifications de catalogue et %d générations", tr.checks, len(tr.requests))
	}
	sessions := make(map[string]bool)
	for i, req := range tr.requests {
		instructions := agent.SystemInstructions
		if i >= 6 {
			instructions = ""
		}
		if req.Model != "exact" || !req.Stream || req.Store == nil || *req.Store || len(req.Tools) != 0 ||
			req.Instructions != instructions || !slices.Equal(req.Input, inputs[i]) {
			t.Fatalf("requête %d : %+v", i, req.Request)
		}
		if req.session == "" || (i < 4 && req.session != tr.requests[0].session) || (i >= 4 && sessions[req.session]) {
			t.Fatalf("identifiant absent, modifié ou réutilisé à l’envoi %d", i)
		}
		sessions[req.session] = true
	}
}
