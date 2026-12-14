package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const welcomeLogo = ` ███╗   ███╗ █████╗ ██╗  ██╗██╗
 ████╗ ████║██╔══██╗██║ ██╔╝██║
 ██╔████╔██║███████║█████╔╝ ██║
 ██║╚██╔╝██║██╔══██║██╔═██╗ ██║
 ██║ ╚═╝ ██║██║  ██║██║  ██╗██║
 ╚═╝     ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝`

func (m *tui) welcome() string {
	s := m.styles
	lines := []string{
		m.welcomeRow("Provider", m.session.providerLabel(), s.gray, s.green),
		m.welcomeRow("Model", statusText(m.session.Model), s.gray, s.green),
	}
	if m.session.Provider == "openai" {
		lines = append(lines, m.welcomeRow("Profile", statusText(m.session.Profile), s.gray, s.green))
	}
	lines = append(lines, "")
	if m.conversation != nil {
		lines = append(lines,
			m.welcomeRow("/context", "Inspect conversation context", s.command, s.gray),
			m.welcomeRow("/clear", "Reset conversation context", s.command, s.gray),
		)
	}
	lines = append(lines, m.welcomeRow("/quit", "Exit Maki", s.command, s.gray))

	logo := welcomeLogo
	margin := ""
	height := lipgloss.Height(logo)
	if m.width < lipgloss.Width(logo) || m.viewport.Height < height {
		logo = "Maki"
	} else if m.viewport.Height > height {
		margin = "\n"
	}
	return margin + s.salmon.paint(logo) + "\n\n" + strings.Join(lines, "\n")
}

func (m *tui) welcomeRow(label, value string, left, right tint) string {
	const column = 13
	if m.width < 2*column {
		style := lipgloss.NewStyle().Width(m.width)
		return left.paint(style.Render(label)) + "\n" + right.paint(style.Render(value))
	}
	key := lipgloss.NewStyle().Width(column).Render(" " + label)
	text := lipgloss.NewStyle().Width(m.width - column).Render(value)
	return lipgloss.JoinHorizontal(lipgloss.Top, left.paint(key), right.paint(text))
}
