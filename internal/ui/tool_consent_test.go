package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

func pendingConsent(t *testing.T) (*tui, <-chan agent.ToolDecision) {
	t.Helper()
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama", Model: "test"}, false)
	m.dir = "/essai"
	m.turn = &turn{ctx: t.Context()}
	m.viewport.SetContent("Question en cours")
	m.editor.SetValue("Brouillon masqué")
	c := &toolConsent{
		request: agent.ToolConsent{
			Scope:   agent.ToolScope{Tool: "edit", Path: "ignore.txt", OldText: "avant", NewText: "après\n"},
			Warning: "Lecture locale puis écriture sans seconde confirmation.",
		},
		decision: make(chan agent.ToolDecision, 1),
	}
	m.receiveToolConsent(c)
	return m, c.decision
}

func TestToolConsentPanelAndNavigation(t *testing.T) {
	for _, tc := range []struct {
		label string
		keys  []tea.KeyType
		want  agent.ToolDecision
	}{
		{"Allow once", nil, agent.ToolApproved},
		{"Deny and stop this turn", []tea.KeyType{tea.KeyDown}, agent.ToolRefused},
	} {
		t.Run(tc.label, func(t *testing.T) {
			m, decisions := pendingConsent(t)
			m.styles = palette{salmon: "91", removed: "41", added: "42", command: "35"}
			view := m.View()
			if lipgloss.Height(view) != m.height || lipgloss.Width(view) != m.width ||
				!strings.Contains(view, "Question en cours") || strings.Contains(view, "Brouillon masqué") ||
				!strings.Contains(view, "\x1b[35m❯ Allow once") {
				t.Fatalf("panneau initial : %q", view)
			}
			for _, want := range []string{"\x1b[91mApproval required", "\x1b[41m  - old_text=\"avant\"", "\x1b[42m  + new_text=\"apr\\u00e8s\\n\"", "Target ignored by .agentignore.", "One call only."} {
				if !strings.Contains(view, want) {
					t.Fatalf("%q absent du panneau : %q", want, view)
				}
			}
			if strings.Contains(view, "Ctrl+G") || strings.Contains(view, "Allow for this session") {
				t.Fatalf("option de session inattendue : %q", view)
			}
			key(m, tea.KeyCtrlG)
			m.Update(tea.KeyMsg{Type: tea.KeyDown, Paste: true})
			for _, k := range tc.keys {
				key(m, k)
			}
			m.Update(tea.KeyMsg{Type: tea.KeyEnter, Paste: true})
			if len(decisions) != 0 || !strings.Contains(m.View(), "\x1b[35m❯ "+tc.label) {
				t.Fatalf("sélection incorrecte : %s", m.View())
			}
			key(m, tea.KeyEnter)
			if len(decisions) != 1 || <-decisions != tc.want || m.toolConsent != nil {
				t.Fatal("décision incorrecte")
			}
			if !strings.Contains(ansi.Strip(m.View()), "Brouillon masqué") {
				t.Fatal("zone de saisie non restaurée")
			}
		})
	}
}

func TestToolConsentRequiresVisibleDetailsAndFreshSelection(t *testing.T) {
	m, decisions := pendingConsent(t)
	key(m, tea.KeyDown)
	m.resize(60, 9)
	if !strings.Contains(m.View(), "Enlarge") {
		t.Fatal(m.View())
	}
	for _, k := range []tea.KeyType{tea.KeyDown, tea.KeyEnter, tea.KeyCtrlY, tea.KeyCtrlG} {
		key(m, k)
	}
	m.resize(80, 24)
	key(m, tea.KeyEnter)
	if len(decisions) != 0 || strings.Contains(m.View(), "❯") {
		t.Fatal("accord ou sélection après redimensionnement")
	}
	m.toolConsent.request.Scope.NewText = strings.Repeat("extrait ", 400)
	key(m, tea.KeyCtrlY)
	if len(decisions) != 0 || !strings.Contains(m.View(), "Enlarge") {
		t.Fatal("accord malgré un aperçu incomplet")
	}
	key(m, tea.KeyEsc)
	if len(decisions) != 1 || <-decisions != agent.ToolRefused {
		t.Fatal("refus impossible en petite fenêtre")
	}
}

func TestToolConsentShowsIgnoreRuleReason(t *testing.T) {
	m, decisions := pendingConsent(t)
	m.toolConsent.request.Scope = agent.ToolScope{Tool: "edit", Path: ".agentignore", OldText: "a", NewText: "b", IgnoreRule: true}
	view := strings.Join(strings.Fields(m.View()), " ")
	if !strings.Contains(view, "Modifies .agentignore exclusion rules.") || strings.Contains(view, "Ctrl+G") {
		t.Fatal(view)
	}
	key(m, tea.KeyCtrlG)
	if len(decisions) != 0 || m.toolConsent == nil {
		t.Fatal("Ctrl+G ne doit pas autoriser l’appel")
	}
	key(m, tea.KeyEsc)
	if len(decisions) != 1 || <-decisions != agent.ToolRefused {
		t.Fatal("refus attendu")
	}
}

func TestToolConsentWrapsFieldsUnderValueColumn(t *testing.T) {
	m, _ := pendingConsent(t)
	m.toolConsent.request.Scope = agent.ToolScope{
		Tool:       "powershell",
		Command:    `Get-ChildItem -Force | Select-Object Mode,Length,Name | Format-Table -AutoSize`,
		Path:       `C:\travail`,
		TimeoutSec: 120,
	}
	m.resize(50, 24)
	panel, visible := m.toolConsentView()
	if !visible {
		t.Fatal("panneau tronqué")
	}
	lines := strings.Split(ansi.Strip(panel), "\n")
	start, end := -1, -1
	for i, line := range lines {
		switch {
		case strings.Contains(line, "Command"):
			start = i
		case strings.Contains(line, "Timeout"):
			end = i
		}
	}
	if start < 0 || end <= start+1 {
		t.Fatalf("commande non repliée : %q", lines)
	}
	indent := strings.Repeat(" ", m.inset()+16)
	for _, line := range lines[start+1 : end] {
		if !strings.HasPrefix(line, indent) || strings.TrimSpace(line) == "" {
			t.Fatalf("continuation mal alignée : %q", line)
		}
	}
}
