package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

func selectCopilot(t *testing.T, m *tui) {
	t.Helper()
	for range providerChoices {
		key(m, tea.KeyDown)
	}
	if m.selection == nil || providerChoices[m.selection.cursor] != "copilot" {
		t.Fatal("ligne Copilot inaccessible")
	}
}

func TestCopilotDeviceNoticeAndCancellation(t *testing.T) {
	for _, outcome := range []string{"annulation", "expiration", "succès"} {
		t.Run(outcome, func(t *testing.T) {
			path := temporaryChoicePath(t)
			if err := (modelChoice{"ollama", "first"}).save(path); err != nil {
				t.Fatal(err)
			}
			local := &modelBackend{}
			remote := &modelBackend{models: []string{"EXACT", "other", "exact"}}
			m := selectionTestTUI(t, "ollama", local)
			m.useChoiceFile()
			finishModelTurn(t, m, "Q1")
			before := m.conversation
			calls := 0
			var loginCtx context.Context
			m.actions.ConnectCopilot = func(ctx context.Context, display io.Writer) (Catalog, error) {
				calls++
				loginCtx = ctx
				if _, err := fmt.Fprintln(display, "Autorise Maki sur https://github.com/login/device avec le code ABCD-EFGH."); err != nil {
					return Catalog{}, err
				}
				if outcome == "expiration" {
					return Catalog{}, errors.New("autorisation expirée")
				}
				return remote.catalog(), nil
			}
			submitModelTest(m, "/provider")
			selectCopilot(t, m)
			if view := m.View(); calls != 0 || !strings.Contains(view, "GitHub Copilot") || strings.Contains(view, "GitHub Copilot ✓") || !strings.Contains(view, "Enter Check access") {
				t.Fatal(view)
			}
			batch := key(m, tea.KeyEnter)().(tea.BatchMsg)
			result, msg := batch[0](), batch[1]()
			m.Update(msg)
			if view := m.View(); !strings.Contains(view, "https://github.com/login/device") || !strings.Contains(view, "ABCD-EFGH") || !strings.Contains(view, "Esc Cancel") {
				t.Fatal(view)
			}
			if outcome == "annulation" {
				key(m, tea.KeyEsc)
				if loginCtx.Err() == nil {
					t.Fatal("le travail de connexion continue après Échap")
				}
				// Rouvrir le menu avant que les événements en retard reviennent.
				submitModelTest(m, "/provider")
				m.Update(msg)
			}
			m.Update(result)
			assertChoice(t, path, "ollama", "first")
			if calls != 1 || m.session.Provider != "ollama" || m.conversation != before || len(remote.checked)+len(remote.requests) != 0 || strings.Contains(m.View(), "ABCD-EFGH") {
				t.Fatal("la connexion seule ne doit ni activer un modèle, ni conserver le code")
			}
			switch outcome {
			case "annulation":
				if strings.Contains(m.View(), "GitHub Copilot ✓") {
					t.Fatal(m.View())
				}
			case "expiration":
				if remote.lists != 0 || !strings.Contains(m.View(), "autorisation expirée") {
					t.Fatal(m.View())
				}
			case "succès":
				if remote.lists != 1 || !m.copilotVerified {
					t.Fatal(m.View())
				}
				typeKeys(m, "oth")
				if !slices.Equal(m.selection.matches, []string{"other"}) {
					t.Fatal(m.View())
				}
				pickModel(t, m)
				assertChoice(t, path, "copilot", "other")
				if !strings.Contains(m.header(), "GitHub Copilot · other") || strings.Contains(m.welcome(), "Profile") || len(remote.checked)+len(remote.requests) != 0 {
					t.Fatal(m.View())
				}
				assertHistoricalUsage(t, m)
				finishModelTurn(t, m, "Q2")
				assertModelRequest(t, remote.requests[0], "other", letters("Q1", "R1", "Q2"))
			}
		})
	}
}

func TestCopilotRestoreUsesExistingAccess(t *testing.T) {
	for _, tc := range []struct {
		name              string
		models            []string
		listErr, checkErr error
		stayOpen          bool
		step              selectionStep
	}{
		{"identifiant exact", []string{"EXACT", "exact"}, nil, nil, false, 0},
		{"modèle absent", []string{"EXACT"}, nil, nil, true, selectModel},
		{"catalogue vide", nil, nil, nil, true, selectModel},
		{"modèle retiré après la liste", []string{"exact", "other"}, nil, agent.ErrModelUnavailable, true, selectModel},
		{"accès expiré", nil, errors.New("accès expiré"), nil, true, selectProvider},
		{"délai catalogue", nil, context.DeadlineExceeded, nil, true, selectProvider},
		{"délai vérification", []string{"exact"}, nil, context.DeadlineExceeded, true, selectProvider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := temporaryChoicePath(t)
			if err := (modelChoice{"copilot", "exact"}).save(path); err != nil {
				t.Fatal(err)
			}
			m := newTUI(t.Context(), nil, SessionInfo{Profile: "default"}, false)
			m.useChoiceFile()
			m.saveChoice = func(modelChoice) error { t.Fatal("réécriture sans validation"); return nil }
			b := &modelBackend{models: tc.models, listErr: tc.listErr, checkErr: tc.checkErr}
			withoutLogin := 0
			m.actions.Connect = func(context.Context, string) (Catalog, error) {
				t.Fatal("connexion interactive implicite")
				return Catalog{}, nil
			}
			m.actions.ConnectCopilot = func(context.Context, io.Writer) (Catalog, error) {
				t.Fatal("code implicite")
				return Catalog{}, nil
			}
			m.actions.WithoutLogin = func(_ context.Context, name string) (Catalog, error) {
				withoutLogin++
				if name != "copilot" {
					t.Fatal(name)
				}
				return b.catalog(), nil
			}
			verify := finishSelection(t, m, m.initSelection())
			if b.lists != 1 || (verify != nil) != slices.Contains(tc.models, "exact") {
				t.Fatal("vérification sans identifiant exact")
			}
			if verify != nil {
				finishSelection(t, m, verify)
			}
			if tc.stayOpen {
				if m.agent != nil || m.selection == nil || m.selection.step != tc.step || m.selection.problem == "" {
					t.Fatal(m.View())
				}
				if tc.step == selectModel && slices.Contains(m.selection.matches, "exact") {
					t.Fatal("modèle disparu toujours proposé")
				}
			} else {
				if m.agent == nil || m.session.Model != "exact" || !slices.Equal(b.checked, []string{"exact"}) {
					t.Fatal(m.View())
				}
				if submitModelTest(m, "/model") != nil || !strings.Contains(m.View(), "❯ exact  ✓ Current") {
					t.Fatal(m.View())
				}
			}
			assertChoice(t, path, "copilot", "exact")
			if withoutLogin != 1 || b.lists != 1 || len(b.requests) != 0 {
				t.Fatalf("accès sans connexion : %d, listes : %d, générations : %d", withoutLogin, b.lists, len(b.requests))
			}
		})
	}
}

func TestCopilotDiscardsLateCatalog(t *testing.T) {
	path := temporaryChoicePath(t)
	if err := (modelChoice{"ollama", "first"}).save(path); err != nil {
		t.Fatal(err)
	}
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	m.useChoiceFile()
	active, before := m.agent, m.conversation
	remote := &modelBackend{models: []string{"other"}}
	m.actions.WithoutLogin = func(context.Context, string) (Catalog, error) { return remote.catalog(), nil }
	submitModelTest(m, "/provider")
	selectCopilot(t, m)
	late := key(m, tea.KeyEnter)()
	key(m, tea.KeyEsc)
	m.Update(late)
	if m.agent != active || m.conversation != before || m.selection != nil || len(remote.checked)+len(remote.requests) != 0 {
		t.Fatal("le catalogue reçu après annulation a modifié la session active")
	}
	assertChoice(t, path, "ollama", "first")
}

func TestExplicitCopilotStartup(t *testing.T) {
	for _, model := range []string{"", "exact", "unavailable"} {
		t.Run(model, func(t *testing.T) {
			path := temporaryChoicePath(t)
			if err := (modelChoice{"copilot", "exact"}).save(path); err != nil {
				t.Fatal(err)
			}
			m := newTUI(t.Context(), nil, SessionInfo{Provider: "copilot", Model: model}, false)
			m.useChoiceFile()
			b := &modelBackend{models: []string{"EXACT", "exact"}}
			if model == "unavailable" {
				b.checkErr = agent.ErrModelUnavailable
			}
			m.actions.Connect = func(context.Context, string) (Catalog, error) {
				t.Fatal("Copilot a son action de connexion dédiée")
				return Catalog{}, nil
			}
			connections := 0
			m.actions.ConnectCopilot = func(context.Context, io.Writer) (Catalog, error) {
				connections++
				return b.catalog(), nil
			}
			m.actions.WithoutLogin = func(context.Context, string) (Catalog, error) {
				t.Fatal("/model doit réutiliser le catalogue du destinataire actif")
				return Catalog{}, nil
			}
			batch := m.initSelection()().(tea.BatchMsg)
			cmd := finishSelection(t, m, batch[0])
			if batch[1]() != nil || connections != 1 || len(b.requests) != 0 {
				t.Fatal("nouvelle demande de code ou génération avec accès valide")
			}
			switch model {
			case "":
				if cmd != nil || b.lists != 1 || m.selection.cursor != 1 || m.agent != nil {
					t.Fatal(m.View())
				}
				key(m, tea.KeyUp)
				pickModel(t, m)
				assertChoice(t, path, "copilot", "EXACT")
			case "exact":
				if cmd != nil || b.lists != 0 || m.agent == nil || m.session.Model != model {
					t.Fatal(m.View())
				}
				finishSelection(t, m, submitModelTest(m, "/model"))
				if b.lists != 1 || !strings.Contains(m.View(), "❯ exact  ✓ Current") {
					t.Fatal(m.View())
				}
			case "unavailable":
				if cmd == nil || !m.quitting || !errors.Is(m.startupErr, agent.ErrModelUnavailable) || m.agent != nil {
					t.Fatal("le lancement direct n’a pas échoué")
				}
			}
			if model != "" {
				assertChoice(t, path, "copilot", "exact")
			}
		})
	}
}
