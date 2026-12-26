package ui

import (
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func yoloCommand(text string) []string {
	words := strings.Fields(text)
	if len(words) > 0 && words[0] == "/yolo" {
		return words
	}
	return nil
}

func (m *tui) handleYoloCommand(words []string) {
	if len(words) != 1 {
		m.inspect("Approval mode · Esc to return\n\nUsage: /yolo")
		return
	}
	if m.mode == agent.ToolModeYOLO {
		m.setMode(agent.ToolModeNormal)
		return
	}
	m.setMode(agent.ToolModeYOLO)
}

func (m *tui) setMode(next agent.ToolMode) {
	changed := next != m.mode
	m.mode = next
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
