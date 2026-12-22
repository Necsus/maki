package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
)

type readConsent struct {
	request  agent.ReadRequest
	decision chan bool
}

func (t *turn) confirmRead(request agent.ReadRequest) bool {
	consent := &readConsent{request: request, decision: make(chan bool, 1)}
	select {
	case t.fragments <- fragmentMsg{turn: t, consent: consent}:
	case <-t.ctx.Done():
		return false
	}
	select {
	case allow := <-consent.decision:
		return allow
	case <-t.ctx.Done():
		return false
	}
}

func (m *tui) readConsentView() (string, bool) {
	r := m.readConsent.request
	text := fmt.Sprintf("Autoriser la lecture et l’envoi de cet extrait ?\n\nFichier : %s\nLignes : %d à %d incluses\nDestinataire : %s / %s\n\nL’extrait (32 Kio au plus) rejoindra le contexte et pourra suivre vos prochains envois, même après un changement de modèle ou de fournisseur. /clear retire le contexte.\n\nCtrl+Y pour autoriser · Échap pour refuser",
		strconv.QuoteToASCII(r.Path), r.Start, r.End, m.session.providerLabel(), strconv.QuoteToASCII(m.session.Model))
	view := lipgloss.NewStyle().Width(m.width).Render(text)
	if lipgloss.Height(view) > m.height {
		return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).Render("Agrandis la fenêtre ou appuie sur Échap pour refuser."), false
	}
	return view, true
}

func (m *tui) readConsentKey(key tea.KeyMsg) {
	if key.Paste {
		return
	}
	allow := key.Type == tea.KeyCtrlY
	if allow {
		if _, visible := m.readConsentView(); !visible {
			return
		}
		if answer := &m.current().answer; answer.Len() > 0 {
			answer.WriteString("\n\n")
			m.refresh()
		}
	} else if key.Type != tea.KeyEsc {
		return
	}
	m.readConsent.decision <- allow
	m.readConsent = nil
}

func toolNotice(requests *agent.ToolRequests) string {
	var b strings.Builder
	b.WriteString("Outil non exécuté.")
	if len(requests.Calls) > 1 || requests.Overflow {
		b.WriteString(" Appels multiples.")
	}
	if requests.Overflow {
		b.WriteString(" Les demandes suivantes ne sont pas affichées.")
	}
	if requests.Cause != nil {
		b.WriteString(" Flux non confirmé.")
	}
	// Citer chaque valeur sur une seule ligne, y compris les contrôles Unicode.
	for _, call := range requests.Calls {
		fmt.Fprintf(&b, "\nNom : %s\nArguments : %s", strconv.QuoteToASCII(call.Name), strconv.QuoteToASCII(call.Arguments))
		if problem := call.Problem(); problem != "" {
			fmt.Fprintf(&b, "\nMotif : %s.", problem)
		}
	}
	return b.String()
}
