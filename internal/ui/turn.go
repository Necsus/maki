package ui

import (
	"context"
	"errors"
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
	fragments chan fragmentMsg
	compact   bool
	// Le résultat n’est lu qu’après fermeture du canal.
	result *agent.Conversation
	err    error
}

func startTurn(ctx context.Context, a *agent.Agent, current *agent.Conversation, question string, compact bool, tools *agent.ToolSelection) *turn {
	ctx, cancel := context.WithCancel(ctx)
	t := &turn{ctx: ctx, cancel: cancel, fragments: make(chan fragmentMsg), compact: compact}
	go func() {
		if compact {
			t.result, t.err = a.Compact(ctx, current, tools)
		} else {
			t.result, t.err = a.AskWithTools(ctx, current, question, t, tools, t.observeTool)
		}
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
	case t.fragments <- fragmentMsg{turn: t, text: string(data)}:
		return len(data), nil
	case <-t.ctx.Done():
		return 0, t.ctx.Err()
	}
}

type fragmentMsg struct {
	turn *turn
	text string
	tool *agent.ToolExecution
	done bool
}

func (t *turn) next() tea.Msg {
	if msg, ok := <-t.fragments; ok {
		return msg
	}
	return fragmentMsg{turn: t, done: true}
}

func (m *tui) receive(msg fragmentMsg) tea.Cmd {
	t := m.turn
	x := m.current()
	if !msg.done {
		if t.ctx.Err() == nil {
			if msg.tool != nil {
				if x.answer.Len() > 0 {
					x.beforeTool = x.answer.String() + "\n\n"
					x.answer.Reset()
				}
				x.beforeTool += m.styles.command.paint(toolTrace(*msg.tool))
			} else {
				x.answer.WriteString(terminalSafe(msg.text))
			}
			m.refresh()
		}
		return t.next
	}
	completedQuestion := false
	var requests *agent.ToolRequests
	if t.ctx.Err() != nil {
		message := "Génération interrompue."
		if t.compact {
			message = "Compactage interrompu."
		}
		x.notice = m.styles.gray.paint(message)
	} else if !t.compact && errors.As(t.err, &requests) {
		x.notice = m.styles.gray.paint(toolNotice(requests))
	} else if t.err != nil {
		message := terminalSafe(t.err.Error())
		if x.answer.Len() > 0 {
			message = "Réponse partielle : " + message
		}
		x.notice = m.styles.red.paint(message)
	} else {
		m.conversation = t.result
		completedQuestion = !t.compact
		if t.compact {
			x.notice = m.styles.gray.paint(compactDone)
		}
	}
	t.cancel()
	m.turn = nil
	if m.quitting {
		return tea.Quit
	}
	if completedQuestion && m.ctx.Err() == nil {
		ready, notice := compactAfterTurn(m.autoCompact, m.agent, m.conversation)
		if ready {
			return m.startExchange(autoCompactStarted+" Échap pour interrompre.", true)
		}
		if notice != "" {
			x.notice = m.styles.gray.paint(notice)
		}
	}
	m.editor.Focus()
	m.refresh()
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
