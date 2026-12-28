package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

func (m *tui) selectionHeight() int {
	if m.height < 8 {
		return m.height
	}
	return m.height - 2 - min(6, m.height/3)
}

func (m *tui) screenWithPanel(panel string) string {
	if m.height < 8 {
		return panel
	}
	// Keep the conversation’s original scroll position when the editor returns.
	transcript := m.viewport
	transcript.Height = m.height - lipgloss.Height(panel) - 2
	if m.viewport.AtBottom() && (m.agent != nil || m.harness == harnessAntigravity) && m.inspection == "" {
		transcript.GotoBottom()
	} else {
		transcript.SetYOffset(m.viewport.YOffset)
	}
	status := ""
	if m.agent != nil || m.harness == harnessAntigravity {
		status = m.header()
	}
	divider := m.styles.rule.paint(strings.Repeat("━", m.width))
	return transcript.View() + "\n" + status + "\n" + divider + "\n" + panel
}

func (m *tui) selectionView() string {
	s := m.selection
	if s.deviceNotice != "" {
		return m.deviceNoticeView()
	}
	switch s.step {
	case restoreModel:
		label := (SessionInfo{Provider: s.provider}).providerLabel()
		return m.renderSelection([]string{"Checking " + label + " · " + statusText(m.lastChoice.Model)}, nil, "Esc Cancel   Ctrl+C Quit")
	case confirmLogout:
		if s.task == nil {
			return m.logoutPromptView()
		}
		return m.renderSelection([]string{"Signing out of " + m.logoutLabel() + "…"}, nil, "Ctrl+C Quit")
	case providerHelp:
		url := providerHelpURL(providerChoices[s.cursor])
		return m.renderProviderMessage("Documentation\n" + url)
	case providerActionError:
		return m.renderProviderMessage(m.logoutLabel() + " sign-out")
	case enterKey:
		return m.keyEntryView()
	case directModel:
		return m.renderSelection([]string{"Checking GitHub Copilot · " + statusText(s.chosen)}, nil, "Esc Cancel   Ctrl+C Quit")
	}
	label := (SessionInfo{Provider: s.provider}).providerLabel()
	header := []string{"Select a model · " + label}
	hint := "↑↓ Navigate   Enter Select   Esc Cancel"
	var choices []string
	switch {
	case s.step == selectProvider:
		header[0] = "Select a provider"
		choices = providerChoices
		name := providerChoices[s.cursor]
		if (name == "openai" || name == "copilot") && !m.providerAvailable(name) {
			hint = "↑↓ Navigate   Enter Check access   Esc Cancel"
		}
		if m.canLogout(name) {
			hint += "   Ctrl+D Sign out"
		}
	case s.task != nil:
		header = append(header, "Loading models…")
		if s.provider == "openai" {
			header = append(header, "Continue in your browser if prompted by ChatGPT.")
		}
		hint = "Esc Cancel   Ctrl+C Quit"
	case s.catalog == nil || len(s.catalog.models) == 0:
		if s.problem == "" {
			header = append(header, "No models available.")
		}
		hint = "Enter Retry   Esc Cancel"
	default:
		header = append(header, "Search: "+s.filter)
		if len(s.matches) == 0 {
			header = append(header, "No matching models.")
		}
		choices = s.matches
	}
	if s.problem != "" {
		// Réserver les raccourcis et, si possible, le modèle surligné.
		rows := m.selectionHeight() - 1
		if len(choices) > 0 {
			rows--
		} else if m.width < lipgloss.Width(hint) {
			hint = "Enter Esc"
		}
		header = m.selectionErrorHeader(header, rows)
	}
	if m.width < lipgloss.Width(hint) && len(choices) > 0 {
		hint = "↑↓ Enter Esc"
	}
	return m.renderSelection(header, choices, hint)
}

func (m *tui) keyEntryView() string {
	s := m.selection
	header := []string{"API key · " + (SessionInfo{Provider: s.provider}).providerLabel()}
	header = append(header, "File: "+statusText(settingsDisplayPath()))
	masked := strings.Repeat("•", min(utf8.RuneCountInString(s.keyInput), 32))
	header = append(header, "API key: "+masked)
	hint := "Enter Validate   Esc Cancel"
	if s.task != nil {
		header = append(header, "Checking key…")
		hint = "Esc Cancel   Ctrl+C Quit"
	}
	if s.problem != "" {
		rows := m.selectionHeight() - 1
		header = m.selectionErrorHeader(header, rows)
	}
	if m.width < lipgloss.Width(hint) {
		hint = "Enter Esc"
	}
	return m.renderSelection(header, nil, hint)
}

func (m *tui) selectionErrorHeader(header []string, rows int) []string {
	if rows <= 0 {
		return nil
	}
	header = header[:min(len(header), rows-1)]
	available := rows - len(header)
	text := lipgloss.NewStyle().Width(m.width).Render("Error: " + m.selection.problem)
	lines := strings.Split(text, "\n")
	if len(lines) > available {
		// La cause d'une erreur réseau figure généralement à la fin.
		lines = lines[len(lines)-available:]
		if available > 1 {
			lines[0] = "Error: …"
		}
	}
	return append(header, lines...)
}

func (m *tui) renderSelection(header, choices []string, hint string) string {
	s := m.selection
	height := m.selectionHeight()
	clip := lipgloss.NewStyle().MaxWidth(m.width).Render
	if len(choices) == 0 {
		lines := append(header, hint)
		lines = lines[:min(len(lines), height)]
		for i := range lines {
			lines[i] = clip(lines[i])
		}
		return strings.Join(lines, "\n")
	}

	rows := max(1, height-len(header)-1)
	start := max(0, s.cursor-rows+1)
	var lines []string
	for _, line := range header[:min(len(header), height-1)] {
		lines = append(lines, clip(line))
	}
	for i := start; i < min(len(choices), start+rows); i++ {
		line := clip(m.selectionRow(choices[i], i == s.cursor))
		if i == s.cursor {
			line = m.styles.command.paint(line)
		}
		lines = append(lines, line)
	}
	if len(lines) < height {
		lines = append(lines, m.styles.gray.paint(clip(hint)))
	}
	return strings.Join(lines, "\n")
}

func (m *tui) renderProviderMessage(title string) string {
	style := lipgloss.NewStyle().Width(m.width)
	message := title
	if m.selection.problem != "" {
		message += "\n" + m.selection.problem + "\nEsc Back"
	}
	lines := strings.Split(style.Render(message), "\n")
	return strings.Join(lines[:min(len(lines), m.selectionHeight())], "\n")
}

func (m *tui) deviceNoticeView() string {
	message := lipgloss.NewStyle().Width(m.width).Render(m.selection.deviceNotice)
	if lipgloss.Height(message)+1 > m.selectionHeight() {
		return m.renderSelection([]string{"Resize or Esc"}, nil, "")
	}
	return m.renderSelection(strings.Split(message, "\n"), nil, "Esc Cancel   Ctrl+C Quit")
}

func (m *tui) logoutLabel() string {
	if providerChoices[m.selection.cursor] == "copilot" {
		return "GitHub Copilot"
	}
	return "ChatGPT"
}

func (m *tui) logoutPrompt() string {
	prompt := "Sign out of " + m.logoutLabel() + "?"
	if providerChoices[m.selection.cursor] == "openai" {
		prompt += "\nProfile: " + statusText(m.session.Profile)
	} else {
		prompt += "\nOnly the local session is removed."
	}
	return lipgloss.NewStyle().Width(m.width).Render(prompt)
}

func (m *tui) logoutPromptFits() bool {
	return m.width >= 12 && lipgloss.Height(m.logoutPrompt())+2 <= m.selectionHeight()
}

func (m *tui) logoutPromptView() string {
	clip := lipgloss.NewStyle().MaxWidth(m.width).Render
	if !m.logoutPromptFits() {
		return clip("Resize or Esc")
	}
	option := func(label string, focused bool) string {
		if focused {
			return m.styles.command.paint("❯ " + label)
		}
		return "  " + label
	}
	prompt := m.logoutPrompt()
	view := prompt + "\n" + option("Cancel", !m.selection.logoutFocused) + "\n" + option("Sign out", m.selection.logoutFocused)
	if lipgloss.Height(view) < m.selectionHeight() {
		view += "\n" + m.styles.gray.paint(clip("↑↓ Choose   Enter Select   Esc Cancel"))
	}
	return view
}

func (m *tui) selectionRow(id string, highlighted bool) string {
	prefix := "  "
	if highlighted {
		prefix = "❯ "
	}
	if m.selection.step == selectProvider {
		label := (SessionInfo{Provider: id}).providerLabel()
		if m.providerAvailable(id) {
			label += " " + m.styles.green.paint("✓")
		}
		return prefix + label
	}
	name := prefix + statusText(id)
	if m.selection.provider == m.session.Provider && id == m.session.Model {
		const badge = "  ✓ Current"
		if space := m.width - lipgloss.Width(badge); space > lipgloss.Width(prefix) {
			return lipgloss.NewStyle().MaxWidth(space).Render(name) + badge
		}
		return prefix + "✓ " + statusText(id)
	}
	return name
}
