package ui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

func temporaryChoicePath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	if makiDir() != filepath.Join(dir, ".maki") {
		t.Fatal("le répertoire de configuration doit être isolé dans le dossier temporaire")
	}
	return filepath.Join(dir, ".maki", "state.json")
}

func assertChoice(t *testing.T, path, provider, model string) {
	t.Helper()
	assertChoiceReasoning(t, path, provider, model, "")
}

func assertChoiceReasoning(t *testing.T, path, provider, model, reasoning string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]string
	if json.Unmarshal(data, &fields) != nil || fields["provider"] != provider || fields["model"] != model {
		t.Fatalf("choix enregistré : %s, attendu : %s / %s", data, provider, model)
	}
	for key := range fields {
		if key != "provider" && key != "model" && key != "reasoning" {
			t.Fatalf("champ inattendu dans state.json : %s", data)
		}
	}
	if reasoning == "" && len(fields) != 2 {
		t.Fatalf("champ reasoning présent alors qu’il doit être absent : %s", data)
	}
	if fields["reasoning"] != reasoning {
		t.Fatalf("reasoning enregistré : %q, attendu : %q (%s)", fields["reasoning"], reasoning, data)
	}
}

func TestRememberInteractiveChoices(t *testing.T) {
	path := temporaryChoicePath(t)
	b := &modelBackend{models: []string{"first", "second", "third"}}
	start := func() *tui {
		m := newTUI(t.Context(), nil, SessionInfo{Profile: "default"}, false)
		m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
		m.actions.WithoutLogin = m.actions.Connect
		m.useChoiceFile()
		return m
	}
	restart := func(provider, model string) *tui {
		t.Helper()
		assertChoice(t, path, provider, model)
		checks, requests := len(b.checked), len(b.requests)
		m := start()
		save := m.saveChoice
		m.saveChoice = func(modelChoice) error {
			t.Fatal("réécriture lors de la reprise")
			return nil
		}
		verify := finishSelection(t, m, m.Init())
		if m.agent != nil || len(b.checked) != checks {
			t.Fatal("activation avant vérification")
		}
		finishSelection(t, m, verify)
		m.saveChoice = save
		if m.selection != nil || m.agent == nil || !m.editor.Focused() || m.session.Provider != provider ||
			m.session.Model != model || len(b.requests) != requests || len(b.checked) != checks+1 || b.checked[checks] != model {
			t.Fatalf("reprise de %s / %s : %s", provider, model, m.View())
		}
		submitModelTest(m, "/context")
		if !strings.Contains(m.View(), "No messages in memory.") || m.conversation.Usage.Input != nil {
			t.Fatal(m.View())
		}
		key(m, tea.KeyEsc)
		return m
	}

	m := start()
	if m.Init() != nil || m.agent != nil || m.selection.step != selectProvider {
		t.Fatal("le premier lancement doit attendre le choix du fournisseur")
	}
	key(m, tea.KeyDown)
	finishSelection(t, m, key(m, tea.KeyEnter))
	key(m, tea.KeyDown)
	pickModel(t, m)
	if len(b.requests) != 0 || len(b.checked) != 0 {
		t.Fatal("génération avant la première question")
	}
	t.Chdir(t.TempDir())
	m = restart("ollama", "second")
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/model")
	key(m, tea.KeyDown)
	pickModel(t, m)
	m = restart("ollama", "third")
	submitModelTest(m, "/provider")
	focusProvider(t, m, "omlx")
	finishSelection(t, m, key(m, tea.KeyEnter))
	key(m, tea.KeyDown)
	pickModel(t, m)
	restart("omlx", "second")
}

func TestRestoreWithoutLogin(t *testing.T) {
	for _, tc := range []struct {
		name    string
		backend modelBackend
		want    selectionStep
	}{
		{"reconnexion requise", modelBackend{listErr: errors.New("session expirée")}, selectProvider},
		{"délai dépassé", modelBackend{listErr: context.DeadlineExceeded}, selectProvider},
		{"catalogue vide", modelBackend{}, selectModel},
		{"modèle absent", modelBackend{models: []string{"first", "SECOND"}}, selectModel},
		{"vérification refusée", modelBackend{models: []string{"second"}, checkErr: errors.New("indisponible")}, selectModel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTUI(t.Context(), nil, SessionInfo{Profile: "default"}, false)
			m.lastChoice = modelChoice{Provider: "openai", Model: "second"}
			m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
				t.Fatal("connexion interactive sans choix explicite")
				return Catalog{}, nil
			}
			m.actions.WithoutLogin = func(_ context.Context, name, _ string) (Catalog, error) {
				if name != "openai" {
					t.Fatalf("fournisseur inattendu : %s", name)
				}
				return tc.backend.catalog(), nil
			}
			m.saveChoice = func(modelChoice) error {
				t.Fatal("réécriture après échec")
				return nil
			}
			verify := finishSelection(t, m, m.Init())
			if tc.backend.checkErr != nil {
				finishSelection(t, m, verify)
			} else if verify != nil || len(tc.backend.checked) != 0 {
				t.Fatal("pas de vérification sans identifiant exact")
			}
			if m.agent != nil || m.selection.step != tc.want || m.selection.problem == "" || len(tc.backend.requests) != 0 {
				t.Fatal(m.View())
			}
		})
	}
}

func TestCancelRestoreIgnoresLateVerification(t *testing.T) {
	b := &modelBackend{models: []string{"first", "second"}}
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.lastChoice = modelChoice{Provider: "omlx", Model: "second"}
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
	m.actions.WithoutLogin = m.actions.Connect
	verify := finishSelection(t, m, m.Init())
	late := verify()
	key(m, tea.KeyEsc)
	m.Update(late)
	if m.agent != nil || m.selection.step != selectProvider || providerChoices[m.selection.cursor] != "omlx" {
		t.Fatal(m.View())
	}
	if cmd := finishSelection(t, m, key(m, tea.KeyEnter)); cmd != nil || m.selection.cursor != 1 {
		t.Fatal("le choix manuel doit attendre Entrée après annulation")
	}
}

func TestChoiceWithArguments(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := (modelChoice{Provider: "omlx", Model: "second"}).save(path); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		provider, model string
		cursor          int
	}{
		{"omlx", "second", 1},
		{"omlx", "SECOND", 0},
		{"ollama", "second", 0},
	} {
		b := &modelBackend{models: []string{"first", tc.model}}
		m := newTUI(t.Context(), nil, SessionInfo{Provider: tc.provider}, false)
		m.actions.Connect = func(_ context.Context, name, _ string) (Catalog, error) {
			if name != tc.provider {
				t.Fatalf("-provider ignoré : %s", name)
			}
			return b.catalog(), nil
		}
		m.actions.WithoutLogin = m.actions.Connect
		m.useChoiceFile()
		if cmd := finishSelection(t, m, m.Init()); cmd != nil || m.agent != nil || m.selection.step != selectModel || m.selection.cursor != tc.cursor {
			t.Fatal(m.View())
		}
		key(m, tea.KeyEsc)
	}

	b := &modelBackend{models: []string{"second", "first"}}
	m := selectionTestTUI(t, "ollama", b)
	m.useChoiceFile()
	m.Init()
	submitModelTest(m, "/clear")
	finishSelection(t, m, submitModelTest(m, "/model"))
	if m.selection.cursor != 1 {
		t.Fatal("le modèle actif doit rester prioritaire")
	}
	assertChoice(t, path, "omlx", "second")
	key(m, tea.KeyEnter)
	assertChoice(t, path, "ollama", "first")
}

func TestInvalidChoiceIgnoredUntilSelection(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		`{`, `{"provider":"omlx"}`, `{"model":"second"}`, `{"provider":"omlx","model":" "}`,
		`{"provider":"unknown","model":"second"}`, `{"provider":"omlx","model":"second"} {}`,
	} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		m := newTUI(t.Context(), nil, SessionInfo{}, false)
		m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
			t.Fatal("connexion à partir d’un fichier invalide")
			return Catalog{}, nil
		}
		m.actions.WithoutLogin = m.actions.Connect
		m.useChoiceFile()
		if m.Init() != nil || m.selection.step != selectProvider || m.selection.cursor != 0 || m.lastChoice != (modelChoice{}) {
			t.Fatalf("choix invalide retenu : %s", invalid)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != invalid {
			t.Fatalf("lecture destructive : %s, %v", data, err)
		}
	}
}

func TestChoiceReasoningRoundTripAndInvalidIgnored(t *testing.T) {
	path := temporaryChoicePath(t)
	choice := modelChoice{Provider: "ollama", Model: "second", Reasoning: agent.ReasoningHigh}
	if err := choice.save(path); err != nil {
		t.Fatal(err)
	}
	assertChoiceReasoning(t, path, "ollama", "second", "high")
	if got := readChoice(path); got != choice {
		t.Fatalf("relecture : %+v, attendu %+v", got, choice)
	}

	// Un niveau inconnu est ignoré sans faire perdre le modèle mémorisé.
	if err := os.WriteFile(path, []byte(`{"provider":"omlx","model":"second","reasoning":"bogus"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readChoice(path); got.Provider != "omlx" || got.Model != "second" || got.Reasoning != agent.ReasoningDefault {
		t.Fatalf("niveau inconnu non ignoré : %+v", got)
	}
}

func TestOversizedChoiceKeepsPreviousFile(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := (modelChoice{Provider: "omlx", Model: "second"}).save(path); err != nil {
		t.Fatal(err)
	}
	large := modelChoice{Provider: "ollama", Model: strings.Repeat("x", maxChoiceBytes)}
	if err := large.save(path); err == nil {
		t.Fatal("un choix illisible au prochain lancement ne doit pas remplacer le précédent")
	}
	assertChoice(t, path, "omlx", "second")
}

func TestChoiceFileUnavailable(t *testing.T) {
	path := temporaryChoicePath(t)
	// Un dossier à la place du fichier force l’échec du renommage, même en administrateur.
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	b := &modelBackend{models: []string{"first"}}
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "omlx"}, false)
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
	m.useChoiceFile()
	finishSelection(t, m, m.Init())
	pickModel(t, m)
	if !strings.Contains(m.View(), "Could not save") {
		t.Fatal(m.View())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || !entries[0].IsDir() || entries[0].Name() != "state.json" {
		t.Fatalf("contenu après échec : %v, %v", entries, err)
	}
	finishModelTurn(t, m, "Q1")
}

func TestRedirectedInputIgnoresChoice(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := (modelChoice{Provider: "omlx", Model: "second"}).save(path); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for _, name := range []string{filepath.Join(filepath.Dir(path), "AGENTS.md"), "AGENTS.md"} {
		if err := os.WriteFile(name, []byte("not for scripts"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	script := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(script, []byte("Q1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(script)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	previous := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = previous }()
	b := &modelBackend{}
	actions := ProviderActions{Connect: func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }}
	if err := Run(t.Context(), SessionInfo{}, false, actions); !errors.Is(err, ErrModelRequired) {
		t.Fatalf("-model doit rester obligatoire : %v", err)
	}
	if err := Run(t.Context(), SessionInfo{Provider: "ollama", Model: "first"}, false, actions); err != nil {
		t.Fatal(err)
	}
	if len(b.requests) != 1 || b.requests[0].model != "first" || b.requests[0].instructions != "" {
		t.Fatalf("le script doit utiliser le modèle explicite : %+v", b.requests)
	}
	assertChoice(t, path, "omlx", "second")
}
