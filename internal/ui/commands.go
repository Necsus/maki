package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type localCommand struct{ name, description string }

var localCommands = [...]localCommand{
	{"/provider", "Choose a provider"},
	{"/model", "Choose a model"},
	{"/context", "Inspect conversation context"},
	{"/stats", "Inspect turn timings and tokens"},
	{"/tools", "Select tools and check availability"},
	{"/permissions", "Inspect tool approval policy"},
	{"/yolo", "Toggle YOLO auto-approval"},
	{"/harness", "Switch between Maki and Antigravity"},
	{"/clear", "Clear the conversation"},
	{"/compact", "Summarize conversation context"},
	{"/cost", "Inspect estimated session cost"},
	{"/session", "Inspect session recording"},
	{"/autocompact", "Toggle automatic context compaction"},
	{"/update", "Check for updates"},
	{"/quit", "Exit Maki"},
}

var antigravityCommands = [...]localCommand{
	{"/model", "Choose a model"},
	{"/harness", "Switch between Maki and Antigravity"},
	{"/quit", "Exit Maki"},
}

func (m *tui) activeCommands() []localCommand {
	if m.harness == harnessAntigravity {
		return antigravityCommands[:]
	}
	return localCommands[:]
}

func (m *tui) description(command localCommand) string {
	if command.name == "/update" {
		return m.updateDescription()
	}
	return command.description
}

type commandMenu struct {
	draft   string
	matches []localCommand
	cursor  int
}

func (m *tui) refreshCommandMenu() {
	draft := ""
	if m.editor.LineCount() == 1 {
		text := m.editor.Value()
		if strings.HasPrefix(text, "/") && !strings.ContainsAny(text, " \t") {
			draft = text
		}
	}
	menu := &m.commands
	if draft == menu.draft {
		return
	}
	menu.draft, menu.cursor = draft, 0
	menu.matches = menu.matches[:0]
	if draft != "" {
		for _, command := range m.activeCommands() {
			if strings.HasPrefix(command.name, draft) {
				menu.matches = append(menu.matches, command)
			}
		}
	}
}

func (m *tui) commandMenuSize() (rows int, hint bool) {
	// Keep the editor, status and at least one transcript line visible.
	space := max(0, m.height-m.editor.Height()-5)
	if space == 0 || len(m.commands.matches) == 0 {
		return 0, false
	}
	hint = space > 1
	if hint {
		space--
	}
	return min(space, len(m.commands.matches)), hint
}

func (m *tui) commandMenuKey(key tea.KeyType) bool {
	if rows, _ := m.commandMenuSize(); rows == 0 {
		return false
	}
	menu := &m.commands
	switch key {
	case tea.KeyUp:
		menu.cursor = max(0, menu.cursor-1)
	case tea.KeyDown:
		menu.cursor = min(len(menu.matches)-1, menu.cursor+1)
	case tea.KeyTab:
		name := menu.matches[menu.cursor].name
		m.editor.SetValue(name)
		m.commands = commandMenu{draft: name}
		m.layout(false)
	case tea.KeyEsc:
		menu.matches = nil
		m.layout(false)
	default:
		return false
	}
	return true
}

func (m *tui) commandMenuView() string {
	rows, hint := m.commandMenuSize()
	if rows == 0 {
		return ""
	}
	menu := &m.commands
	clip := lipgloss.NewStyle().MaxWidth(m.width).Render
	start := max(0, menu.cursor-rows+1)
	lines := make([]string, 0, rows+1)
	for i := start; i < min(len(menu.matches), start+rows); i++ {
		command := menu.matches[i]
		prefix := "  "
		if i == menu.cursor {
			prefix = "❯ "
		}
		line := clip(fmt.Sprintf("%s%-11s %s", prefix, command.name, m.description(command)))
		if i == menu.cursor {
			line = m.styles.command.paint(line)
		}
		lines = append(lines, line)
	}
	if hint {
		lines = append(lines, m.styles.gray.paint(clip("↑↓ Choose   Enter Run   Tab Complete   Esc Close")))
	}
	return strings.Join(lines, "\n")
}
