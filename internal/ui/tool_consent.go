package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
)

type toolConsent struct {
	request  agent.ToolConsent
	decision chan agent.ToolDecision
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
	if consent.request.Scope.Tool != "" && m.toolApprovals.covers(consent.request.Scope) {
		consent.decision <- agent.ToolApprovalReused
		return
	}
	m.toolConsent = consent
}

func (m *tui) toolConsentView() (string, bool) {
	request := m.toolConsent.request
	text := request.Warning
	if s := request.Scope; s.Tool != "" {
		reason := "Cible exclue des lectures automatiques."
		if s.Outside {
			reason = "Cible hors du dossier de lancement."
		}
		text = fmt.Sprintf("Outil : %s · Dossier de lancement : %s\nCible : %s\n%s\n\n%s",
			s.Tool, m.dir, toolScopeArguments(s), reason, text)
	}
	text += "\n\nDestinataire : " + m.session.destination() + "\n\n" +
		"Le résultat pourra être réutilisé dans le contexte, même après révocation ou changement de fournisseur. /clear retire ce contexte des prochains envois, pas des envois passés.\n\n" +
		"Ctrl+Y : autoriser cet appel · Échap : refuser et arrêter le tour"
	if restriction := m.sessionApprovalRestriction(request.Scope); restriction != "" {
		if request.Scope.Tool != "" {
			text += "\n" + restriction
		}
	} else {
		text += "\nCtrl+G : même appel pour la session, jusqu’à révocation, changement de destinataire ou fermeture."
	}
	view := lipgloss.NewStyle().Width(m.width).Render(text)
	if lipgloss.Height(view) > m.height || lipgloss.Width(view) > m.width {
		return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).Render("Agrandis la fenêtre ou appuie sur Échap pour refuser."), false
	}
	return view, true
}

func (m *tui) toolConsentKey(key tea.KeyMsg) {
	if key.Paste || m.turn.ctx.Err() != nil {
		return
	}
	consent := m.toolConsent
	decision := agent.ToolRefused
	switch key.Type {
	case tea.KeyCtrlY, tea.KeyCtrlG:
		if _, visible := m.toolConsentView(); !visible {
			return
		}
		if key.Type == tea.KeyCtrlG {
			if m.sessionApprovalRestriction(consent.request.Scope) != "" {
				return
			}
			m.toolApprovals.remember(consent.request.Scope)
		}
		decision = agent.ToolApproved
	case tea.KeyEsc:
	default:
		return
	}
	consent.decision <- decision
	m.toolConsent = nil
}
