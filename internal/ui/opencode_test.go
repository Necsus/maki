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
	"github.com/necsus/maki/internal/version"
)

const openCodeConversationKey = "oc_sk_fictive-pour-conversation"

type openCodeTurnRequest struct {
	responses.Request
	session string
}

type openCodeTransport struct {
	requests   []openCodeTurnRequest
	checks     int
	goPlan     bool
	unexpected []string
}

func (tr *openCodeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	catalog, responsesURL := "https://opencode.ai/inference/v1/models", "https://opencode.ai/inference/openai/v1/responses"
	const exact = `{"id":"exact","type":"chat","modalities":{"input":["text"],"output":["text"]},"cost":{"text":{"input":{"price":1},"output":{"price":2}}},"limit":{"context":65536},"api":{"messages":{"base_url":"https://ignore.example/"}}}`
	list := `{"data":[` + exact + `,` + strings.Replace(exact, `"id":"exact"`, `"id":"credits"`, 1) + `]}`
	if tr.goPlan {
		catalog, responsesURL = "https://opencode.ai/inference/go/v1/models", "https://opencode.ai/inference/go/openai/v1/responses"
		list = `{"data":[` + exact + `,{"id":"forfait","type":"chat","modalities":{"input":["text"],"output":["text"]}}]}`
	}
	if r.Header.Get("User-Agent") != "Maki/"+version.Tag || r.Header.Get("Authorization") != "Bearer "+openCodeConversationKey {
		return nil, fmt.Errorf("en-têtes Maki manquants")
	}
	var body string
	switch r.Method + " " + r.URL.String() {
	case "GET " + catalog:
		tr.checks++
		body = list
	case "POST " + responsesURL:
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
		tr.unexpected = append(tr.unexpected, r.Method+" "+r.URL.String())
		return nil, fmt.Errorf("destination inattendue : %s %s", r.Method, r.URL)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestOpenCodeConversationRouting(t *testing.T) {
	tr := &openCodeTransport{}
	p, err := provider.New("opencode", "", openCodeConversationKey, &http.Client{Transport: tr}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "exact")
	if err != nil {
		t.Fatal(err)
	}
	info := SessionInfo{Provider: "opencode", Model: "exact"}
	m := newTUI(t.Context(), a, info, false)
	if !strings.Contains(m.header(), "OpenCode (pay as you go) · exact") {
		t.Fatal(m.header())
	}
	finishModelTurn(t, m, "coupure")
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Q1") || strings.Contains(m.inspection, "Cached:") || strings.Contains(m.inspection, "Estimated") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "  Cache read: 0   Cache write: —") ||
		!strings.Contains(m.inspection, "Current occupancy: 10 tokens · Window: 65536") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
	finishModelTurn(t, m, "coupure")
	finishModelTurn(t, m, "Q2")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Q2") || strings.Contains(m.inspection, "coupure") ||
		strings.Contains(m.inspection, "Cached:") || strings.Contains(m.inspection, "Estimated") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "  Cache read: —   Cache write: —") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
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

func TestOpenCodeGoConversationRouting(t *testing.T) {
	path := temporaryChoicePath(t)
	tr := &openCodeTransport{goPlan: true}
	var trace strings.Builder
	p, err := provider.New("opencode-go", "", openCodeConversationKey, &http.Client{Transport: tr}, func(format string, args ...any) {
		fmt.Fprintf(&trace, format, args...)
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "exact")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "opencode-go", Model: "exact"}, false)
	m.useChoiceFile()
	m.actions.Connect = func(_ context.Context, name, _ string) (Catalog, error) {
		if name != "opencode-go" {
			t.Fatalf("catalogue inattendu : %s", name)
		}
		return Catalog{List: p.ListModels, Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(p, model) }}, nil
	}
	if !strings.Contains(m.header(), "OpenCode Go · exact") {
		t.Fatal(m.header())
	}
	finishModelTurn(t, m, "Q1")
	finishModelTurn(t, m, "Q2")
	finishSelection(t, m, submitModelTest(m, "/model"))
	typeKeys(m, "forfait")
	pickModel(t, m)
	assertChoice(t, path, "opencode-go", "forfait")
	if !strings.Contains(m.header(), "OpenCode Go · forfait") {
		t.Fatal(m.header())
	}
	finishModelTurn(t, m, "coupure")
	if !strings.Contains(m.current().notice, "Partial response") {
		t.Fatal(m.current().notice)
	}
	finishModelTurn(t, m, "Q3")
	submitModelTest(m, "/clear")
	finishModelTurn(t, m, "après clear")
	out := &terminalText{file: io.Discard, conversation: initialContext(false)}
	if err := out.runText(t.Context(), m.agent, strings.NewReader("ligne 1\nligne 2\n"), false); err != nil {
		t.Fatal(err)
	}
	checkOpenCodeGoConversations(t, tr, trace.String())
}

func checkOpenCodeGoConversations(t *testing.T, tr *openCodeTransport, trace string) {
	t.Helper()
	models := []string{"exact", "exact", "forfait", "forfait", "forfait", "forfait", "forfait"}
	if tr.checks != 3 || len(tr.requests) != len(models) || len(tr.unexpected) != 0 {
		t.Fatalf("%d vérifications de catalogue, %d générations, requêtes inattendues : %v", tr.checks, len(tr.requests), tr.unexpected)
	}
	seen := map[string]bool{}
	for i, req := range tr.requests {
		if req.Model != models[i] || req.session == "" || (i < 4 && req.session != tr.requests[0].session) || (i >= 4 && seen[req.session]) {
			t.Fatalf("modèle ou identifiant de session incorrect à la requête %d", i)
		}
		if strings.Contains(trace, req.session) {
			t.Fatalf("identifiant de session tracé à la requête %d", i)
		}
		seen[req.session] = true
	}
	var context []string
	for _, msg := range tr.requests[3].Input {
		context = append(context, msg.Content)
	}
	if !slices.Equal(context, []string{"Q1", "Réponse", "Q2", "Réponse", "Q3"}) {
		t.Fatalf("contexte après changement de modèle et coupure : %v", context)
	}
	for i, question := range []string{"après clear", "ligne 1", "ligne 2"} {
		if !slices.Equal(tr.requests[i+4].Input, []responses.InputItem{{Role: "user", Content: question}}) {
			t.Fatalf("contexte non indépendant pour %q", question)
		}
	}
	if strings.Count(trace, ">>> GET https://opencode.ai/inference/go/v1/models") != tr.checks ||
		strings.Count(trace, ">>> POST https://opencode.ai/inference/go/openai/v1/responses") != len(models) {
		t.Fatal("les routes Go doivent apparaître dans les traces")
	}
	for _, hidden := range []string{openCodeConversationKey, "x-opencode-session", "Authorization", "User-Agent", "https://opencode.ai/inference/openai/"} {
		if strings.Contains(trace, hidden) {
			t.Fatal("en-tête ou route à l’usage dans la trace")
		}
	}
}

func checkOpenCodeConversations(t *testing.T, tr *openCodeTransport) {
	t.Helper()
	user := func(text string) responses.InputItem { return responses.InputItem{Role: "user", Content: text} }
	answer := responses.InputItem{Role: "assistant", Content: "Réponse"}
	inputs := [][]responses.InputItem{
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
