package ui

import (
	"bufio"
	"context"

	"github.com/necsus/maki/internal/agent"
)

const (
	autoCompactActivated   = "Automatic compaction enabled."
	autoCompactDeactivated = "Automatic compaction disabled."
	autoCompactStarted     = "Automatic compaction: 75% threshold reached."
	autoCompactSkipped     = "Automatic compaction skipped: "
	autoCompactReserve     = 1024 // 256 pour la consigne, 768 pour le résumé (estimations).
)

// Évalué une fois, après avoir enregistré la réponse finale du tour utilisateur.
func compactAfterTurn(authorized, active *agent.Agent, c *agent.Conversation) (ready bool, notice string) {
	switch {
	case authorized == nil || c == nil:
		return false, ""
	case authorized != active:
		return false, autoCompactSkipped + "recipient not approved."
	case c.Estimate == nil || c.Estimate.Occupied == nil || *c.Estimate.Occupied < 0:
		return false, autoCompactSkipped + "context usage unavailable."
	case c.Estimate.Window == nil || *c.Estimate.Window <= 0:
		return false, autoCompactSkipped + "unknown context window."
	}
	occupied, window := *c.Estimate.Occupied, *c.Estimate.Window
	// ceil(3 × fenêtre / 4), sans arrondi d’affichage ni multiplication.
	if occupied < window-window/4 {
		return false, ""
	}
	if window-occupied < autoCompactReserve {
		return false, autoCompactSkipped + "fewer than 1,024 tokens remaining."
	}
	return true, ""
}

func (m *tui) requestAutoCompact() {
	m.editor.Reset()
	m.layout(false)
	if m.autoCompact != nil {
		m.autoCompact = nil
		m.addLocalNotice(autoCompactDeactivated)
		return
	}
	if m.requiresLogin() {
		m.showLoginNotice()
		return
	}
	if m.agent != nil {
		m.compactConsent = consentAutoCompact
	}
}

func (out *terminalText) toggleAutoCompact(input *bufio.Scanner, a *agent.Agent) error {
	if out.autoCompact != nil {
		out.autoCompact = nil
		return out.printf("%s\n", autoCompactDeactivated)
	}
	ok, err := out.confirmCompact(input, consentAutoCompact)
	if err != nil || !ok {
		return err
	}
	out.autoCompact = a
	return out.printf("%s\n", autoCompactActivated)
}

func (out *terminalText) maybeAutoCompact(ctx context.Context, a *agent.Agent) error {
	ready, notice := compactAfterTurn(out.autoCompact, a, out.conversation)
	if notice != "" {
		return out.printf("%s\n", notice)
	}
	if !ready {
		return nil
	}
	if err := out.printf("%s Press Ctrl+C to interrupt.\n", autoCompactStarted); err != nil {
		return err
	}
	return out.compact(ctx, a)
}
