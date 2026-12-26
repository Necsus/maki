package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

type toolConsent struct {
	request  agent.ToolConsent
	decision chan agent.ToolDecision
	cursor   int // -1 tant qu’aucune flèche n’a été utilisée.
}

func (t *turn) approveTool(request agent.ToolConsent) agent.ToolDecision {
	consent := &toolConsent{request: request, decision: make(chan agent.ToolDecision, 1)}
	select {
	case t.fragments <- fragmentMsg{turn: t, consent: consent}:
	case <-t.ctx.Done():
		return agent.ToolRefused
	}
	select {
	case decision := <-consent.decision:
		return decision
	case <-t.ctx.Done():
		return agent.ToolRefused
	}
}

func (m *tui) receiveToolConsent(consent *toolConsent) {
	consent.cursor = -1
	m.toolConsent = consent
}

type consentAction struct {
	label, shortcut string
	key             tea.KeyType
}

func (m *tui) consentActions() []consentAction {
	return []consentAction{
		{"Allow once", "Ctrl+Y", tea.KeyCtrlY},
		{"Deny and stop this turn", "Esc", tea.KeyEsc},
	}
}

func (m *tui) toolConsentView() (string, bool) {
	// Réserver au moins une ligne de conversation, le statut et le séparateur.
	height := max(1, m.height-3)
	width := m.width - 2*m.inset()
	const hint = "↑↓ Choose   Enter Confirm   Esc Deny"
	if width >= lipgloss.Width(hint) {
		panel := m.consentPanel(width, hint)
		if lipgloss.Height(panel) <= height && lipgloss.Width(panel) <= m.width {
			return panel, true
		}
	}
	return lipgloss.NewStyle().Width(m.width).MaxHeight(height).Render("Enlarge the window or press Esc to deny."), false
}

func (m *tui) consentPanel(width int, hint string) string {
	var b strings.Builder
	p := m.styles
	request := m.toolConsent.request
	s := request.Scope
	indent := strings.Repeat(" ", m.inset())
	prefix := "\n" + indent
	b.WriteString(indent)
	b.WriteString(p.salmon.paint("Approval required"))
	field := func(label, value string) {
		line := traceLine{label: fmt.Sprintf("%-16s", label), detail: value, color: p.gray}
		line.write(&b, prefix, width)
	}
	if s.Tool != "" {
		b.WriteString(p.gray.paint("  ·  Tool: "))
		b.WriteString(s.Tool)
	}
	if agent.IsShellTool(s.Tool) {
		field("Command", strconv.QuoteToASCII(s.Command))
		field("Timeout", fmt.Sprintf("%ds", s.TimeoutSec))
		field("Launch dir", strconv.QuoteToASCII(s.Path))
		field("Reason", "Requires a local shell process.")
	} else if s.Tool != "" {
		reason := "Target ignored by .agentignore."
		switch {
		case s.IgnoreRule:
			reason = "Modifies .agentignore exclusion rules."
		case s.Ignored:
			reason = "Target ignored by .agentignore."
		case s.Outside:
			reason = "Target outside the launch directory."
		}
		field("Target", toolScopeTarget(s))
		field("Launch dir", m.dir)
		field("Reason", reason)
	}
	field("Recipient", m.session.destination())
	b.WriteByte('\n')
	// Les textes proviennent de l’appel, jamais d’une lecture avant l’accord.
	if s.OldText != "" {
		traceLine{detail: "  - old_text=" + strconv.QuoteToASCII(s.OldText), background: p.removed}.write(&b, prefix, width)
		traceLine{detail: "  + new_text=" + strconv.QuoteToASCII(s.NewText), background: p.added}.write(&b, prefix, width)
	} else if s.Operation != "" {
		traceLine{detail: "  + content=" + strconv.QuoteToASCII(s.NewText), background: p.added}.write(&b, prefix, width)
	}
	line := func(text string) {
		b.WriteString(prefix)
		b.WriteString(strings.ReplaceAll(ansi.Wrap(text, width, ""), "\n", prefix))
	}
	line(request.Warning)
	line(p.gray.paint("Results stay in context after a provider change. /clear excludes them from future requests, not past ones."))
	line(p.gray.paint("This approval applies to this call only."))
	b.WriteByte('\n')
	for i, action := range m.consentActions() {
		b.WriteString(prefix)
		row := fmt.Sprintf("%-28s  %s", action.label, action.shortcut)
		if i == m.toolConsent.cursor {
			b.WriteString(p.command.paint("❯ " + row))
		} else {
			b.WriteString("  ")
			b.WriteString(row)
		}
	}
	b.WriteString(prefix)
	b.WriteString(p.gray.paint(hint))
	return b.String()
}

func (m *tui) toolConsentKey(key tea.KeyMsg) {
	if key.Paste || m.turn.ctx.Err() != nil {
		return
	}
	consent := m.toolConsent
	if key.Type != tea.KeyEsc {
		if _, visible := m.toolConsentView(); !visible {
			return
		}
	}
	actions := m.consentActions()
	switch key.Type {
	case tea.KeyDown:
		consent.cursor = min(consent.cursor+1, len(actions)-1)
		return
	case tea.KeyUp:
		if consent.cursor < 0 {
			consent.cursor = len(actions) - 1
		} else {
			consent.cursor = max(0, consent.cursor-1)
		}
		return
	case tea.KeyEnter:
		if consent.cursor < 0 || consent.cursor >= len(actions) {
			return
		}
		key.Type = actions[consent.cursor].key
	}
	decision := agent.ToolRefused
	switch key.Type {
	case tea.KeyCtrlY:
		decision = agent.ToolApproved
	case tea.KeyEsc:
	default:
		return
	}
	consent.decision <- decision
	m.toolConsent = nil
}
