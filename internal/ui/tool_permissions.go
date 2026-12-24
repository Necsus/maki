package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

const maxToolApprovals = 64

type toolApproval struct {
	id    uint64
	scope agent.ToolScope
}

// Les accords appartiennent à cette TUI et à son destinataire actif.
type toolApprovals struct {
	entries []toolApproval
	lastID  uint64
}

func (a *toolApprovals) covers(scope agent.ToolScope) bool {
	return slices.ContainsFunc(a.entries, func(entry toolApproval) bool { return entry.scope == scope })
}

func (a *toolApprovals) remember(scope agent.ToolScope) {
	a.lastID++
	a.entries = append(a.entries, toolApproval{id: a.lastID, scope: scope})
}

func (m *tui) sessionApprovalRestriction(scope agent.ToolScope) string {
	if scope.Tool == "" {
		return "Only this call can be approved."
	}
	if len(m.toolApprovals.entries) == maxToolApprovals {
		return "Session approval limit reached. Revoke an approval with /permissions."
	}
	return ""
}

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

func toolScopeArguments(s agent.ToolScope) string {
	args := toolScopeTarget(s)
	if s.OldText != "" {
		args += " · old_text=" + strconv.QuoteToASCII(s.OldText) + " · new_text=" + strconv.QuoteToASCII(s.NewText)
	}
	if s.Operation != "" {
		args += " · content=" + strconv.QuoteToASCII(s.NewText)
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

func (m *tui) managePermissions(words []string) string {
	const help = "Usage: /permissions · /permissions revoke ID"
	switch {
	case len(words) == 1:
		if len(m.toolApprovals.entries) == 0 {
			return "No session approvals.\n\n" + help
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Recipient: %s\nLaunch directory: %s\n", m.session.destination(), m.dir)
		for _, entry := range m.toolApprovals.entries {
			fmt.Fprintf(&b, "\n#%d  %s  %s", entry.id, entry.scope.Tool, toolScopeArguments(entry.scope))
		}
		return b.String() + "\n\n" + help
	case len(words) == 3 && words[1] == "revoke":
		id, err := strconv.ParseUint(words[2], 10, 64)
		if err != nil || id == 0 {
			return help
		}
		entries := m.toolApprovals.entries
		if i := slices.IndexFunc(entries, func(entry toolApproval) bool { return entry.id == id }); i >= 0 {
			m.toolApprovals.entries = slices.Delete(entries, i, i+1)
			return fmt.Sprintf("Approval #%d revoked. Context retained.", id)
		}
		return fmt.Sprintf("No session approval #%d.", id)
	default:
		return help
	}
}
