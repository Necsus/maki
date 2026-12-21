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

func compactWarning(session SessionInfo) string {
	destination := fmt.Sprintf("%s / %s", session.providerLabel(), strconv.QuoteToASCII(session.Model))
	if session.Provider == "openai" && session.Profile != "" {
		destination += " (profil " + strconv.QuoteToASCII(session.Profile) + ")"
	}
	return "Destinataire : " + destination + "\n\nL’historique actif entier sera transmis pour produire un résumé qui peut omettre ou déformer des informations."
}

func (m *tui) requestCompact() {
	m.editor.Reset()
	m.layout(false)
	if !m.conversation.CanCompact() {
		m.addLocalNotice(compactEmpty)
		return
	}
	if m.openAIRequiresLogin() {
		m.showLoginNotice()
		return
	}
	m.compactConsent = true
}

func (m *tui) compactConsentView() (string, bool) {
	text := compactWarning(m.session) + "\n\nCtrl+Y pour envoyer · Échap pour annuler"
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
		m.compactConsent = false
	case tea.KeyCtrlY:
		if _, visible := m.compactConsentView(); visible {
			m.compactConsent = false
			return m.startExchange("/compact", true)
		}
	}
	return nil
}

func (out *terminalText) confirmCompact(input *bufio.Scanner) (bool, error) {
	if !out.conversation.CanCompact() {
		return false, out.printf("%s\n", compactEmpty)
	}
	if err := out.printf("%s\nTapez oui pour envoyer, ou Entrée pour annuler : ", compactWarning(out.session)); err != nil {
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
	next, err := a.Compact(ctx, out.conversation, false)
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
