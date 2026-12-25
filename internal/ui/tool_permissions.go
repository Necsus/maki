package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func toolScopeTarget(s agent.ToolScope) string {
	args := "path=" + strconv.QuoteToASCII(s.Path)
	if s.Pattern != "" {
		args += " · pattern=" + strconv.QuoteToASCII(s.Pattern)
	}
	if s.Operation != "" {
		args += " · operation " + writeOperation(s.Operation, s.NewText)
	}
	if s.Start != 0 {
		args += fmt.Sprintf(" · start_line=%d · line_count=%d", s.Start, s.Count)
	}
	return args
}

func permissionsCommand(text string) []string {
	words := strings.Fields(text)
	if len(words) > 0 && words[0] == "/permissions" {
		return words
	}
	return nil
}

func (m *tui) managePermissions([]string) string {
	if m.mode == agent.ToolModeYOLO {
		return fmt.Sprintf(`Mode: YOLO (use /mode to switch back to Normal)
Recipient: %s
Launch directory: %s

Shell commands and file tool access outside the launch directory are allowed without confirmation.
.agentignore exclusions and .agentignore edits still require approval for file tools. The shell does not enforce .agentignore.`, m.session.destination(), m.dir)
	}
	return fmt.Sprintf(`Mode: Normal (use /mode to switch to YOLO)
Recipient: %s
Launch directory: %s

No session approvals. File tool exceptions and shell launches require approval for one call only.
Automatic: Maki returns the launch directory without starting a shell for exactly "pwd" (bash or powershell) or "Get-Location" (powershell only).`, m.session.destination(), m.dir)
}
