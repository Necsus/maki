package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/responses"
)

const ollamaCloudConversationKey = "ollama_fictive-pour-conversation"

type ollamaCloudTransport struct {
	requests   []responses.Request
	checks     int
	unexpected []string
}

func (tr *ollamaCloudTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	if r.Header.Get("Authorization") != "Bearer "+ollamaCloudConversationKey {
		return nil, fmt.Errorf("autorisation Maki absente")
	}
	var body string
	switch r.Method + " " + r.URL.String() {
	case "POST https://ollama.com/api/show":
		tr.checks++
		body = `{"capabilities":["completion"]}`
	case "POST https://ollama.com/v1/responses":
		var req responses.Request
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			return nil, err
		}
		tr.requests = append(tr.requests, req)
		last := ""
		if n := len(req.Input); n > 0 {
			last = req.Input[n-1].Content
		}
		delta := `data: {"type":"response.output_text.delta","delta":"Réponse"}` + "\n\n"
		completed := `data: {"type":"response.completed","response":{"usage":{"input_tokens":8,"output_tokens":2,"input_tokens_details":{"cached_tokens":0}}}}` + "\n\n"
		switch last {
		case "coupure":
			body = delta
		case "annulation":
			return &http.Response{StatusCode: http.StatusOK, Body: &blockingCloudBody{ctx: r.Context(), first: strings.NewReader(delta)}}, nil
		case "sans mesures":
			body = delta + `data: {"type":"response.completed"}` + "\n\n"
		default:
			body = delta + completed
		}
	default:
		tr.unexpected = append(tr.unexpected, r.Method+" "+r.URL.String())
		return nil, fmt.Errorf("destination inattendue : %s %s", r.Method, r.URL)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

type blockingCloudBody struct {
	ctx   context.Context
	first *strings.Reader
}

func (b *blockingCloudBody) Read(p []byte) (int, error) {
	if b.first != nil {
		n, err := b.first.Read(p)
		if err == io.EOF {
			b.first = nil
			if n > 0 {
				return n, nil
			}
		} else {
			return n, err
		}
	}
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *blockingCloudBody) Close() error { return nil }

func TestOllamaCloudConversation(t *testing.T) {
	tr := &ollamaCloudTransport{}
	var trace strings.Builder
	p, err := provider.New("ollama-cloud", "", ollamaCloudConversationKey, &http.Client{Transport: tr}, func(format string, args ...any) {
		fmt.Fprintf(&trace, format, args...)
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "exact")
	if err != nil {
		t.Fatal(err)
	}
	info := SessionInfo{Provider: "ollama-cloud", Model: "exact"}
	m := newTUI(t.Context(), a, info, false)
	if !strings.Contains(m.header(), "Ollama Cloud · exact") || !strings.Contains(m.welcome(), "Ollama Cloud") {
		t.Fatalf("libellé Ollama Cloud absent : %q / %q", m.header(), m.welcome())
	}
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Q1") || strings.Contains(m.inspection, "Input:") || strings.Contains(m.inspection, "Estimated") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Input: 8   Output: 2") ||
		!strings.Contains(m.inspection, "Current occupancy: 10 tokens · Window: — · Usage: — · Estimated remaining: —") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
	finishModelTurn(t, m, "sans mesures")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "sans mesures") ||
		strings.Contains(m.inspection, "Estimated") || strings.Contains(m.inspection, "Input:") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Current occupancy: — · Window: — · Usage: — · Estimated remaining: —") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
	finishModelTurn(t, m, "coupure")
	if !strings.Contains(m.current().notice, "Partial response") {
		t.Fatal(m.current().notice)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "coupure") {
		t.Fatal("un tour coupé a rejoint le contexte")
	}
	before := m.conversation
	m.editor.SetValue("annulation")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.turn == nil {
		t.Fatal("tour non démarré")
	}
	first := m.turn.next()
	if msg, ok := first.(fragmentMsg); !ok || msg.done || msg.text != "Réponse" {
		t.Fatalf("premier fragment inattendu : %+v", first)
	}
	m.Update(first)
	key(m, tea.KeyEsc)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	if m.conversation != before || !strings.Contains(m.current().notice, "Generation interrupted.") {
		t.Fatal("l’annulation doit laisser le contexte inchangé")
	}
	finishModelTurn(t, m, "Q3")
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "coupure") || strings.Contains(m.inspection, "annulation") || !strings.Contains(m.inspection, "Q3") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/clear")
	finishModelTurn(t, m, "Q4")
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
	checkOllamaCloudConversations(t, tr, trace.String())
}

func checkOllamaCloudConversations(t *testing.T, tr *ollamaCloudTransport, trace string) {
	t.Helper()
	user := func(text string) responses.InputItem { return responses.InputItem{Role: "user", Content: text} }
	answer := responses.InputItem{Role: "assistant", Content: "Réponse"}
	inputs := [][]responses.InputItem{
		{user("Q1")},
		{user("Q1"), answer, user("sans mesures")},
		{user("Q1"), answer, user("sans mesures"), answer, user("coupure")},
		{user("Q1"), answer, user("sans mesures"), answer, user("annulation")},
		{user("Q1"), answer, user("sans mesures"), answer, user("Q3")},
		{user("Q4")},
		{user("nouveau lancement")},
		{user("ligne 1")},
		{user("ligne 2")},
	}
	if tr.checks != 2 || len(tr.requests) != len(inputs) || len(tr.unexpected) != 0 {
		t.Fatalf("%d vérifications, %d générations, requêtes inattendues : %v", tr.checks, len(tr.requests), tr.unexpected)
	}
	for i, req := range tr.requests {
		instructions := agent.SystemInstructions
		if i >= 7 {
			instructions = ""
		}
		if req.Model != "exact" || !req.Stream || req.Store != nil || len(req.Tools) != 0 || req.Think != nil ||
			req.Instructions != instructions || !slices.Equal(req.Input, inputs[i]) {
			t.Fatalf("requête %d : %+v", i, req)
		}
	}
	for _, hidden := range []string{ollamaCloudConversationKey, "Authorization", "Bearer"} {
		if strings.Contains(trace, hidden) {
			t.Fatal("donnée confidentielle dans la trace")
		}
	}
	if strings.Count(trace, ">>> POST https://ollama.com/v1/responses") != len(inputs) ||
		strings.Count(trace, ">>> POST https://ollama.com/api/show") != tr.checks {
		t.Fatal("les routes Ollama Cloud doivent apparaître dans les traces")
	}
}
