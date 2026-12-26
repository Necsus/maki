package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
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
	if m.harness == harnessAntigravity {
		return m.antigravityWelcome(logo, margin, column, label)
	}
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
	if m.mode == agent.ToolModeYOLO {
		lines = append(lines, m.welcomeRow(column, "Mode", "YOLO (shell and paths outside launch directory auto-approved; .agentignore enforced for file tools)", s.gray, s.red))
	}
	if notice := instructionNotice(m.conversation.Files); notice != "" {
		lines = append(lines, m.welcomeRow(column, "AGENTS.md", notice, s.gray, s.yellow))
	}
	lines = append(lines, "")
	for _, command := range localCommands {
		lines = append(lines, m.welcomeRow(column, command.name, m.description(command), s.command, s.gray))
	}
	return strings.Join(lines, "\n")
}

func (m *tui) antigravityWelcome(logo, margin string, column int, label string) string {
	s := m.styles
	lines := []string{margin + s.salmon.paint(logo), ""}
	if lipgloss.Width(logo)+2+lipgloss.Width(label) <= m.width {
		lines[0] += "  " + label
	} else {
		lines = append(lines, m.welcomeRow(column, "Version", m.versionLabel(s.green), s.gray, ""))
	}
	plan := "Google AI Pro"
	model := ""
	mode := "Default (sandbox)"
	if m.acp != nil {
		info := m.acp.Info()
		if info.TierName != "" {
			plan = statusText(info.TierName)
		}
		model = antigravityModelLabel(info)
	}
	lines = append(lines,
		m.welcomeRow(column, "Harness", "Antigravity (agy acp)", s.gray, s.green),
		m.welcomeRow(column, "Plan", plan, s.gray, s.green),
	)
	if model != "" {
		lines = append(lines, m.welcomeRow(column, "Model", model, s.gray, s.green))
	}
	lines = append(lines,
		m.welcomeRow(column, "Mode", mode, s.gray, s.gray),
		m.welcomeRow(column, "Isolation", "Separate conversation and input recall; shared working directory", s.gray, s.gray),
		"",
	)
	for _, command := range antigravityCommands {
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
