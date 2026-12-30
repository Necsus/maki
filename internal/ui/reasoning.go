package ui

import (
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
)

const statusNoticeDuration = 2 * time.Second

type statusNoticeExpired struct{ now time.Time }

func (m *tui) showStatusNotice(text string) tea.Cmd {
	m.statusNotice = text
	m.statusNoticeUntil = m.currentTime().Add(statusNoticeDuration)
	return tea.Tick(statusNoticeDuration, func(now time.Time) tea.Msg { return statusNoticeExpired{now} })
}

func (m *tui) clearStatusNotice() {
	m.statusNotice = ""
	m.statusNoticeUntil = time.Time{}
}

// saveReasoningChoice mémorise le niveau courant avec le couple
// fournisseur/modèle actif. Un échec ne change pas le réglage en mémoire.
func (m *tui) saveReasoningChoice() tea.Cmd {
	if m.saveChoice == nil || !slices.Contains(providerChoices, m.session.Provider) || m.session.Model == "" {
		return nil
	}
	choice := modelChoice{Provider: m.session.Provider, Model: m.session.Model, Reasoning: m.reasoning}
	if err := m.saveChoice(choice); err != nil {
		return m.showStatusNotice("Could not save reasoning effort.")
	}
	return nil
}

func (m *tui) cycleReasoning() tea.Cmd {
	if m.harness == harnessAntigravity || m.agent == nil {
		return m.showStatusNotice("Reasoning effort unavailable for this model.")
	}
	levels := m.agent.ReasoningEfforts()
	if len(levels) == 0 {
		m.reasoning = agent.ReasoningDefault
		return m.showStatusNotice("Reasoning effort unavailable for this model.")
	}
	m.clearStatusNotice()
	if m.reasoning == agent.ReasoningDefault {
		m.reasoning = levels[0]
	} else if idx := slices.Index(levels, m.reasoning); idx < 0 {
		m.reasoning = levels[0]
	} else if idx+1 < len(levels) {
		m.reasoning = levels[idx+1]
	} else {
		m.reasoning = agent.ReasoningDefault
	}
	return m.saveReasoningChoice()
}

func (m *tui) modelHeaderLabel(maxWidth int) string {
	levels := m.agent.ReasoningEfforts()
	if len(levels) == 0 {
		return lipgloss.NewStyle().MaxWidth(maxWidth).Render(m.model)
	}
	choice := "default"
	if m.reasoning != agent.ReasoningDefault && slices.Contains(levels, m.reasoning) {
		choice = string(m.reasoning)
	}
	return lipgloss.NewStyle().MaxWidth(maxWidth).Render(m.model + " · " + choice)
}
