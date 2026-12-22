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
	logo := welcomeLogo
	margin := ""
	height := lipgloss.Height(logo)
	if m.width < lipgloss.Width(logo) || m.viewport.Height < height {
		logo = "Maki"
	} else if m.viewport.Height > height {
		margin = "\n"
	}
	column := lipgloss.Width(" Provider") + 2
	for _, command := range localCommands {
		column = max(column, lipgloss.Width(" "+command.name)+2)
	}
	label := m.versionLabel(s.gray)
	lines := []string{margin + s.salmon.paint(logo), ""}
	if lipgloss.Width(logo)+2+lipgloss.Width(label) <= m.width {
		lines[0] += "  " + label
	} else {
		lines = append(lines, m.welcomeRow(column, "Version", m.versionLabel(s.green), s.gray, ""))
	}
	lines = append(lines,
		m.welcomeRow(column, "Provider", m.session.providerLabel(), s.gray, s.green),
		m.welcomeRow(column, "Model", statusText(m.session.Model), s.gray, s.green),
	)
	if m.session.Provider == "openai" {
		lines = append(lines, m.welcomeRow(column, "Profile", statusText(m.session.Profile), s.gray, s.green))
	}
	lines = append(lines, "")
	for _, command := range localCommands {
		lines = append(lines, m.welcomeRow(column, command.name, m.description(command), s.command, s.gray))
	}
	return strings.Join(lines, "\n")
}

func (m *tui) welcomeRow(column int, label, value string, left, right tint) string {
	if m.width < 2*column {
		style := lipgloss.NewStyle().Width(m.width)
		return left.paint(style.Render(label)) + "\n" + right.paint(style.Render(value))
	}
	key := lipgloss.NewStyle().Width(column).Render(" " + label)
	text := lipgloss.NewStyle().Width(m.width - column).Render(value)
	return lipgloss.JoinHorizontal(lipgloss.Top, left.paint(key), right.paint(text))
}
