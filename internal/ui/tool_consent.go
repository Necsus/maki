package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type toolConsent struct {
	warning  string
	decision chan bool
}

func (t *turn) approveTool(warning string) bool {
	consent := &toolConsent{warning: warning, decision: make(chan bool, 1)}
	select {
	case t.fragments <- fragmentMsg{turn: t, consent: consent}:
	case <-t.ctx.Done():
		return false
	}
	select {
	case decision := <-consent.decision:
		return decision
	case <-t.ctx.Done():
		return false
	}
}

func (m *tui) toolConsentView() (string, bool) {
	text := m.toolConsent.warning + "\n\nDestinataire : " + m.session.destination() + "\n\n" +
		"Le résultat pourra être réutilisé dans le contexte, même après un changement de fournisseur. /clear retire ce contexte pour les prochains envois.\n\n" +
		"Ctrl+Y pour autoriser cet appel · Échap pour refuser"
	view := lipgloss.NewStyle().Width(m.width).Render(text)
	if lipgloss.Height(view) > m.height || lipgloss.Width(view) > m.width {
		return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).Render("Agrandis la fenêtre ou appuie sur Échap pour refuser."), false
	}
	return view, true
}

func (m *tui) toolConsentKey(key tea.KeyMsg) {
	if key.Paste {
		return
	}
	switch key.Type {
	case tea.KeyCtrlY:
		if _, visible := m.toolConsentView(); !visible {
			return
		}
	case tea.KeyEsc:
	default:
		return
	}
	m.toolConsent.decision <- key.Type == tea.KeyCtrlY
	m.toolConsent = nil
}
