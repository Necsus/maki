package ui

import (
	"context"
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

func openCodeSelectionActions(t *testing.T, client *http.Client, contacts *[]string) ProviderActions {
	t.Helper()
	load := func(_ context.Context, name, key string) (Catalog, error) {
		*contacts = append(*contacts, name)
		if name != "opencode" && name != "opencode-go" {
			t.Fatalf("fournisseur inattendu : %s", name)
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
	return ProviderActions{
		Connect:      load,
		WithoutLogin: load,
		KeyPolicy:    provider.KeyPolicyFor,
		ConnectCopilot: func(context.Context, io.Writer) (Catalog, error) {
			t.Fatal("connexion Copilot inattendue")
			return Catalog{}, nil
		},
		LogoutOpenAI: func(context.Context) error { t.Fatal("déconnexion ChatGPT inattendue"); return nil },
	}
}

type openCodeSelectionTransport func(*http.Request) (*http.Response, error)

func (f openCodeSelectionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestOpenCodeOffersRemainDistinct(t *testing.T) {
	for _, tc := range []struct {
		first, next string
		clear       bool
	}{
		{"opencode-go", "opencode", false},
		{"opencode", "opencode-go", true},
	} {
		t.Run(tc.first, func(t *testing.T) {
			path := temporaryChoicePath(t)
			storeTestKey(t, "opencode", openCodeConversationKey)
			storeTestKey(t, "opencode-go", openCodeConversationKey)
			usage, goPlan := &openCodeTransport{}, &openCodeTransport{goPlan: true}
			client := &http.Client{Transport: openCodeSelectionTransport(func(req *http.Request) (*http.Response, error) {
				if strings.HasPrefix(req.URL.Path, "/inference/go/") {
					return goPlan.RoundTrip(req)
				}
				return usage.RoundTrip(req)
			})}
			var contacts []string
			m := selectionTestTUI(t, "ollama", &modelBackend{})
			m.actions = openCodeSelectionActions(t, client, &contacts)
			m.useChoiceFile()
			finishModelTurn(t, m, "Q1")
			local := m.conversation
			showOpenCodeOffers(t, m, tc.first)
			if len(contacts) != 0 || usage.checks+goPlan.checks != 0 {
				t.Fatal("contact OpenCode avant de choisir une offre")
			}
			finishSelection(t, m, key(m, tea.KeyEnter))
			pickSharedOpenCodeModel(t, m, tc.first)
			assertChoice(t, path, tc.first, "exact")
			if m.conversation != local || local.Estimate != nil || usage.checks+goPlan.checks != 1 || len(usage.requests)+len(goPlan.requests) != 0 {
				t.Fatal("la sélection ne doit que charger le catalogue et invalider l’ancienne estimation")
			}
			assertHistoricalUsage(t, m)
			first, next := usage, goPlan
			if tc.first == "opencode-go" {
				first, next = goPlan, usage
			}
			assertOpenCodeRestored(t, m.actions, tc.first)
			if first.checks != 3 || len(first.requests) != 0 || next.checks != 0 {
				t.Fatal("la reprise doit vérifier uniquement l’offre mémorisée, sans générer")
			}

			wantInput := []responses.InputItem{{Role: "user", Content: "Q1"}, {Role: "assistant", Content: "R1"}, {Role: "user", Content: "envoi 1"}}
			if tc.clear {
				submitModelTest(m, "/clear")
				wantInput = wantInput[2:]
			}
			finishModelTurn(t, m, "envoi 1")
			if first.checks != 4 || len(first.requests) != 1 || next.checks != 0 || len(next.requests) != 0 ||
				first.requests[0].Model != "exact" || !slices.Equal(first.requests[0].Input, wantInput) {
				t.Fatal("route du premier envoi ou contexte local incorrect")
			}

			showOpenCodeOffers(t, m, tc.next)
			late := key(m, tea.KeyEnter)()
			active, before := m.agent, m.conversation
			key(m, tea.KeyEsc)
			showOpenCodeOffers(t, m, tc.next)
			load := key(m, tea.KeyEnter)
			m.Update(late)
			if m.agent != active || m.conversation != before || m.selection.catalog != nil || next.checks != 1 || len(next.requests) != 0 {
				t.Fatal("résultat tardif appliqué à la session ou au nouveau menu")
			}
			assertChoice(t, path, tc.first, "exact")
			finishSelection(t, m, load)
			if tc.next == "opencode" && m.selection.matches[m.selection.cursor] != "credits" {
				t.Fatal("ne pas présélectionner le modèle commun de l’autre offre")
			}
			pickSharedOpenCodeModel(t, m, tc.next)
			assertChoice(t, path, tc.next, "exact")
			if next.checks != 2 || len(next.requests) != 0 {
				t.Fatal("génération ou vérification lors de la validation dans le menu")
			}
			finishModelTurn(t, m, "envoi 2")
			if next.checks != 3 || len(next.requests) != 1 || next.requests[0].Model != "exact" || len(first.requests) != 1 {
				t.Fatal("le modèle commun doit utiliser la nouvelle route")
			}
			assertOpenCodeRestored(t, m.actions, tc.next)
			if next.checks != 5 || len(next.requests) != 1 || !slices.Equal(contacts, []string{tc.first, tc.first, tc.next, tc.next, tc.next}) ||
				len(usage.unexpected)+len(goPlan.unexpected) != 0 {
				t.Fatalf("accès aux catalogues incorrects : %v", contacts)
			}
		})
	}
}

func showOpenCodeOffers(t *testing.T, m *tui, offer string) {
	t.Helper()
	submitModelTest(m, "/provider")
	focusProvider(t, m, offer)
	if view := m.selectionView(); !strings.Contains(view, "OpenCode (pay as you go)") || !strings.Contains(view, "OpenCode Go") ||
		strings.Contains(view, "✓") || strings.Contains(view, "Sign out") {
		t.Fatal(view)
	}
	if key(m, tea.KeyCtrlD) != nil || key(m, tea.KeyF1) != nil || m.selection.step != selectProvider {
		t.Fatal("action annexe proposée pour OpenCode")
	}
}

func pickSharedOpenCodeModel(t *testing.T, m *tui, offer string) {
	t.Helper()
	other, exclusive := "forfait", "credits"
	if offer == "opencode-go" {
		other, exclusive = exclusive, other
	}
	if !slices.Contains(m.selection.matches, exclusive) || slices.Contains(m.selection.matches, other) {
		t.Fatal(m.selectionView())
	}
	typeKeys(m, other)
	if len(m.selection.matches) != 0 || key(m, tea.KeyEnter) != nil {
		t.Fatal("filtre non limité à l’offre choisie")
	}
	key(m, tea.KeyCtrlU)
	typeKeys(m, "EXAC")
	if !slices.Equal(m.selection.matches, []string{"exact"}) {
		t.Fatal(m.selectionView())
	}
	pickModel(t, m)
	label := (SessionInfo{Provider: offer}).providerLabel()
	if m.session.Provider != offer || !strings.Contains(m.header(), label+" · exact") {
		t.Fatal(m.header())
	}
}

func assertOpenCodeRestored(t *testing.T, actions ProviderActions, offer string) {
	t.Helper()
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.actions = actions
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
		t.Fatal("connexion interactive lors de la reprise")
		return Catalog{}, nil
	}
	m.useChoiceFile()
	m.saveChoice = func(modelChoice) error { t.Fatal("réécriture lors de la reprise"); return nil }
	finishSelection(t, m, finishSelection(t, m, m.initSelection()))
	if m.agent == nil || m.session.Provider != offer || m.session.Model != "exact" || m.selection != nil ||
		submitModelTest(m, "/model") != nil || !strings.Contains(m.selectionView(), "❯ exact  ✓ Current") {
		t.Fatal(m.View())
	}
}

func TestOpenCodeExplicitPicker(t *testing.T) {
	path := temporaryChoicePath(t)
	storeTestKey(t, "opencode", openCodeConversationKey)
	storeTestKey(t, "opencode-go", openCodeConversationKey)
	if err := (modelChoice{Provider: "opencode", Model: "exact"}).save(path); err != nil {
		t.Fatal(err)
	}
	for _, offer := range []string{"opencode-go", "opencode"} {
		tr := &openCodeTransport{goPlan: offer == "opencode-go"}
		var contacts []string
		m := newTUI(t.Context(), nil, SessionInfo{Provider: offer}, false)
		m.actions = openCodeSelectionActions(t, &http.Client{Transport: tr}, &contacts)
		m.useChoiceFile()
		finishSelection(t, m, m.initSelection())
		if m.selection.provider != offer || m.selection.matches[m.selection.cursor] != "exact" || m.agent != nil ||
			!slices.Equal(contacts, []string{offer}) || tr.checks != 1 || len(tr.requests)+len(tr.unexpected) != 0 {
			t.Fatal(m.View())
		}
		key(m, tea.KeyEsc)
		assertChoice(t, path, "opencode", "exact")
	}
}

func TestOpenCodeRestoreFailures(t *testing.T) {
	const exact = `{"id":"exact","type":"chat","modalities":{"input":["text"],"output":["text"]}}`
	const other = `{"id":"other","type":"chat","modalities":{"input":["text"],"output":["text"]}}`
	available, removed := `{"data":[`+exact+`,`+other+`]}`, `{"data":[`+other+`]}`
	for _, tc := range []struct {
		name, first, second, problem string
		calls                        int
		step                         selectionStep
	}{
		{"sans clé", "", "", "settings.json", 0, selectProvider},
		{"accès Go refusé", "403", "", "HTTP 403", 1, selectProvider},
		{"accès perdu après la liste", available, "403", "HTTP 403", 2, selectProvider},
		{"catalogue vide", `{"data":[]}`, "", "no verifiable", 1, selectProvider},
		{"modèle absent", removed, "", "no longer available", 1, selectModel},
		{"modèle retiré après la liste", available, removed, "model unavailable", 2, selectModel},
		{"délai catalogue dépassé", "timeout", "", "timed out", 1, selectProvider},
		{"délai vérification dépassé", available, "timeout", "timed out", 2, selectProvider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := temporaryChoicePath(t)
			choice := modelChoice{Provider: "opencode-go", Model: "exact"}
			if err := choice.save(path); err != nil {
				t.Fatal(err)
			}
			if tc.calls != 0 {
				storeTestKey(t, choice.Provider, openCodeConversationKey)
			}
			calls := 0
			client := &http.Client{Transport: openCodeSelectionTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > tc.calls || req.Method != http.MethodGet || req.URL.String() != "https://opencode.ai/inference/go/v1/models" {
					t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
				}
				body := []string{tc.first, tc.second}[calls-1]
				switch body {
				case "403":
					return &http.Response{StatusCode: 403, Body: http.NoBody}, nil
				case "timeout":
					return nil, context.DeadlineExceeded
				default:
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
				}
			})}
			m := newTUI(t.Context(), nil, SessionInfo{}, false)
			var contacts []string
			m.actions = openCodeSelectionActions(t, client, &contacts)
			m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
				t.Fatal("connexion interactive lors de la reprise")
				return Catalog{}, nil
			}
			m.useChoiceFile()
			for cmd := m.initSelection(); cmd != nil; {
				cmd = finishSelection(t, m, cmd)
			}
			wantContacts := []string{choice.Provider}
			if tc.calls == 0 {
				wantContacts = nil
			}
			if calls != tc.calls || !slices.Equal(contacts, wantContacts) || m.agent != nil || m.session.Provider != "" ||
				m.selection.step != tc.step || !strings.Contains(m.selection.problem, tc.problem) {
				t.Fatalf("appels : %d, contacts : %v, écran : %s", calls, contacts, m.View())
			}
			if tc.step == selectModel && (m.selection.provider != choice.Provider || !slices.Equal(m.selection.matches, []string{"other"})) {
				t.Fatal("le modèle retiré ne doit pas être proposé ni remplacé automatiquement")
			}
			assertChoice(t, path, choice.Provider, choice.Model)
		})
	}
}
