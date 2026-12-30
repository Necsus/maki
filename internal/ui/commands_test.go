package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestCommandMenuCompletesWithoutExecuting(t *testing.T) {
	backend := &modelBackend{models: []string{"first"}}
	m := selectionTestTUI(t, "ollama", backend)
	m.resize(80, 25)
	finishModelTurn(t, m, "Q1")
	typeKeys(m, "/")
	view := m.View()
	if !strings.Contains(view, "Q1") || !strings.Contains(view, "Tab Complete") || lipgloss.Height(view) != m.height {
		t.Fatalf("menu should fit below the question: %q", view)
	}
	separator := strings.Repeat("━", m.width)
	if !strings.HasSuffix(view, separator+"\n"+m.commandMenuView()+"\n"+m.footer()) {
		t.Fatalf("menu should be between the lower divider and the footer: %q", view)
	}
	if len(m.commands.matches) != len(localCommands) {
		t.Fatal(m.commandMenuView())
	}
	key(m, tea.KeyDown)
	if !strings.Contains(m.commandMenuView(), "❯ /model") {
		t.Fatal(m.commandMenuView())
	}
	key(m, tea.KeyUp)
	if !strings.Contains(m.commandMenuView(), "❯ /provider") {
		t.Fatal(m.commandMenuView())
	}
	typeKeys(m, "p")
	if menu := m.commandMenuView(); !strings.Contains(menu, "/provider") || strings.Contains(menu, "/model") {
		t.Fatal(menu)
	}
	key(m, tea.KeyTab)
	if m.editor.Value() != "/provider" || m.selection != nil || m.turn != nil || m.commandMenuView() != "" {
		t.Fatal("Tab should complete without executing")
	}
	key(m, tea.KeyEnter)
	if m.selection == nil || m.selection.step != selectProvider || backend.lists != 0 || len(backend.requests) != 1 {
		t.Fatal("Enter should open the provider selector without contacting it")
	}
}

func TestCommandMenuEscapeKeepsDraftAndEnterRunsSelection(t *testing.T) {
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	finishModelTurn(t, m, "Q1")
	before := m.conversation
	typeKeys(m, "/c")
	key(m, tea.KeyEsc)
	if m.editor.Value() != "/c" || m.commandMenuView() != "" {
		t.Fatal("Escape should only close suggestions")
	}
	key(m, tea.KeyLeft)
	key(m, tea.KeyRight)
	if m.commandMenuView() != "" {
		t.Fatal("cursor movement should not reopen suggestions")
	}
	key(m, tea.KeyBackspace)
	typeKeys(m, "c")
	key(m, tea.KeyDown)
	if m.conversation != before || m.editor.Value() != "/c" || !strings.Contains(m.commandMenuView(), "❯ /clear") {
		t.Fatal("navigation should select /clear without completing or running it")
	}
	key(m, tea.KeyEnter)
	if m.turn != nil || len(m.conversation.Messages) != 0 || m.conversation.Usage.Input != nil || m.commandMenuView() != "" || m.editor.Value() != "" {
		t.Fatal("Enter should run the selected command through the regular submission path")
	}
}

func TestCommandMenuLeavesOrdinaryTextAlone(t *testing.T) {
	for _, draft := range []string{"/tmp/maki", "Look at /context", " /p", "/co\nmultiline"} {
		t.Run(draft, func(t *testing.T) {
			backend := &modelBackend{}
			m := selectionTestTUI(t, "ollama", backend)
			typeKeys(m, draft)
			if m.commandMenuView() != "" {
				t.Fatalf("suggestions for %q: %q", draft, m.commandMenuView())
			}
			key(m, tea.KeyEnter)
			if m.turn == nil {
				t.Fatalf("%q not sent as ordinary text", draft)
			}
			for m.turn != nil {
				m.Update(m.turn.next())
			}
			if len(backend.requests) != 1 || backend.requests[0].input[0].Content != draft {
				t.Fatalf("ordinary text modified: %+v", backend.requests)
			}
		})
	}
}

func TestCommandMenuFitsSmallWindows(t *testing.T) {
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	typeKeys(m, "/")
	for _, dims := range [][2]int{{18, 8}, {12, 7}, {6, 4}} {
		m.resize(dims[0], dims[1])
		view := m.View()
		if strings.ContainsRune(m.commandMenuView(), '\x1b') || lipgloss.Height(view) > m.height || lipgloss.Width(view) > m.width {
			t.Fatalf("%dx%d: %q", m.width, m.height, view)
		}
	}
	if menu := m.commandMenuView(); menu != "" || m.editor.Value() != "/" {
		t.Fatal("menu should hide when there is no vertical room without clearing the input")
	}
}
