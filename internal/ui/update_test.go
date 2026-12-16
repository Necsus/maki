package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/update"
)

func TestBackgroundUpdateDoesNotBlockOrInterrupt(t *testing.T) {
	t.Setenv("MAKI_NO_UPDATE_CHECK", "")
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama"}, false)
	m.updates.client.Current = "v0.9.0"
	if m.Init() == nil || m.updates.open {
		t.Fatal("expected a background task without a modal")
	}
	typeKeys(m, "draft")
	if _, cmd := m.Update(updateResult{sequence: m.updates.sequence, automatic: true, err: context.DeadlineExceeded}); cmd != nil {
		t.Fatal("unexpected retry")
	}
	if m.editor.Value() != "draft" || strings.Contains(m.View(), "deadline") || m.updates.open {
		t.Fatal(m.View())
	}
	t.Setenv("MAKI_NO_UPDATE_CHECK", "1")
	if m.Init() != nil || submitModelTest(m, "/update") == nil {
		t.Fatal("manual checks must survive opt-out")
	}
	seq := m.updates.sequence
	key(m, tea.KeyEsc)
	m.Update(updateResult{sequence: seq, release: update.Release{Tag: "v1.0.0"}})
	if m.updates.open || strings.Contains(m.footer(), "*") {
		t.Fatal("cancelled check applied")
	}
}

func TestUpdateOfferAndRestart(t *testing.T) {
	t.Setenv("MAKI_NO_UPDATE_CHECK", "")
	backend := &modelBackend{}
	m := selectionTestTUI(t, "ollama", backend)
	m.updates.client.Current = "v0.9.0"
	_ = m.checkUpdate(true)
	r := update.Release{Tag: "v0.10.0", Notes: "Fixed\x1b[2J\n" + strings.Repeat("details ", 120)}
	m.Update(updateResult{sequence: m.updates.sequence, automatic: true, release: r})
	if !strings.Contains(m.footer(), "v0.9.0*") || !strings.Contains(m.welcome(), "Update Maki to v0.10.0") {
		t.Fatal(m.View())
	}
	finishModelTurn(t, m, "Q1")
	before := m.conversation
	typeKeys(m, "/u")
	if !strings.Contains(m.commandMenuView(), "v0.10.0") {
		t.Fatal(m.commandMenuView())
	}
	key(m, tea.KeyEnter)
	m.Update(updateResult{sequence: m.updates.sequence, release: r})
	for _, size := range [][2]int{{12, 4}, {24, 6}, {80, 20}} {
		m.resize(size[0], size[1])
		view := m.View()
		if lipgloss.Width(view) > m.width || lipgloss.Height(view) > m.height || strings.ContainsRune(view, '\x1b') {
			t.Fatalf("%dx%d: %q", m.width, m.height, view)
		}
		if m.width >= 24 && (!strings.Contains(view, "Install update") || !strings.Contains(view, "Later")) {
			t.Fatal("offer not visible", view)
		}
	}
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	if m.updates.open || m.conversation != before || len(backend.requests) != 1 {
		t.Fatal("Later lost context or sent a model request")
	}
	submitModelTest(m, "/update")
	m.Update(updateResult{sequence: m.updates.sequence, release: r})
	// Simulate completed installation without touching the running test executable.
	m.updates.steps = make(chan updateResult)
	close(m.updates.steps)
	m.Update(updateResult{sequence: m.updates.sequence})
	if !strings.Contains(m.View(), "Restart loses context") || strings.Contains(m.footer(), "*") || !strings.Contains(m.footer(), "restart") {
		t.Fatal(m.View(), m.footer())
	}
	key(m, tea.KeyEnter)
	if m.quitting || m.updates.open || m.conversation != before || len(m.conversation.Messages) == 0 {
		t.Fatal("continuing should preserve context")
	}
	submitModelTest(m, "/update")
	key(m, tea.KeyDown)
	if key(m, tea.KeyEnter) == nil || !m.updates.restart || !m.quitting {
		t.Fatal("restart not requested")
	}
}
