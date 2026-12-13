package ui

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
)

func runTUI(ctx context.Context, a *agent.Agent, provider, model string, color bool) error {
	m := newTUI(ctx, a, provider, model, color)
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(os.Stdin)).Run()
	// Une fermeture externe du terminal peut court-circuiter les touches de sortie.
	if m.turn != nil {
		m.turn.cancel()
		for range m.turn.fragments {
		}
	}
	return err
}

type tui struct {
	ctx    context.Context
	agent  *agent.Agent
	editor textarea.Model
	styles palette
	status string
	width  int
	height int

	turn     *turn
	frame    int
	started  bool
	line     strings.Builder
	quitting bool
}

func newTUI(ctx context.Context, a *agent.Agent, provider, model string, color bool) *tui {
	m := &tui{ctx: ctx, agent: a, styles: newPalette(color), status: terminalSafe(provider + " · " + model)}
	m.editor = textarea.New()
	m.editor.ShowLineNumbers = false
	m.editor.SetPromptFunc(2, func(row int) string {
		if row == 0 {
			return "❯ "
		}
		return "  "
	})
	m.editor.FocusedStyle = textarea.Style{Prompt: m.styles.salmon}
	m.editor.Cursor.SetMode(cursor.CursorStatic)
	m.editor.KeyMap.InsertNewline.SetKeys("ctrl+j")
	m.editor.MaxWidth = 0
	m.editor.Focus()
	m.resize(80, 24)
	return m
}

func (m *tui) resize(width, height int) {
	m.width, m.height = max(1, width), max(1, height)
	m.editor.SetWidth(m.width)
	m.editor.SetHeight(max(1, min(3, height-3)))
}

func (m *tui) Init() tea.Cmd { return nil }

type tickMsg struct{ turn *turn }

func tick(t *turn) tea.Cmd {
	return tea.Tick(frameInterval, func(time.Time) tea.Msg { return tickMsg{t} })
}

func (m *tui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		// Windows ne signale pas les redimensionnements via SIGWINCH.
		if runtime.GOOS == "windows" {
			return m, tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return tea.WindowSize()() })
		}
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			m.quitting = true
			if m.turn == nil {
				return m, tea.Quit
			}
			m.turn.cancel()
		case tea.KeyEsc:
			if m.turn != nil {
				m.turn.cancel()
			}
		case tea.KeyEnter:
			if m.turn == nil && !m.quitting {
				return m, m.submit()
			}
		}
	case tickMsg:
		if m.turn != nil && msg.turn == m.turn && !m.started && m.turn.ctx.Err() == nil {
			m.frame = (m.frame + 1) % len(frames)
			return m, tick(m.turn)
		}
	case fragmentMsg:
		if m.turn != nil && msg.turn == m.turn {
			return m, m.receive(msg)
		}
	case publishedMsg:
		if msg.turn == m.turn {
			return m, m.release()
		}
	}
	if m.turn != nil || m.quitting {
		return m, nil
	}
	var cmd tea.Cmd
	m.editor, cmd = m.editor.Update(msg)
	return m, cmd
}

func (m *tui) submit() tea.Cmd {
	question := m.editor.Value()
	switch strings.TrimSpace(question) {
	case "":
		return nil
	case "/quit":
		m.quitting = true
		return tea.Quit
	}
	m.editor.Reset()
	m.frame, m.started = 0, false
	m.turn = startTurn(m.ctx, m.agent, question)
	prompt := m.styles.salmon.Render("❯") + " " + terminalSafe(question)
	return tea.Batch(tick(m.turn), tea.Sequence(tea.Println(m.wrap(prompt)), m.turn.next))
}

func (m *tui) View() string {
	if m.quitting && m.turn == nil {
		return ""
	}
	rule := m.styles.gray.Render(strings.Repeat("─", m.width))
	if m.turn != nil {
		var text string
		if !m.started {
			frame := []rune(frames[m.frame])
			text = m.styles.green.Render(string(frame[0])) + m.styles.salmon.Render("◉") + m.styles.green.Render(string(frame[2])) + " Working…"
		} else if m.line.Len() > 0 {
			text = m.preview()
		}
		status := "Échap : interrompre"
		if gap := m.width - lipgloss.Width(m.status) - lipgloss.Width(status); gap > 1 {
			status = m.status + strings.Repeat(" ", gap) + status
		}
		return text + "\n" + rule + "\n" + m.styles.gray.Render(status)
	}
	return rule + "\n" + m.editor.View() + "\n" + rule + "\n" + m.styles.gray.Width(m.width).Render(m.status)
}

// Ne recalculer que la fin visible d’une très longue ligne à chaque fragment.
// La ligne entière sera publiée une seule fois dans le défilement natif.
func (m *tui) preview() string {
	text := m.line.String()
	if limit := m.width * m.height * utf8.UTFMax; len(text) > limit {
		text = text[len(text)-limit:]
		for len(text) > 0 && !utf8.RuneStart(text[0]) {
			text = text[1:]
		}
	}
	return m.wrap(text)
}

// L’aperçu et tea.Println doivent couper le texte aux mêmes endroits.
// Sinon le retour automatique du terminal peut laisser la fin de l’aperçu visible.
func (m *tui) wrap(text string) string {
	lines := strings.Split(text, "\n")
	style := lipgloss.NewStyle().Width(m.width)
	for i, line := range lines {
		if strings.ContainsRune(line, '\t') || lipgloss.Width(line) > m.width {
			lines[i] = style.Render(line)
		}
	}
	return strings.Join(lines, "\n")
}

type palette struct {
	salmon, green, gray, red lipgloss.Style
}

func newPalette(color bool) palette {
	if !color {
		return palette{}
	}
	return palette{
		salmon: lipgloss.NewStyle().Foreground(lipgloss.Color("#FA8072")),
		green:  lipgloss.NewStyle().Foreground(lipgloss.Color("#69B578")),
		gray:   lipgloss.NewStyle().Foreground(lipgloss.Color("#909090")),
		red:    lipgloss.NewStyle().Foreground(lipgloss.Color("#E05A5A")),
	}
}
