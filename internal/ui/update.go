package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/update"
	"github.com/necsus/maki/internal/version"
)

type updatePanel struct {
	client    *update.Client
	available update.Release
	installed string
	open      bool
	restart   bool
	status    string
	choice    int
	sequence  int
	cancel    context.CancelFunc
	steps     chan updateResult
}

type updateResult struct {
	sequence  int
	automatic bool
	release   update.Release
	progress  string
	err       error
}

func (u *updatePanel) stop() {
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	if u.steps != nil {
		// Never exit midway through replacement, even on external TUI shutdown.
		for range u.steps {
		}
		u.steps = nil
	}
	u.sequence++
}

func (m *tui) checkUpdate(automatic bool) tea.Cmd {
	u := &m.updates
	u.stop()
	if !automatic {
		u.open, u.choice = true, 0
		if u.installed != "" {
			return nil
		}
		u.status = "Checking for updates…"
	}
	ctx, cancel := context.WithCancel(m.ctx)
	u.cancel = cancel
	seq := u.sequence
	return func() tea.Msg {
		defer cancel()
		r, err := u.client.Check(ctx, automatic)
		return updateResult{sequence: seq, automatic: automatic, release: r, err: err}
	}
}

func (m *tui) receiveUpdate(result updateResult) tea.Cmd {
	u := &m.updates
	if result.sequence != u.sequence || m.quitting {
		return nil
	}
	if result.progress != "" {
		u.status = result.progress
		return nextUpdate(u.steps)
	}
	installing := u.steps != nil
	u.stop()
	if result.err != nil {
		if !result.automatic {
			u.status = statusText(result.err.Error())
		}
		return nil
	}
	u.status = ""
	switch {
	case installing:
		u.choice = 0
		u.installed = u.available.Tag
		u.available = update.Release{}
	case !version.Stable(u.client.Current):
		u.status = "Development build · Latest stable: " + result.release.Tag
	case version.Newer(result.release.Tag, u.client.Current):
		u.available = result.release
	default:
		u.available = update.Release{}
		u.status = "Maki is up to date."
	}
	m.reflow()
	return nil
}

func nextUpdate(steps <-chan updateResult) tea.Cmd {
	return func() tea.Msg { return <-steps }
}

func (m *tui) installUpdate() tea.Cmd {
	u := &m.updates
	ctx, cancel := context.WithCancel(m.ctx)
	u.cancel = cancel
	u.status = "Preparing update…"
	steps := make(chan updateResult)
	u.steps = steps
	seq, tag := u.sequence, u.available.Tag
	go func() {
		defer close(steps)
		defer cancel()
		err := u.client.Install(ctx, tag, func(step string) {
			select {
			case steps <- updateResult{sequence: seq, progress: step}:
			case <-ctx.Done():
			}
		})
		select {
		case steps <- updateResult{sequence: seq, err: err}:
		case <-m.ctx.Done():
		}
	}()
	return nextUpdate(steps)
}

func (m *tui) updateKey(key tea.KeyType) tea.Cmd {
	u := &m.updates
	if u.steps != nil {
		if key == tea.KeyEsc || key == tea.KeyCtrlC {
			u.cancel()
		}
		return nil
	}
	switch key {
	case tea.KeyEsc, tea.KeyCtrlC:
		// Return to the conversation without changing it.
	case tea.KeyUp, tea.KeyDown:
		if u.status == "" {
			u.choice = 1 - u.choice
		}
		return nil
	case tea.KeyEnter:
		if u.cancel != nil || m.height < 6 || m.width < 24 {
			return nil
		}
		if u.status == "" && u.available.Tag != "" && u.choice == 0 {
			return m.installUpdate()
		}
		if u.installed != "" && u.choice == 1 {
			u.restart, m.quitting = true, true
			return tea.Quit
		}
	default:
		return nil
	}
	u.stop()
	u.open = false
	return nil
}

func (m *tui) versionLabel(color tint) string {
	u := &m.updates
	label := color.paint(u.client.Current)
	if u.installed != "" {
		return label + m.styles.salmon.paint(" · restart")
	}
	if u.available.Tag != "" {
		return label + m.styles.salmon.paint("*")
	}
	return label
}

func (m *tui) updateDescription() string {
	u := &m.updates
	if u.installed != "" {
		return "Restart for " + u.installed
	}
	if u.available.Tag != "" {
		return "Update Maki to " + u.available.Tag
	}
	return "Check for updates"
}

func (m *tui) updateView() string {
	u := &m.updates
	frame := lipgloss.NewStyle().Width(m.width).Height(m.height).MaxWidth(m.width).MaxHeight(m.height)
	if m.height < 6 || m.width < 24 {
		return frame.Render("Resize · Esc Back")
	}
	clip := lipgloss.NewStyle().MaxWidth(m.width).Render
	lines := []string{clip("Maki " + u.client.Current)}
	var choices []string
	switch {
	case u.status != "":
		lines = append(lines, lipgloss.NewStyle().Width(m.width).MaxHeight(m.height-2).Render(u.status))
	case u.installed != "":
		lines = append(lines, clip("Installed: "+u.installed))
		if len(m.conversation.Messages) != 0 {
			lines = append(lines, "Restart loses context!")
		}
		choices = []string{"Continue session", "Restart Maki"}
	default:
		lines[0] = clip(lines[0] + " → " + u.available.Tag)
		lines = append(lines, clip(u.available.URL()))
		// Bound work per redraw independently of the size of the release notes.
		body := u.available.Notes
		notes := strings.TrimSpace(terminalSafe(body[:min(len(body), 4096)]))
		if notes != "" {
			lines = append(lines, lipgloss.NewStyle().Width(m.width).MaxHeight(m.height-5).Render(notes))
		}
		choices = []string{"Install update", "Later"}
	}
	for i, label := range choices {
		if u.choice == i {
			lines = append(lines, m.styles.command.paint("❯ "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	hint := "Esc Back"
	if len(choices) > 0 {
		hint = "Esc Back   ↑↓ Choose   Enter Select"
	} else if u.cancel != nil {
		hint = "Esc Cancel"
	}
	lines = append(lines, m.styles.gray.paint(clip(hint)))
	return frame.Render(strings.Join(lines, "\n"))
}
