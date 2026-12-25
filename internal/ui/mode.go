package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

type modePicker struct {
	cursor int
}

type modeOption struct {
	mode        agent.ToolMode
	name        string
	description string
}

var modeOptions = [...]modeOption{
	{agent.ToolModeNormal, "Normal", "Ask before shell launches and paths outside the launch directory"},
	{agent.ToolModeYOLO, "YOLO", "Auto-approve shell launches and paths outside the launch directory (.agentignore enforced for file tools)"},
}

func modeIndex(mode agent.ToolMode) int {
	if mode == agent.ToolModeYOLO {
		return 1
	}
	return 0
}

func modeCommand(text string) []string {
	words := strings.Fields(text)
	if len(words) > 0 && words[0] == "/mode" {
		return words
	}
	return nil
}

func (m *tui) handleModeCommand(words []string) {
	if len(words) == 1 {
		m.modePicker = &modePicker{cursor: modeIndex(m.mode)}
		return
	}
	if len(words) == 2 {
		switch {
		case strings.EqualFold(words[1], "normal"):
			m.setMode(agent.ToolModeNormal)
			return
		case strings.EqualFold(words[1], "yolo"):
			m.setMode(agent.ToolModeYOLO)
			return
		}
	}
	m.inspect("Approval mode · Esc to return\n\nUsage: /mode · /mode normal · /mode yolo")
}

func (m *tui) setMode(next agent.ToolMode) {
	changed := next != m.mode
	m.mode = next
	m.modePicker = nil
	m.inspection = ""
	if !changed {
		m.reflow()
		return
	}
	if next == agent.ToolModeYOLO {
		m.addLocalNotice("Mode switched to YOLO. Shell commands and paths outside the launch directory run without approval. .agentignore rules remain enforced for file tools (not for the shell). Resets to Normal on restart.")
		return
	}
	m.addLocalNotice("Mode switched to Normal. Shell launches and paths outside the launch directory require approval.")
}

func (m *tui) modeView() (string, bool) {
	height := max(1, m.height-3)
	width := m.width - 2*m.inset()
	const hint = "↑↓ Choose   Enter Confirm   Esc Cancel"
	if width >= lipgloss.Width(hint) {
		panel := m.modePanel(width, hint)
		if lipgloss.Height(panel) <= height && lipgloss.Width(panel) <= m.width {
			return panel, true
		}
	}
	return lipgloss.NewStyle().Width(m.width).MaxHeight(height).Render("Enlarge the window or press Esc to cancel."), false
}

func (m *tui) modePanel(width int, hint string) string {
	var b strings.Builder
	p := m.styles
	indent := strings.Repeat(" ", m.inset())
	prefix := "\n" + indent
	b.WriteString(indent)
	b.WriteString(p.salmon.paint("Approval mode"))
	b.WriteString(p.gray.paint("  ·  Current: "))
	if m.mode == agent.ToolModeYOLO {
		b.WriteString(p.red.paint("YOLO"))
	} else {
		b.WriteString("Normal")
	}
	b.WriteByte('\n')
	for i, option := range modeOptions {
		label := option.name
		if option.mode == m.mode {
			label += " (current)"
		}
		line := "  " + label + " — " + option.description
		color := tint("")
		if i == m.modePicker.cursor {
			line = "❯ " + label + " — " + option.description
			color = p.command
			if option.mode == agent.ToolModeYOLO {
				color = p.red
			}
		}
		wrapped := ansi.Hardwrap(ansi.Wordwrap(line, width, ""), width, true)
		for part := range strings.SplitSeq(wrapped, "\n") {
			b.WriteString(prefix)
			b.WriteString(color.paint(part))
		}
	}
	b.WriteByte('\n')
	warning := "YOLO lets the model run shell commands with your privileges (network and files outside the project, without .agentignore enforcement for the shell) and access paths outside the launch directory without confirmation. Use an isolated environment without secrets. Mode resets to Normal on restart."
	wrapped := ansi.Hardwrap(ansi.Wordwrap(warning, width, ""), width, true)
	for part := range strings.SplitSeq(wrapped, "\n") {
		b.WriteString(prefix)
		b.WriteString(p.gray.paint(part))
	}
	b.WriteByte('\n')
	b.WriteString(prefix)
	b.WriteString(p.gray.paint(hint))
	return b.String()
}

func (m *tui) modeKey(key tea.KeyMsg) {
	if key.Paste || m.modePicker == nil {
		return
	}
	switch key.Type {
	case tea.KeyEsc:
		m.modePicker = nil
	case tea.KeyUp:
		m.modePicker.cursor = max(0, m.modePicker.cursor-1)
	case tea.KeyDown:
		m.modePicker.cursor = min(len(modeOptions)-1, m.modePicker.cursor+1)
	case tea.KeyEnter:
		chosen := modeOptions[m.modePicker.cursor].mode
		if chosen == agent.ToolModeYOLO {
			if _, visible := m.modeView(); !visible {
				return
			}
		}
		m.setMode(chosen)
	}
}
