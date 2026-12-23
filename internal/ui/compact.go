package ui

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
)

const (
	compactEmpty = "Aucun nouvel échange à résumer."
	compactDone  = "Contexte compacté. Consultez /context pour voir le résumé."
)

type compactConsent int

const (
	noCompactConsent compactConsent = iota
	consentManualCompact
	consentAutoCompact
)

func (session SessionInfo) destination() string {
	destination := fmt.Sprintf("%s / %s", session.providerLabel(), strconv.QuoteToASCII(session.Model))
	if session.Provider == "openai" && session.Profile != "" {
		destination += " (profil " + strconv.QuoteToASCII(session.Profile) + ")"
	}
	return destination
}

func compactWarning(session SessionInfo, consent compactConsent) string {
	text := "Destinataire : " + session.destination() + "\n\n"
	if consent == consentAutoCompact {
		return text + "Après un tour réussi, si le seuil de 75 % est atteint et que la marge le permet, Maki pourra renvoyer l’historique actif entier (résultats d’outils compris) pour le résumer. Au plus un envoi par tour, jusqu’à désactivation, changement de destinataire ou fermeture. Le résumé peut omettre ou déformer des informations."
	}
	return text + "L’historique actif entier sera transmis pour produire un résumé qui peut omettre ou déformer des informations."
}

func (m *tui) requestCompact() {
	m.editor.Reset()
	m.layout(false)
	if !m.conversation.CanCompact() {
		m.addLocalNotice(compactEmpty)
		return
	}
	if m.requiresLogin() {
		m.showLoginNotice()
		return
	}
	m.compactConsent = consentManualCompact
}

func (m *tui) compactConsentView() (string, bool) {
	action := "envoyer"
	if m.compactConsent == consentAutoCompact {
		action = "activer"
	}
	text := compactWarning(m.session, m.compactConsent) + "\n\nCtrl+Y pour " + action + " · Échap pour annuler"
	view := lipgloss.NewStyle().Width(m.width).Render(text)
	if lipgloss.Height(view) > m.height {
		return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).Render("Agrandis la fenêtre ou appuie sur Échap pour annuler."), false
	}
	return view, true
}

func (m *tui) compactConsentKey(key tea.KeyMsg) tea.Cmd {
	if key.Paste {
		return nil
	}
	switch key.Type {
	case tea.KeyEsc:
		m.compactConsent = noCompactConsent
	case tea.KeyCtrlY:
		if _, visible := m.compactConsentView(); visible {
			consent := m.compactConsent
			m.compactConsent = noCompactConsent
			if consent == consentAutoCompact {
				m.autoCompact = m.agent
				m.addLocalNotice(autoCompactActivated)
				return nil
			}
			return m.startExchange("/compact", true)
		}
	}
	return nil
}

func (out *terminalText) confirmCompact(input *bufio.Scanner, consent compactConsent) (bool, error) {
	action := "activer"
	if consent == consentManualCompact {
		if !out.conversation.CanCompact() {
			return false, out.printf("%s\n", compactEmpty)
		}
		action = "envoyer"
	}
	if err := out.printf("%s\nTapez oui pour %s, ou Entrée pour annuler : ", compactWarning(out.session, consent), action); err != nil {
		return false, err
	}
	if !input.Scan() {
		if err := input.Err(); err != nil {
			return false, fmt.Errorf("lire la confirmation de compactage : %w", err)
		}
		return false, nil
	}
	if strings.TrimSpace(input.Text()) != "oui" {
		return false, out.printf("Compactage annulé.\n")
	}
	return true, nil
}

func (out *terminalText) compact(ctx context.Context, a *agent.Agent) error {
	next, err := a.Compact(ctx, out.conversation, nil)
	if err != nil {
		return err
	}
	if err := out.printf("%s\n", compactDone); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	out.conversation = next
	return nil
}
