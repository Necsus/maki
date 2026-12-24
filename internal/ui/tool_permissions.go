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
	return fmt.Sprintf("Recipient: %s\nLaunch directory: %s\n\nNo session approvals. File tool exceptions are approved for one call only.", m.session.destination(), m.dir)
}
