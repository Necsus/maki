package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/settings"
)

type keyedContact struct {
	name, key string
}

type rejectedKeyError struct{ message string }

func (e rejectedKeyError) Error() string { return e.message }
func (e rejectedKeyError) Unwrap() error { return provider.ErrKeyRejected }

type keyedHarness struct {
	contacts []keyedContact
	reject   map[string]int
	require  map[string]bool
	rawLeak  bool
}

func (h *keyedHarness) actions() ProviderActions {
	load := func(_ context.Context, name, key string) (Catalog, error) {
		h.contacts = append(h.contacts, keyedContact{name, key})
		failure := func(status int) error {
			message := fmt.Sprintf("%s: API key rejected (HTTP %d)", KeyLabel(name), status)
			if h.rawLeak {
				message += " raw " + key
			}
			return rejectedKeyError{message: message}
		}
		if status, rejected := h.reject[key]; rejected && key != "" {
			return Catalog{}, failure(status)
		}
		if h.require[name] && key == "" {
			return Catalog{}, failure(401)
		}
		b := &modelBackend{models: []string{"model-a", "model-b"}}
		return b.catalog(), nil
	}
	return ProviderActions{Connect: load, WithoutLogin: load, KeyPolicy: provider.KeyPolicyFor}
}

func runSelection(t *testing.T, m *tui, cmd tea.Cmd) {
	t.Helper()
	for steps := 0; cmd != nil; steps++ {
		if steps > 8 {
			t.Fatal("boucle de sélection inattendue")
		}
		cmd = finishSelection(t, m, cmd)
	}
}

func TestKeyPromptForRequiredAndOptionalProviders(t *testing.T) {
	const typedKey = "oc_sk_test-valid-1"
	for _, name := range []string{"opencode", "opencode-go", "omlx", "ollama-cloud"} {
		t.Run(name, func(t *testing.T) {
			path := temporaryChoicePath(t)
			t.Setenv("OPENCODE_API_KEY", "env-must-be-ignored")
			t.Setenv("OMLX_API_KEY", "env-must-be-ignored")
			t.Setenv("OLLAMA_API_KEY", "env-must-be-ignored")
			h := &keyedHarness{require: map[string]bool{"omlx": true}}
			m := newTUI(t.Context(), nil, SessionInfo{}, false)
			m.actions = h.actions()
			m.useChoiceFile()
			runSelection(t, m, m.Init())
			focusProvider(t, m, name)
			runSelection(t, m, key(m, tea.KeyEnter))

			wantContacts := 0
			if name == "omlx" {
				wantContacts = 1
			}
			if m.selection == nil || m.selection.step != enterKey || len(h.contacts) != wantContacts {
				t.Fatalf("panneau ou contacts inattendus : contacts %v, vue %s", h.contacts, m.View())
			}
			if wantContacts == 1 && h.contacts[0].key != "" {
				t.Fatalf("oMLX doit d’abord essayer sans clé : %v", h.contacts)
			}
			view := m.View()
			if !strings.Contains(view, KeyLabel(name)) || !strings.Contains(view, settingsDisplayPath()) ||
				strings.Contains(view, "OPENCODE_API_KEY") || strings.Contains(view, "OMLX_API_KEY") ||
				strings.Contains(view, "OLLAMA_API_KEY") || strings.Contains(view, "env-must-be-ignored") {
				t.Fatalf("panneau incomplet ou sensible : %s", view)
			}
			if _, err := os.Stat(settings.File()); !os.IsNotExist(err) {
				t.Fatalf("fichier créé avant validation : %v", err)
			}

			typeKeys(m, typedKey)
			if strings.Contains(m.View(), typedKey) {
				t.Fatal("clé affichée pendant la frappe")
			}
			runSelection(t, m, key(m, tea.KeyEnter))
			if m.selection == nil || m.selection.step != selectModel || len(m.selection.matches) != 2 {
				t.Fatalf("catalogue non chargé : %s", m.View())
			}
			if len(h.contacts) != wantContacts+1 || h.contacts[len(h.contacts)-1] != (keyedContact{name, typedKey}) {
				t.Fatalf("contacts après validation : %v", h.contacts)
			}
			if strings.Contains(m.View(), typedKey) {
				t.Fatal("clé affichée après validation")
			}
			if got, err := settings.ReadKey(settings.File(), name); err != nil || got != typedKey {
				t.Fatalf("clé enregistrée : %q, %v", got, err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), "settings.json")); err != nil {
				t.Fatal(err)
			}

			pickModel(t, m)
			assertChoice(t, path, name, "model-a")
			state, err := os.ReadFile(path)
			if err != nil || strings.Contains(string(state), typedKey) {
				t.Fatalf("state.json contient la clé ou manque : %s, %v", state, err)
			}
			submitModelTest(m, "/context")
			if strings.Contains(m.inspection, typedKey) {
				t.Fatal("clé présente dans /context")
			}
			key(m, tea.KeyEsc)

			before := len(h.contacts)
			m2 := newTUI(t.Context(), nil, SessionInfo{}, false)
			m2.actions = h.actions()
			m2.useChoiceFile()
			runSelection(t, m2, m2.Init())
			if m2.agent == nil || m2.selection != nil || m2.session.Provider != name || m2.session.Model != "model-a" {
				t.Fatalf("reprise avec clé enregistrée : %s", m2.View())
			}
			if len(h.contacts) != before+1 || h.contacts[len(h.contacts)-1] != (keyedContact{name, typedKey}) {
				t.Fatalf("contacts à la reprise : %v", h.contacts)
			}
		})
	}
}

func TestKeyErrorsPreserveChoiceOtherKeysAndSession(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := (modelChoice{Provider: "omlx", Model: "previous"}).save(path); err != nil {
		t.Fatal(err)
	}
	storeTestKey(t, "opencode", "old-valid-key")
	storeTestKey(t, "omlx", "other-provider-key")
	h := &keyedHarness{reject: map[string]int{"old-valid-key": 401, "new-key-403": 403}}
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	m.actions = h.actions()
	m.useChoiceFile()
	activeAgent, activeConversation, activeSession := m.agent, m.conversation, m.session

	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode")
	runSelection(t, m, key(m, tea.KeyEnter))
	if len(h.contacts) != 1 || h.contacts[0].key != "old-valid-key" || m.selection.step != enterKey ||
		!strings.Contains(m.selection.problem, "HTTP 401") {
		t.Fatalf("clé refusée non signalée : contacts %v, vue %s", h.contacts, m.View())
	}

	if cmd := key(m, tea.KeyEnter); cmd != nil || m.selection.step != enterKey || !strings.Contains(m.selection.problem, "empty") {
		t.Fatalf("saisie vide acceptée : %s", m.View())
	}
	key(m, tea.KeySpace)
	key(m, tea.KeySpace)
	if cmd := key(m, tea.KeyEnter); cmd != nil || !strings.Contains(m.selection.problem, "empty") {
		t.Fatalf("saisie espacée acceptée : %s", m.View())
	}
	key(m, tea.KeyCtrlU)
	typeKeys(m, "bad key")
	if cmd := key(m, tea.KeyEnter); cmd != nil || !strings.Contains(m.selection.problem, "invalid API key format") {
		t.Fatalf("format invalide accepté : %s", m.View())
	}
	if len(h.contacts) != 1 {
		t.Fatalf("contact avant validation locale : %v", h.contacts)
	}
	if got, _ := settings.ReadKey(settings.File(), "opencode"); got != "old-valid-key" {
		t.Fatalf("clé existante effacée : %q", got)
	}
	if got, _ := settings.ReadKey(settings.File(), "omlx"); got != "other-provider-key" {
		t.Fatalf("autre clé effacée : %q", got)
	}

	key(m, tea.KeyCtrlU)
	h.rawLeak = true
	typeKeys(m, "new-key-403")
	runSelection(t, m, key(m, tea.KeyEnter))
	if len(h.contacts) != 2 || h.contacts[1].key != "new-key-403" || m.selection.step != enterKey ||
		!strings.Contains(m.selection.problem, "HTTP 403") || strings.Contains(m.selection.problem, "new-key-403") ||
		!strings.Contains(m.selection.problem, "[redacted]") {
		t.Fatalf("clé 403 non refusée ou divulguée : contacts %v, problème %q", h.contacts, m.selection.problem)
	}
	if strings.Contains(m.View(), "new-key-403") {
		t.Fatal("clé brute affichée dans une erreur")
	}
	if got, _ := settings.ReadKey(settings.File(), "opencode"); got != "old-valid-key" {
		t.Fatalf("ancienne clé remplacée trop tôt : %q", got)
	}

	key(m, tea.KeyCtrlU)
	h.rawLeak = false
	typeKeys(m, "new-valid-key")
	runSelection(t, m, key(m, tea.KeyEnter))
	if m.selection == nil || m.selection.step != selectModel {
		t.Fatalf("nouvelle clé non validée : %s", m.View())
	}
	if got, _ := settings.ReadKey(settings.File(), "opencode"); got != "new-valid-key" {
		t.Fatalf("nouvelle clé non enregistrée : %q", got)
	}
	if got, _ := settings.ReadKey(settings.File(), "omlx"); got != "other-provider-key" {
		t.Fatalf("autre clé perdue : %q", got)
	}
	if m.agent != activeAgent || m.conversation != activeConversation || m.session != activeSession {
		t.Fatal("session active modifiée par le changement de clé")
	}
	assertChoice(t, path, "omlx", "previous")
}

func TestKeyCancelReturnsToProviderMenuWithoutWriting(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := (modelChoice{Provider: "omlx", Model: "previous"}).save(path); err != nil {
		t.Fatal(err)
	}
	h := &keyedHarness{}
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	m.actions = h.actions()
	m.useChoiceFile()
	activeAgent, activeConversation, activeSession := m.agent, m.conversation, m.session

	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode")
	if cmd := key(m, tea.KeyEnter); cmd != nil || m.selection.step != enterKey {
		t.Fatal("panneau de clé attendu")
	}
	typeKeys(m, "candidate-key")
	key(m, tea.KeyEsc)
	if m.selection == nil || m.selection.step != selectProvider || providerChoices[m.selection.cursor] != "opencode" ||
		m.selection.keyInput != "" || strings.Contains(m.View(), "candidate-key") || strings.Contains(m.View(), "API key ·") {
		t.Fatalf("Échap ne revient pas au menu : %s", m.View())
	}
	if _, err := os.Stat(settings.File()); !os.IsNotExist(err) {
		t.Fatalf("fichier créé par l’annulation : %v", err)
	}
	if len(h.contacts) != 0 || m.agent != activeAgent || m.conversation != activeConversation || m.session != activeSession {
		t.Fatal("annulation avec effet de bord")
	}
	assertChoice(t, path, "omlx", "previous")

	if cmd := key(m, tea.KeyEnter); cmd != nil || m.selection.step != enterKey {
		t.Fatal("nouveau panneau de clé attendu")
	}
	typeKeys(m, "candidate-key")
	cmd := key(m, tea.KeyEnter)
	if cmd == nil {
		t.Fatal("tâche de validation attendue")
	}
	late := cmd()
	key(m, tea.KeyEsc)
	m.Update(late)
	if m.selection.step != selectProvider || m.selection.keyInput != "" || len(h.contacts) != 1 {
		t.Fatalf("résultat tardif ou annulation incorrecte : contacts %v, vue %s", h.contacts, m.View())
	}
	if _, err := os.Stat(settings.File()); !os.IsNotExist(err) {
		t.Fatalf("résultat tardif enregistré : %v", err)
	}
	if m.agent != activeAgent || m.conversation != activeConversation || m.session != activeSession {
		t.Fatal("résultat tardif appliqué à la session")
	}
	assertChoice(t, path, "omlx", "previous")
}

func TestMalformedSettingsFileCitedAndOtherProvidersUsable(t *testing.T) {
	temporaryChoicePath(t)
	if err := os.MkdirAll(filepath.Dir(settings.File()), 0700); err != nil {
		t.Fatal(err)
	}
	const invalid = `{"opencode":"secret-invalid"`
	if err := os.WriteFile(settings.File(), []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	h := &keyedHarness{}
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	m.actions = h.actions()
	m.useChoiceFile()
	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode")
	if cmd := key(m, tea.KeyEnter); cmd != nil || m.selection.step == enterKey {
		t.Fatalf("panneau ou requête malgré un fichier invalide : %s", m.View())
	}
	view := m.View()
	// Le chemin peut être coupé par le retour à la ligne du panneau.
	visible := strings.Join(strings.Fields(view), "")
	if !strings.Contains(m.selection.problem, settings.File()) || !strings.Contains(visible, "settings.json") ||
		strings.Contains(visible, "secret-invalid") || strings.Contains(visible, "OPENCODE_API_KEY") || len(h.contacts) != 0 {
		t.Fatalf("erreur de fichier incorrecte : %q / %s", m.selection.problem, view)
	}
	if data, err := os.ReadFile(settings.File()); err != nil || string(data) != invalid {
		t.Fatalf("fichier invalide modifié : %q, %v", data, err)
	}
	key(m, tea.KeyEsc)
	submitModelTest(m, "/provider")
	focusProvider(t, m, "ollama")
	runSelection(t, m, key(m, tea.KeyEnter))
	if m.selection == nil || m.selection.step != selectModel || len(m.selection.matches) != 2 || len(h.contacts) != 1 {
		t.Fatalf("autre fournisseur inutilisable : %s", m.View())
	}
}

func TestOpenCodeOffersDoNotShareStoredKey(t *testing.T) {
	temporaryChoicePath(t)
	storeTestKey(t, "opencode", "usage-only-key")
	h := &keyedHarness{}
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	m.actions = h.actions()
	m.useChoiceFile()
	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode-go")
	if cmd := key(m, tea.KeyEnter); cmd != nil || m.selection.step != enterKey || len(h.contacts) != 0 {
		t.Fatalf("la clé opencode ne doit pas configurer opencode-go : %s", m.View())
	}
	key(m, tea.KeyEsc)
	focusProvider(t, m, "opencode")
	runSelection(t, m, key(m, tea.KeyEnter))
	if m.selection.step != selectModel || len(h.contacts) != 1 || h.contacts[0] != (keyedContact{"opencode", "usage-only-key"}) {
		t.Fatalf("contact opencode inattendu : %v", h.contacts)
	}
}

func TestKeyEntryWithProviderTraceAndRawErrorStaysHidden(t *testing.T) {
	path := temporaryChoicePath(t)
	const rejected, accepted = "oc_sk_rejected-raw", "oc_sk_accepted-trace"
	var trace strings.Builder
	contacts := 0
	client := &http.Client{Transport: openCodeSelectionTransport(func(req *http.Request) (*http.Response, error) {
		contacts++
		if req.Method != http.MethodGet || req.URL.String() != "https://opencode.ai/inference/v1/models" ||
			strings.Contains(req.URL.String(), rejected) || strings.Contains(req.URL.String(), accepted) {
			t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
		}
		switch req.Header.Get("Authorization") {
		case "Bearer " + rejected:
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader("brut " + rejected))}, nil
		case "Bearer " + accepted:
			body := `{"data":[{"id":"exact","type":"chat","modalities":{"input":["text"],"output":["text"]},"cost":{"text":{"input":{"price":1},"output":{"price":2}}}}]}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		default:
			t.Fatalf("autorisation inattendue : %q", req.Header.Get("Authorization"))
			return nil, nil
		}
	})}
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	load := func(_ context.Context, name, key string) (Catalog, error) {
		p, err := provider.New(name, "", key, client, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
		if err != nil {
			return Catalog{}, err
		}
		return Catalog{
			List: p.ListModels,
			Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(p, model) },
		}, nil
	}
	m.actions = ProviderActions{Connect: load, WithoutLogin: load, KeyPolicy: provider.KeyPolicyFor}
	m.useChoiceFile()
	runSelection(t, m, m.Init())
	focusProvider(t, m, "opencode")
	runSelection(t, m, key(m, tea.KeyEnter))
	typeKeys(m, rejected)
	runSelection(t, m, key(m, tea.KeyEnter))
	if m.selection.step != enterKey || contacts != 1 || !strings.Contains(m.selection.problem, "HTTP 401") ||
		strings.Contains(m.View(), rejected) || strings.Contains(trace.String(), rejected) {
		t.Fatalf("erreur brute exposée : %q / %s / %s", m.selection.problem, trace.String(), m.View())
	}
	key(m, tea.KeyCtrlU)
	typeKeys(m, accepted)
	runSelection(t, m, key(m, tea.KeyEnter))
	if m.selection.step != selectModel || contacts != 2 || strings.Contains(trace.String(), accepted) ||
		strings.Contains(m.View(), accepted) {
		t.Fatalf("clé acceptée exposée : %s / %s", trace.String(), m.View())
	}
	pickModel(t, m)
	if got, err := settings.ReadKey(settings.File(), "opencode"); err != nil || got != accepted {
		t.Fatalf("clé acceptée non enregistrée : %q, %v", got, err)
	}
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), accepted) {
		t.Fatalf("state.json contient la clé : %s, %v", data, err)
	}
	if !strings.Contains(trace.String(), ">>> GET https://opencode.ai/inference/v1/models") {
		t.Fatalf("trace du catalogue absente : %s", trace.String())
	}
}

func TestRestoreOptionalKeyWithoutKeyReturnsToProviders(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := (modelChoice{Provider: "omlx", Model: "model-a"}).save(path); err != nil {
		t.Fatal(err)
	}
	h := &keyedHarness{require: map[string]bool{"omlx": true}}
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.actions = h.actions()
	m.useChoiceFile()
	runSelection(t, m, m.Init())
	if m.selection == nil || m.selection.step != selectProvider || !strings.Contains(m.selection.problem, "HTTP 401") {
		t.Fatalf("reprise oMLX sans clé : %s", m.View())
	}
	if len(h.contacts) != 1 || h.contacts[0].key != "" || strings.Contains(m.View(), "API key ·") {
		t.Fatalf("panneau ou contacts inattendus : %v / %s", h.contacts, m.View())
	}
	if _, err := os.Stat(settings.File()); !os.IsNotExist(err) {
		t.Fatalf("fichier créé à la reprise : %v", err)
	}
}
