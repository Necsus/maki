package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCopilotLogoutIsLocalAndTransactional(t *testing.T) {
	for _, name := range []string{"copilot", "openai"} {
		t.Run(name, func(t *testing.T) {
			path := temporaryChoicePath(t)
			if err := (modelChoice{Provider: "copilot", Model: "first"}).save(path); err != nil {
				t.Fatal(err)
			}
			storeTestKey(t, "copilot-client-id", "maki-test")
			active := &modelBackend{models: []string{"first"}}
			m := selectionTestTUI(t, name, active)
			m.useChoiceFile()
			catalog := &modelCatalog{Catalog: active.catalog(), models: active.models}
			m.catalog, m.openAI = catalog, openAIVerified
			finishModelTurn(t, m, "Q1")
			enableAutoCompact(t, m)
			before, agreement := m.conversation, m.autoCompact
			calls := 0
			m.actions.LogoutCopilot = func(context.Context) error {
				calls++
				if calls == 1 {
					return errors.New("trousseau indisponible")
				}
				return nil
			}
			m.actions.LogoutOpenAI = func(context.Context) error {
				t.Fatal("le profil ChatGPT ne doit pas être déconnecté")
				return nil
			}
			submitModelTest(m, "/provider")
			selectCopilot(t, m)
			key(m, tea.KeyCtrlD)
			if view := m.View(); !strings.Contains(view, "GitHub Copilot?") || !strings.Contains(view, "❯ Cancel") || strings.Contains(view, "Profile") {
				t.Fatal(view)
			}
			key(m, tea.KeyEsc)
			if calls != 0 || !strings.Contains(m.View(), "GitHub Copilot ✓") {
				t.Fatal("effet d’une déconnexion annulée")
			}
			for range 2 {
				key(m, tea.KeyCtrlD)
				key(m, tea.KeyDown)
				finishSelection(t, m, key(m, tea.KeyEnter))
				if calls == 1 {
					if !strings.Contains(m.View(), "trousseau indisponible") || m.requiresLogin() || m.catalog != catalog {
						t.Fatal(m.View())
					}
					key(m, tea.KeyEnter)
					if !strings.Contains(m.View(), "GitHub Copilot ✓") {
						t.Fatal(m.View())
					}
				}
			}
			assertChoice(t, path, "copilot", "first")
			if calls != 2 || !strings.Contains(m.View(), "GitHub Copilot ✓") || strings.Contains(m.View(), "OpenAI ✓") ||
				m.conversation != before || m.autoCompact != agreement || len(active.requests) != 1 {
				t.Fatal("la déconnexion a touché OpenAI, le contexte ou le choix mémorisé")
			}
			key(m, tea.KeyEsc)
			if name != "copilot" {
				if m.catalog != catalog || m.requiresLogin() {
					t.Fatal("catalogue ou accès du destinataire actif perdu")
				}
				finishModelTurn(t, m, "Q2")
				assertModelRequest(t, active.requests[1], "first", letters("Q1", "R1", "Q2"))
				return
			}
			assertCopilotReconnect(t, m, active)
		})
	}
}

func assertCopilotReconnect(t *testing.T, m *tui, old *modelBackend) {
	t.Helper()
	for _, text := range []string{"/model", "/compact", "Q2"} {
		if submitModelTest(m, text) != nil || m.turn != nil || m.selection != nil || m.compactConsent != noCompactConsent {
			t.Fatalf("accès encore actif après déconnexion : %s", text)
		}
	}
	if m.editor.Value() != "Q2" || m.catalog != nil || !m.requiresLogin() || !strings.Contains(m.View(), "GitHub Copilot is signed out") {
		t.Fatal(m.View())
	}
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "user:\nQ1") {
		t.Fatal("contexte inaccessible après déconnexion")
	}
	remote := &modelBackend{models: []string{"first"}}
	m.actions.ConnectCopilot = func(context.Context, io.Writer) (Catalog, error) { return remote.catalog(), nil }
	submitModelTest(m, "/provider")
	batch := key(m, tea.KeyEnter)().(tea.BatchMsg)
	finishSelection(t, m, batch[0])
	if batch[1]() != nil || !m.requiresLogin() || len(remote.requests) != 0 {
		t.Fatal("envoi réactivé avant validation")
	}
	pickModel(t, m)
	if m.requiresLogin() || m.autoCompact != nil || !strings.Contains(m.history, autoCompactDeactivated) || len(old.requests) != 1 {
		t.Fatal("la reconnexion n’a pas remplacé l’ancien accès ou a reconduit l’accord")
	}
	finishModelTurn(t, m, "Q2")
	assertModelRequest(t, remote.requests[0], "first", letters("Q1", "R1", "Q2"))
}
