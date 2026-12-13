package ui

import (
	"context"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

// Le fournisseur ne touche jamais au terminal. Un envoi en attente est
// débloqué par l’annulation, même si la boucle TUI s’est arrêtée.
type turn struct {
	ctx       context.Context
	cancel    context.CancelFunc
	fragments chan string
	err       error // lu seulement après fermeture du canal
}

func startTurn(ctx context.Context, a *agent.Agent, question string) *turn {
	ctx, cancel := context.WithCancel(ctx)
	t := &turn{ctx: ctx, cancel: cancel, fragments: make(chan string)}
	go func() {
		t.err = a.Ask(ctx, question, t)
		close(t.fragments)
	}()
	return t
}

func (t *turn) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if err := t.ctx.Err(); err != nil {
		return 0, err
	}
	select {
	case t.fragments <- string(data):
		return len(data), nil
	case <-t.ctx.Done():
		return 0, t.ctx.Err()
	}
}

type fragmentMsg struct {
	turn *turn
	text string
	done bool
}

func (t *turn) next() tea.Msg {
	text, ok := <-t.fragments
	return fragmentMsg{turn: t, text: text, done: !ok}
}

func (m *tui) receive(msg fragmentMsg) tea.Cmd {
	t := m.turn
	if msg.done {
		// Réactiver l’éditeur seulement après publication de la dernière ligne.
		last := m.finalText()
		m.line.Reset()
		t.cancel()
		if last == "" {
			return m.release()
		}
		return tea.Sequence(tea.Println(m.wrap(last)), func() tea.Msg { return publishedMsg{t} })
	}
	if t.ctx.Err() != nil {
		return t.next
	}
	if !m.started {
		m.started = true
		m.line.WriteString(m.styles.salmon.Render("◉"))
		m.line.WriteByte(' ')
	}
	// Seule la ligne en cours appartient à View. Les lignes terminées vont
	// dans le défilement natif, dans l’ordre, avant de lire la suite du flux.
	text := terminalSafe(msg.text)
	last := strings.LastIndexByte(text, '\n')
	if last < 0 {
		m.line.WriteString(text)
		return t.next
	}
	m.line.WriteString(text[:last])
	lines := m.line.String()
	m.line.Reset()
	m.line.WriteString(text[last+1:])
	return tea.Sequence(tea.Println(m.wrap(lines)), t.next)
}

func (m *tui) finalText() string {
	t := m.turn
	var lines []string
	if m.line.Len() != 0 {
		lines = append(lines, m.line.String())
	}
	if t.ctx.Err() != nil {
		lines = append(lines, m.styles.gray.Render("Génération interrompue."))
	} else if t.err != nil {
		message := terminalSafe(t.err.Error())
		if m.started {
			message = "Réponse partielle : " + message
		}
		lines = append(lines, m.styles.red.Render(message))
	}
	return strings.Join(lines, "\n")
}

type publishedMsg struct{ turn *turn }

func (m *tui) release() tea.Cmd {
	m.turn = nil
	if m.quitting {
		return tea.Quit
	}
	return nil
}

// Les données du modèle ne doivent pas piloter le curseur du terminal.
func terminalSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
