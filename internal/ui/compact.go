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
	compactEmpty = "No new messages to summarize."
	compactDone  = "Context compacted. Use /context to view the summary."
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
		destination += " (profile " + strconv.QuoteToASCII(session.Profile) + ")"
	}
	return destination
}

func compactWarning(session SessionInfo, consent compactConsent) string {
	text := "Recipient: " + session.destination() + "\n\n"
	if consent == consentAutoCompact {
		return text + "After a successful turn, if context usage reaches 75% and enough space remains, Maki may resend the entire active history (including tool results) for summarization. At most once per turn until disabled, the recipient changes, or Maki closes. The summary may omit or distort information."
	}
	return text + "The entire active history will be sent for summarization. The summary may omit or distort information."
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
	action := "send"
	if m.compactConsent == consentAutoCompact {
		action = "enable"
	}
	text := compactWarning(m.session, m.compactConsent) + "\n\nCtrl+Y to " + action + " · Esc to cancel"
	view := lipgloss.NewStyle().Width(m.width).Render(text)
	if lipgloss.Height(view) > m.height {
		return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).Render("Enlarge the window or press Esc to cancel."), false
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
	action := "enable"
	if consent == consentManualCompact {
		if !out.conversation.CanCompact() {
			return false, out.printf("%s\n", compactEmpty)
		}
		action = "send"
	}
	if err := out.printf("%s\nType yes to %s, or press Enter to cancel: ", compactWarning(out.session, consent), action); err != nil {
		return false, err
	}
	if !input.Scan() {
		if err := input.Err(); err != nil {
			return false, fmt.Errorf("read compaction confirmation: %w", err)
		}
		return false, nil
	}
	if strings.TrimSpace(input.Text()) != "yes" {
		return false, out.printf("Compaction canceled.\n")
	}
	return true, nil
}

func (out *terminalText) compact(ctx context.Context, a *agent.Agent) error {
	next, err := a.Compact(ctx, out.conversation, nil, agent.ReasoningDefault)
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
