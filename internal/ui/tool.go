package ui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

func (t *turn) observeTool(event agent.ToolExecution) {
	t.tool = &event
	select {
	case t.fragments <- fragmentMsg{turn: t, tool: &event}:
	case <-t.ctx.Done():
		t.toolUnposted = true
	}
}

type traceLine struct {
	margin, label, detail string
	color, background     tint
}

func (l traceLine) write(b *strings.Builder, prefix string, width int) {
	l.writeRows(b, prefix, width, nil)
}

func (l traceLine) writeRows(b *strings.Builder, prefix string, width int, rows *textRows) {
	remaining := len(l.label)
	margin, before := len(l.margin), "\n"
	// Replier sans perdre d’espaces dans un argument et réappliquer la
	// couleur par ligne : le viewport peut commencer au milieu du nom.
	for line := range strings.SplitSeq(ansi.Hardwrap(l.margin+l.label+l.detail, width, true), "\n") {
		if rows != nil {
			n := min(margin, len(line))
			rows.add(ansi.StringWidth(prefix)+ansi.StringWidth(line[:n]), line[n:], before)
			margin -= n
			before = ""
		}
		b.WriteString(prefix)
		if l.background != "" {
			padding := strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))
			b.WriteString(l.background.paint(line + padding))
			continue
		}
		n := min(remaining, len(line))
		if n > 0 {
			b.WriteString(l.color.paint(line[:n]))
			remaining -= n
		}
		b.WriteString(line[n:])
	}
}

func shellPromptLabel(name string) string {
	switch name {
	case "bash":
		return "$"
	case "powershell":
		return "PS>"
	default:
		return visibleRaw(name)
	}
}

func (p palette) executionTrace(event agent.ToolExecution) []traceLine {
	var line traceLine
	label := shellPromptLabel(event.Name)
	switch {
	case event.Refused:
		line = p.skippedCall(event.Name, event.ReceivedArguments)
	case event.Err != nil || event.CommandFailed:
		line = traceLine{label: "× " + label, detail: traceArguments(event), color: p.red}
	default:
		line = traceLine{label: "✓ " + label, detail: traceArguments(event), color: p.green}
	}
	lines := []traceLine{line}
	if event.Err != nil {
		lines = append(lines, traceReason(event.Err.Error()))
	}
	if event.Output != "" {
		for part := range strings.SplitSeq(safeToolOutput(event.Output), "\n") {
			lines = append(lines, traceLine{margin: "    ", detail: part, color: p.gray})
		}
	}
	if event.Mutation != nil {
		if event.Mutation.Preview == "" {
			lines = append(lines, traceReason("No changes."))
		} else {
			for part := range strings.SplitSeq(event.Mutation.Preview, "\n") {
				line := traceLine{margin: "    ", detail: part}
				switch {
				case strings.HasPrefix(part, "- "):
					line.background = p.removed
				case strings.HasPrefix(part, "+ "):
					line.background = p.added
				}
				lines = append(lines, line)
			}
		}
	}
	return lines
}

func (p palette) progressTrace(progress agent.ToolProgress) []traceLine {
	lines := []traceLine{{label: "… " + shellPromptLabel(progress.Name), detail: " " + formatCommandLabel(progress.Command), color: p.gray}}
	if progress.Output != "" {
		for part := range strings.SplitSeq(safeToolOutput(progress.Output), "\n") {
			lines = append(lines, traceLine{margin: "    ", detail: part, color: p.gray})
		}
	}
	return lines
}

func safeToolOutput(s string) string {
	return terminalSafe(ansi.Strip(s))
}

func formatCommandLabel(command string) string {
	clean := safeToolOutput(command)
	runes := []rune(clean)
	if len(runes) > 120 {
		clean = string(runes[:120]) + "…"
		return strconv.QuoteToASCII(clean)
	}
	if strings.ContainsAny(clean, "\n\t") {
		return strconv.QuoteToASCII(clean)
	}
	return clean
}

func traceArguments(event agent.ToolExecution) string {
	args := event.Arguments
	if command, ok := args["command"].(string); agent.IsShellTool(event.Name) && ok {
		label := " " + formatCommandLabel(command)
		if event.ShellDirect {
			return label + " · automatic (no shell started)"
		}
		if timeout, ok := args["timeout"].(int); ok {
			label += fmt.Sprintf(" · timeout %ds", timeout)
		}
		return label
	}
	if path, ok := args["path"].(string); ok {
		quoted := strconv.QuoteToASCII(path)
		if path == "" || quoted != `"`+path+`"` || strings.ContainsRune(path, ' ') {
			path = quoted
		}
		if start, ok := args["start_line"].(int); event.Name == "read" && ok && len(args) == 3 {
			if count, ok := args["line_count"].(int); ok {
				unit := "lines"
				if count == 1 {
					unit = "line"
				}
				return fmt.Sprintf("  %s · start %d · limit %d %s", path, start, count, unit)
			}
		}
		if event.Name == "write" {
			operation, _ := args["operation"].(string)
			content, _ := args["content"].(string)
			return "  " + path + " · " + writeOperation(operation, content)
		}
		if event.Name == "edit" || event.Name == "ls" && len(args) == 1 {
			return "  " + path
		}
	}
	var parts []string
	for _, key := range slices.Sorted(maps.Keys(args)) {
		value := args[key]
		if s, ok := value.(string); ok {
			value = strconv.QuoteToASCII(s)
		}
		parts = append(parts, fmt.Sprintf("%s=%v", key, value))
	}
	if len(parts) == 0 {
		return ""
	}
	return "  " + strings.Join(parts, " · ")
}

func writeOperation(operation, content string) string {
	if content == "" {
		return strconv.QuoteToASCII(operation) + " · empty content (0 bytes)"
	}
	unit := "bytes"
	if len(content) == 1 {
		unit = "byte"
	}
	return fmt.Sprintf("%s · %d %s", strconv.QuoteToASCII(operation), len(content), unit)
}

func (p palette) skippedCall(name, received string) traceLine {
	if name == "" || strings.ContainsFunc(name, unicode.IsSpace) {
		name = strconv.QuoteToASCII(name)
	}
	if received == "" || strings.TrimSpace(received) != received {
		received = strconv.QuoteToASCII(received)
	}
	return traceLine{label: "– " + visibleRaw(name), detail: "  " + visibleRaw(received), color: p.gray}
}

func visibleRaw(s string) string {
	if strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' }) {
		return strconv.QuoteToASCII(s)
	}
	return s
}

func traceReason(reason string) traceLine {
	if strings.ContainsFunc(reason, func(r rune) bool { return !unicode.IsPrint(r) }) {
		reason = strconv.QuoteToASCII(reason)
	}
	return traceLine{margin: "  └─ ", detail: reason}
}

func (p palette) skippedTrace(requests *agent.ToolRequests, reason string) []traceLine {
	var lines []traceLine
	for _, call := range requests.Calls {
		lines = append(lines, p.skippedCall(call.Name, call.Arguments))
		if call.Problem != "" {
			lines = append(lines, traceReason(call.Problem))
		}
	}
	if reason != "" {
		lines = append(lines, traceReason(reason))
	}
	if len(requests.Calls) > 1 || requests.Overflow {
		lines = append(lines, traceReason("Batch not executed."))
	}
	if requests.Overflow {
		lines = append(lines, traceReason(fmt.Sprintf("Limit: %d calls per inference. Additional requests are not shown.", agent.MaxToolCallsPerInference)))
	}
	if requests.Cause != nil {
		lines = append(lines, traceReason("Stream not confirmed."))
		if errors.Is(requests, agent.ErrContextWindowExceeded) {
			lines = append(lines, traceReason(agent.ErrContextWindowExceeded.Error()))
		}
	}
	return lines
}

func (s SessionInfo) toolMode(fullscreen bool) string {
	if s.debug {
		return "debug mode"
	}
	if !fullscreen {
		return "text mode"
	}
	return ""
}

func (s SessionInfo) offeredTools() *agent.ToolSelection {
	if s.toolMode(true) != "" {
		return nil
	}
	return s.Tools
}

func (s *SessionInfo) toolsCommand(a *agent.Agent, text string, fullscreen bool) string {
	words := strings.Fields(text)
	if len(words) == 0 || words[0] != "/tools" {
		return ""
	}
	const help = "Usage: /tools · /tools enable NAME · /tools disable NAME"
	if len(words) == 1 {
		statuses := s.Tools.Status(a, s.toolMode(fullscreen))
		if len(statuses) == 0 {
			return "No built-in tools."
		}
		return strings.Join(statuses, "\n") + "\n\n" + help
	}
	if len(words) != 3 || (words[1] != "enable" && words[1] != "disable") {
		return help
	}
	selection, err := s.Tools.SetEnabled(words[2], words[1] == "enable")
	if err != nil {
		return terminalSafe(err.Error())
	}
	s.Tools = selection
	return strings.Join(s.Tools.Status(a, s.toolMode(fullscreen)), "\n")
}

func toolNotice(requests *agent.ToolRequests) string {
	var b strings.Builder
	b.WriteString("Tool not executed.")
	if len(requests.Calls) > 1 || requests.Overflow {
		b.WriteString(" Multiple calls.")
	}
	if requests.Overflow {
		b.WriteString(" Additional requests are not shown.")
	}
	if requests.Cause != nil {
		b.WriteString(" Stream not confirmed.")
	}
	// Citer chaque valeur sur une seule ligne, y compris les contrôles Unicode.
	for _, call := range requests.Calls {
		fmt.Fprintf(&b, "\nName: %s\nArguments: %s", strconv.QuoteToASCII(call.Name), strconv.QuoteToASCII(call.Arguments))
		if problem := call.Problem; problem != "" {
			fmt.Fprintf(&b, "\nReason: %s.", problem)
		}
	}
	return b.String()
}
