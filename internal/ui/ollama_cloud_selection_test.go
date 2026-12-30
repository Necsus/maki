package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/responses"
)

const localCloudSelectionKey = "ollama_fictive-selection"

type ollamaCloudExchangeTransport struct {
	cloudTags     int
	cloudShows    int
	localTags     int
	localShows    int
	cloudChats    []responses.Request
	localChats    []responses.Request
	unexpected    []string
	cloudListBody string
	cloudShowBody map[string]string
	localListBody string
}

func newOllamaCloudExchangeTransport() *ollamaCloudExchangeTransport {
	return &ollamaCloudExchangeTransport{
		cloudListBody: `{"models":[{"name":"cloud-seul"},{"name":"commun"}]}`,
		cloudShowBody: map[string]string{
			"cloud-seul": `{"capabilities":["completion","thinking"],"thinking":{"values":[false,true],"default":false}}`,
			"commun":     `{"capabilities":["completion","tools","thinking"],"thinking":{"values":["low","medium","high"],"default":"medium"}}`,
		},
		localListBody: `{"models":[{"name":"local-seul"},{"name":"commun"}]}`,
	}
}

func streamResponse(text string, input, output int) string {
	return `data: {"type":"response.output_text.delta","delta":"` + text + `"}` + "\n\n" +
		fmt.Sprintf(`data: {"type":"response.completed","response":{"usage":{"input_tokens":%d,"output_tokens":%d}}}`, input, output) + "\n\n"
}

func (tr *ollamaCloudExchangeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	switch {
	case r.URL.Host == "ollama.com":
		if r.Header.Get("Authorization") != "Bearer "+localCloudSelectionKey {
			return nil, fmt.Errorf("clé Cloud absente ou incorrecte")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/tags":
			tr.cloudTags++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tr.cloudListBody))}, nil
		case "POST /api/show":
			tr.cloudShows++
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				return nil, err
			}
			body, ok := tr.cloudShowBody[payload["model"]]
			if !ok {
				return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		case "POST /v1/responses":
			var req responses.Request
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&req); err != nil {
				return nil, err
			}
			tr.cloudChats = append(tr.cloudChats, req)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(streamResponse("R cloud", 8, 2)))}, nil
		}
	case r.URL.Scheme == "http" && r.URL.Host == "127.0.0.1:11434":
		if r.Header.Get("Authorization") != "" {
			return nil, fmt.Errorf("clé transmise au serveur local")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/tags":
			tr.localTags++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tr.localListBody))}, nil
		case "POST /api/show":
			tr.localShows++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		case "GET /api/ps":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"models":[{"name":"commun","context_length":32768}]}`))}, nil
		case "POST /v1/responses":
			var req responses.Request
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&req); err != nil {
				return nil, err
			}
			tr.localChats = append(tr.localChats, req)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(streamResponse("R locale", 4, 2)))}, nil
		}
	}
	tr.unexpected = append(tr.unexpected, r.Method+" "+r.URL.String())
	return nil, fmt.Errorf("destination inattendue : %s %s", r.Method, r.URL)
}

func ollamaCloudSelectionActions(client *http.Client, contacts *[]string) ProviderActions {
	load := func(ctx context.Context, name, key string) (Catalog, error) {
		*contacts = append(*contacts, name)
		if name != "ollama" && name != "ollama-cloud" {
			return Catalog{}, fmt.Errorf("fournisseur inattendu : %s", name)
		}
		p, err := provider.New(name, "", key, client, nil)
		if err != nil {
			return Catalog{}, err
		}
		return Catalog{
			List: p.ListModels,
			Open: func(ctx context.Context, model string) (*agent.Agent, error) { return agent.New(ctx, p, model) },
			Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(p, model) },
		}, nil
	}
	return ProviderActions{Connect: load, WithoutLogin: load, KeyPolicy: provider.KeyPolicyFor}
}

func startLocalSelectionTUI(t *testing.T, tr *ollamaCloudExchangeTransport, contacts *[]string) *tui {
	t.Helper()
	client := &http.Client{Transport: tr}
	local, err := provider.New("ollama", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), local, "commun")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "commun"}, false)
	m.actions = ollamaCloudSelectionActions(client, contacts)
	m.useChoiceFile()
	finishModelTurn(t, m, "Q1")
	return m
}

func switchToCloudCommon(t *testing.T, m *tui) {
	t.Helper()
	submitModelTest(m, "/provider")
	focusProvider(t, m, "ollama-cloud")
	finishSelection(t, m, key(m, tea.KeyEnter))
	typeKeys(m, "comm")
	finishSelection(t, m, key(m, tea.KeyEnter))
}

func assertCloudHistoricalUsage(t *testing.T, m *tui) {
	t.Helper()
	if m.conversation.Estimate != nil || m.conversation.Usage.Input == nil || *m.conversation.Usage.Input != 4 {
		t.Fatalf("compteurs ou estimation inattendus : %+v", m.conversation)
	}
	if !strings.HasSuffix(m.footer(), "Context —") {
		t.Fatal(m.footer())
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "Estimated") || strings.Contains(m.inspection, "Input:") ||
		!strings.Contains(m.inspection, "user:\nQ1") || !strings.Contains(m.inspection, "assistant:\nR locale") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Current occupancy: —") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
}

func TestOllamaCloudAndLocalOffersRemainDistinct(t *testing.T) {
	path := temporaryChoicePath(t)
	storeTestKey(t, "ollama-cloud", localCloudSelectionKey)
	tr := newOllamaCloudExchangeTransport()
	var contacts []string
	m := startLocalSelectionTUI(t, tr, &contacts)
	if len(tr.localChats) != 1 || len(tr.cloudChats) != 0 {
		t.Fatal("conversation locale initiale manquante")
	}
	before := m.conversation

	submitModelTest(m, "/provider")
	if view := m.selectionView(); !strings.Contains(view, "❯ Ollama\n") || strings.Contains(view, "❯ Ollama Cloud") ||
		!strings.Contains(view, "  Ollama Cloud") || strings.Contains(view, "Ollama Cloud ✓") || strings.Contains(view, "Sign out") {
		t.Fatal(view)
	}
	if tr.cloudTags != 0 || tr.localTags != 0 || len(contacts) != 0 {
		t.Fatal("ouverture du menu ne doit contacter aucun fournisseur")
	}
	focusProvider(t, m, "ollama-cloud")
	if key(m, tea.KeyCtrlD) != nil || key(m, tea.KeyF1) != nil || m.selection.step != selectProvider ||
		tr.cloudTags != 0 || len(contacts) != 0 {
		t.Fatal("déplacement ou action annexe sur Ollama Cloud inattendu")
	}
	finishSelection(t, m, key(m, tea.KeyEnter))
	if m.selection.step != selectModel || m.selection.provider != "ollama-cloud" || tr.cloudTags != 1 ||
		len(tr.cloudChats) != 0 || len(tr.localChats) != 1 {
		t.Fatalf("catalogue Cloud non chargé : tags %d, contacts %v", tr.cloudTags, contacts)
	}
	if !strings.Contains(m.selectionView(), "Select a model · Ollama Cloud") ||
		m.selection.matches[m.selection.cursor] != "cloud-seul" || strings.Contains(m.selectionView(), "✓ Current") {
		t.Fatal("le modèle commun local ne doit pas être présélectionné dans le Cloud")
	}
	typeKeys(m, "COMM")
	if !slices.Equal(m.selection.matches, []string{"commun"}) || tr.cloudTags != 1 || len(tr.cloudChats) != 0 {
		t.Fatal("filtrage local du catalogue Cloud inattendu")
	}
	finishSelection(t, m, key(m, tea.KeyEnter))
	assertChoice(t, path, "ollama-cloud", "commun")
	if m.session.Provider != "ollama-cloud" || m.session.Model != "commun" ||
		!strings.Contains(m.header(), "Ollama Cloud · commun · default") {
		t.Fatal(m.header())
	}
	if tr.cloudShows != 1 {
		t.Fatalf("sélection Cloud doit lire /api/show une fois, reçu %d", tr.cloudShows)
	}
	if m.conversation != before || before.Estimate != nil {
		t.Fatal("changement de fournisseur non transactionnel")
	}
	assertCloudHistoricalUsage(t, m)

	finishModelTurn(t, m, "envoi cloud")
	if tr.cloudTags != 1 || tr.cloudShows != 1 || len(tr.cloudChats) != 1 || len(tr.localChats) != 1 || tr.cloudChats[0].Model != "commun" {
		t.Fatalf("envoi Cloud attendu : tags %d, shows %d, cloud %d, local %d", tr.cloudTags, tr.cloudShows, len(tr.cloudChats), len(tr.localChats))
	}
	wantCloud := []responses.InputItem{{Role: "user", Content: "Q1"}, {Role: "assistant", Content: "R locale"}, {Role: "user", Content: "envoi cloud"}}
	if !slices.Equal(tr.cloudChats[0].Input, wantCloud) {
		t.Fatalf("contexte transmis au Cloud : %+v", tr.cloudChats[0].Input)
	}

	submitModelTest(m, "/provider")
	if tr.cloudTags != 1 || tr.localTags != 0 || len(contacts) != 1 {
		t.Fatal("réouverture du menu avec contact inattendu")
	}
	focusProvider(t, m, "ollama")
	finishSelection(t, m, key(m, tea.KeyEnter))
	if m.selection.step != selectModel || m.selection.provider != "ollama" || tr.localTags != 1 ||
		len(tr.cloudChats) != 1 || len(tr.localChats) != 1 {
		t.Fatalf("catalogue local non chargé : tags locaux %d", tr.localTags)
	}
	if m.selection.matches[m.selection.cursor] != "local-seul" || strings.Contains(m.selectionView(), "✓ Current") {
		t.Fatal("le modèle commun Cloud ne doit pas être présélectionné dans Ollama local")
	}
	typeKeys(m, "COMM")
	finishSelection(t, m, key(m, tea.KeyEnter))
	assertChoice(t, path, "ollama", "commun")
	if !strings.Contains(m.header(), "ollama · commun") || strings.Contains(m.header(), "Ollama Cloud") {
		t.Fatal(m.header())
	}
	finishModelTurn(t, m, "retour local")
	if len(tr.localChats) != 2 || len(tr.cloudChats) != 1 || tr.cloudTags != 1 || tr.localChats[1].Model != "commun" {
		t.Fatalf("l’envoi local ne doit pas contacter le Cloud : cloud %d, local %d", len(tr.cloudChats), len(tr.localChats))
	}
	wantLocal := []responses.InputItem{{Role: "user", Content: "Q1"}, {Role: "assistant", Content: "R locale"},
		{Role: "user", Content: "envoi cloud"}, {Role: "assistant", Content: "R cloud"}, {Role: "user", Content: "retour local"}}
	if !slices.Equal(tr.localChats[1].Input, wantLocal) {
		t.Fatalf("contexte transmis à Ollama local : %+v", tr.localChats[1].Input)
	}

	cloudTags, localTags, localShows := tr.cloudTags, tr.localTags, tr.localShows
	m2 := newTUI(t.Context(), nil, SessionInfo{}, false)
	m2.actions = ollamaCloudSelectionActions(&http.Client{Transport: tr}, &contacts)
	m2.actions.Connect = func(context.Context, string, string) (Catalog, error) {
		t.Fatal("connexion interactive lors de la reprise")
		return Catalog{}, nil
	}
	m2.useChoiceFile()
	m2.saveChoice = func(modelChoice) error { t.Fatal("réécriture lors de la reprise"); return nil }
	runSelection(t, m2, m2.initSelection())
	if m2.agent == nil || m2.session.Provider != "ollama" || m2.session.Model != "commun" || m2.selection != nil ||
		tr.cloudTags != cloudTags || tr.localTags != localTags+1 || tr.localShows != localShows+1 {
		t.Fatalf("reprise locale incorrecte : session %+v, tags cloud %d, locaux %d", m2.session, tr.cloudTags, tr.localTags)
	}
	if submitModelTest(m2, "/model") != nil || !strings.Contains(m2.selectionView(), "commun  ✓ Current") {
		t.Fatal(m2.selectionView())
	}
	if len(tr.unexpected) != 0 {
		t.Fatalf("requêtes inattendues : %v", tr.unexpected)
	}
}

func TestOllamaCloudRestoreFailures(t *testing.T) {
	const (
		exact = `{"name":"exact","capabilities":["completion"]}`
		other = `{"name":"other","capabilities":["completion"]}`
		both  = `{"models":[` + exact + `,` + other + `]}`
		only  = `{"models":[` + other + `]}`
		empty = `{"models":[]}`
	)
	for _, tc := range []struct {
		name, first, second, problem string
		key                          bool
		calls                        int
		step                         selectionStep
	}{
		{"sans clé", "", "", "settings.json", false, 0, selectProvider},
		{"clé refusée", "401", "", "API key rejected", true, 1, selectProvider},
		{"accès refusé", "403", "", "HTTP 403", true, 1, selectProvider},
		{"catalogue vide", empty, "", "no longer available", true, 1, selectModel},
		{"modèle absent", only, "", "no longer available", true, 1, selectModel},
		{"modèle retiré après la liste", both, "404", "model unavailable", true, 2, selectModel},
		{"accès perdu après la liste", both, "403", "HTTP 403", true, 2, selectProvider},
		{"délai catalogue dépassé", "timeout", "", "timed out", true, 1, selectProvider},
		{"délai vérification dépassé", both, "timeout", "timed out", true, 2, selectProvider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := temporaryChoicePath(t)
			choice := modelChoice{Provider: "ollama-cloud", Model: "exact"}
			if err := choice.save(path); err != nil {
				t.Fatal(err)
			}
			if tc.key {
				storeTestKey(t, "ollama-cloud", localCloudSelectionKey)
			}
			calls := 0
			client := &http.Client{Transport: selectionTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				wantMethod, wantURL := http.MethodGet, "https://ollama.com/api/tags"
				if calls == 2 {
					wantMethod, wantURL = http.MethodPost, "https://ollama.com/api/show"
				}
				if calls > tc.calls || req.Method != wantMethod || req.URL.String() != wantURL ||
					req.Header.Get("Authorization") != "Bearer "+localCloudSelectionKey {
					return nil, fmt.Errorf("requête inattendue : %s %s", req.Method, req.URL)
				}
				body := []string{tc.first, tc.second}[calls-1]
				switch body {
				case "401":
					return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
				case "403":
					return &http.Response{StatusCode: http.StatusForbidden, Body: http.NoBody}, nil
				case "404":
					return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
				case "timeout":
					return nil, context.DeadlineExceeded
				default:
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
				}
			})}
			var contacts []string
			m := newTUI(t.Context(), nil, SessionInfo{}, false)
			m.actions = ollamaCloudSelectionActions(client, &contacts)
			m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
				t.Fatal("connexion interactive lors de la reprise")
				return Catalog{}, nil
			}
			m.useChoiceFile()
			for cmd := m.initSelection(); cmd != nil; {
				cmd = finishSelection(t, m, cmd)
			}
			wantContacts := []string{"ollama-cloud"}
			if tc.calls == 0 {
				wantContacts = nil
			}
			if calls != tc.calls || !slices.Equal(contacts, wantContacts) || m.agent != nil || m.session.Provider != "" ||
				m.selection.step != tc.step || !strings.Contains(m.selection.problem, tc.problem) {
				t.Fatalf("appels %d, contacts %v, étape %v, problème %q, vue %s", calls, contacts, m.selection.step, m.selection.problem, m.View())
			}
			if tc.step == selectModel && m.selection.provider != "ollama-cloud" {
				t.Fatal("le catalogue Cloud doit rester actif")
			}
			if tc.step == selectProvider && providerChoices[m.selection.cursor] != "ollama-cloud" {
				t.Fatal("le sélecteur doit rester sur Ollama Cloud, jamais basculer sur Ollama local")
			}
			if tc.name == "modèle absent" && !slices.Equal(m.selection.matches, []string{"other"}) {
				t.Fatal("le modèle retiré ne doit pas être proposé")
			}
			assertChoice(t, path, "ollama-cloud", "exact")
		})
	}
}

func TestOllamaCloudRestoreSuccess(t *testing.T) {
	path := temporaryChoicePath(t)
	storeTestKey(t, "ollama-cloud", localCloudSelectionKey)
	if err := (modelChoice{Provider: "ollama-cloud", Model: "commun"}).save(path); err != nil {
		t.Fatal(err)
	}
	tr := newOllamaCloudExchangeTransport()
	var contacts []string
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.actions = ollamaCloudSelectionActions(&http.Client{Transport: tr}, &contacts)
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
		t.Fatal("connexion interactive lors de la reprise")
		return Catalog{}, nil
	}
	m.useChoiceFile()
	m.saveChoice = func(modelChoice) error { t.Fatal("réécriture lors de la reprise"); return nil }
	runSelection(t, m, m.initSelection())
	if m.agent == nil || m.session.Provider != "ollama-cloud" || m.session.Model != "commun" || m.selection != nil ||
		tr.cloudTags != 1 || tr.cloudShows != 1 || len(tr.cloudChats) != 0 || len(tr.localChats) != 0 || len(contacts) != 1 || len(tr.unexpected) != 0 {
		t.Fatalf("reprise Cloud incorrecte : session %+v, tags %d, shows %d, contacts %v", m.session, tr.cloudTags, tr.cloudShows, contacts)
	}
	if cmd := submitModelTest(m, "/model"); cmd != nil || m.selection.matches[m.selection.cursor] != "commun" ||
		!strings.Contains(m.selectionView(), "commun  ✓ Current") {
		t.Fatal(m.selectionView())
	}
}

func TestOllamaCloudReasoningSelectionAndRestore(t *testing.T) {
	path := temporaryChoicePath(t)
	storeTestKey(t, "ollama-cloud", localCloudSelectionKey)
	tr := newOllamaCloudExchangeTransport()
	var contacts []string
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama-cloud"}, false)
	m.actions = ollamaCloudSelectionActions(&http.Client{Transport: tr}, &contacts)
	m.useChoiceFile()
	m.resize(100, 24)
	finishSelection(t, m, m.Init())
	key(m, tea.KeyDown) // commun
	finishSelection(t, m, key(m, tea.KeyEnter))
	if !strings.Contains(m.header(), "Ollama Cloud · commun · default") || tr.cloudTags != 1 || tr.cloudShows != 1 || len(tr.cloudChats) != 0 {
		t.Fatalf("header=%q tags=%d shows=%d chats=%d", m.header(), tr.cloudTags, tr.cloudShows, len(tr.cloudChats))
	}
	key(m, tea.KeyShiftTab)
	key(m, tea.KeyShiftTab)
	if !strings.Contains(m.header(), "Ollama Cloud · commun · medium") {
		t.Fatalf("header=%q", m.header())
	}
	assertChoiceReasoning(t, path, "ollama-cloud", "commun", "medium")
	key(m, tea.KeyShiftTab)
	if !strings.Contains(m.header(), "Ollama Cloud · commun · high") {
		t.Fatalf("header=%q", m.header())
	}
	key(m, tea.KeyShiftTab)
	if !strings.Contains(m.header(), "Ollama Cloud · commun · default") {
		t.Fatalf("header=%q", m.header())
	}
	assertChoice(t, path, "ollama-cloud", "commun")

	key(m, tea.KeyShiftTab)
	key(m, tea.KeyShiftTab) // medium
	assertChoiceReasoning(t, path, "ollama-cloud", "commun", "medium")

	m2 := newTUI(t.Context(), nil, SessionInfo{}, false)
	m2.actions = ollamaCloudSelectionActions(&http.Client{Transport: tr}, &contacts)
	m2.useChoiceFile()
	m2.resize(100, 24)
	runSelection(t, m2, m2.initSelection())
	if !strings.Contains(m2.header(), "Ollama Cloud · commun · medium") || len(tr.cloudChats) != 0 {
		t.Fatalf("reprise reasoning=%q chats=%d", m2.header(), len(tr.cloudChats))
	}

	submitModelTest(m2, "/model")
	key(m2, tea.KeyUp) // cloud-seul (booléen)
	finishSelection(t, m2, key(m2, tea.KeyEnter))
	if !strings.Contains(m2.header(), "Ollama Cloud · cloud-seul · default") {
		t.Fatalf("header=%q", m2.header())
	}
	key(m2, tea.KeyShiftTab)
	if !strings.Contains(m2.header(), "Ollama Cloud · cloud-seul · off") {
		t.Fatalf("header=%q", m2.header())
	}
	key(m2, tea.KeyShiftTab)
	if !strings.Contains(m2.header(), "Ollama Cloud · cloud-seul · on") {
		t.Fatalf("header=%q", m2.header())
	}
}

type selectionTransport func(*http.Request) (*http.Response, error)

func (f selectionTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestOllamaCloudFirstPromptTransfersLocalContext(t *testing.T) {
	for _, clear := range []bool{false, true} {
		t.Run(fmt.Sprintf("clear=%t", clear), func(t *testing.T) {
			path := temporaryChoicePath(t)
			storeTestKey(t, "ollama-cloud", localCloudSelectionKey)
			tr := newOllamaCloudExchangeTransport()
			var contacts []string
			m := startLocalSelectionTUI(t, tr, &contacts)
			switchToCloudCommon(t, m)
			if clear {
				submitModelTest(m, "/clear")
			}
			finishModelTurn(t, m, "premier cloud")
			if len(tr.cloudChats) != 1 || len(tr.localChats) != 1 {
				t.Fatalf("envois cloud %d, locaux %d", len(tr.cloudChats), len(tr.localChats))
			}
			want := []responses.InputItem{{Role: "user", Content: "premier cloud"}}
			if !clear {
				want = append([]responses.InputItem{{Role: "user", Content: "Q1"}, {Role: "assistant", Content: "R locale"}}, want...)
			}
			if !slices.Equal(tr.cloudChats[0].Input, want) || tr.cloudChats[0].Instructions != agent.SystemInstructions {
				t.Fatalf("premier envoi Cloud : %+v", tr.cloudChats[0])
			}
			assertChoice(t, path, "ollama-cloud", "commun")
			if len(tr.unexpected) != 0 {
				t.Fatalf("requêtes inattendues : %v", tr.unexpected)
			}
		})
	}
}

func TestOllamaCloudProviderAloneOpensCatalog(t *testing.T) {
	t.Run("avec clé", func(t *testing.T) {
		path := temporaryChoicePath(t)
		storeTestKey(t, "ollama-cloud", localCloudSelectionKey)
		tr := newOllamaCloudExchangeTransport()
		var contacts []string
		m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama-cloud"}, false)
		m.actions = ollamaCloudSelectionActions(&http.Client{Transport: tr}, &contacts)
		m.useChoiceFile()
		finishSelection(t, m, m.Init())
		if m.agent != nil || m.selection.step != selectModel || m.selection.provider != "ollama-cloud" ||
			!slices.Equal(m.selection.matches, []string{"cloud-seul", "commun"}) || tr.cloudTags != 1 || len(tr.cloudChats) != 0 ||
			m.session.Provider != "ollama-cloud" || m.session.Model != "" {
			t.Fatalf("catalogue Cloud attendu : %+v, tags %d", m.selection, tr.cloudTags)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("choix écrit avant validation : %v", err)
		}
	})
	t.Run("sans clé", func(t *testing.T) {
		temporaryChoicePath(t)
		tr := newOllamaCloudExchangeTransport()
		var contacts []string
		m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama-cloud"}, false)
		m.actions = ollamaCloudSelectionActions(&http.Client{Transport: tr}, &contacts)
		m.useChoiceFile()
		if cmd := m.Init(); cmd != nil || m.selection == nil || m.selection.step != enterKey ||
			m.selection.provider != "ollama-cloud" || len(contacts) != 0 || tr.cloudTags != 0 ||
			!strings.Contains(m.selectionView(), "API key · Ollama Cloud") {
			t.Fatalf("panneau de clé attendu : %+v / %s", m.selection, m.selectionView())
		}
		key(m, tea.KeyEsc)
		if m.selection == nil || m.selection.step != selectProvider || providerChoices[m.selection.cursor] != "ollama-cloud" ||
			len(contacts) != 0 || tr.cloudTags != 0 {
			t.Fatalf("Échap doit revenir au menu sans contact : %s", m.selectionView())
		}
	})
}

func TestOllamaCloudLateSelectionAfterEscapeIgnored(t *testing.T) {
	path := temporaryChoicePath(t)
	storeTestKey(t, "ollama-cloud", localCloudSelectionKey)
	tr := newOllamaCloudExchangeTransport()
	var contacts []string
	m := startLocalSelectionTUI(t, tr, &contacts)
	beforeAgent, beforeConversation, beforeSession := m.agent, m.conversation, m.session
	submitModelTest(m, "/provider")
	focusProvider(t, m, "ollama-cloud")
	load := key(m, tea.KeyEnter)
	if tr.cloudTags != 0 {
		t.Fatal("la tâche ne doit pas contacter le Cloud avant son exécution")
	}
	late := load()
	key(m, tea.KeyEsc)
	m.Update(late)
	if m.agent != beforeAgent || m.conversation != beforeConversation || m.session != beforeSession ||
		len(tr.cloudChats) != 0 || tr.cloudTags != 1 {
		t.Fatal("un résultat tardif ne doit pas modifier la session")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("choix écrit malgré l’annulation : %v", err)
	}
}
