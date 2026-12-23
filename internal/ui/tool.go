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
	label, detail string
	color         tint
}

func (l traceLine) write(b *strings.Builder, prefix string, width int) {
	remaining := len(l.label)
	// Replier sans perdre d’espaces dans un argument et réappliquer la
	// couleur par ligne : le viewport peut commencer au milieu du nom.
	for line := range strings.SplitSeq(ansi.Hardwrap(l.label+l.detail, width, true), "\n") {
		n := min(remaining, len(line))
		b.WriteString(prefix)
		if n > 0 {
			b.WriteString(l.color.paint(line[:n]))
			remaining -= n
		}
		b.WriteString(line[n:])
	}
}

func (p palette) executionTrace(event agent.ToolExecution) []traceLine {
	var line traceLine
	switch {
	case event.Refused:
		line = p.skippedCall(event.Name, event.ReceivedArguments)
	case event.Err != nil:
		line = traceLine{"× " + event.Name, traceArguments(event), p.red}
	default:
		line = traceLine{"✓ " + event.Name, traceArguments(event), p.green}
	}
	lines := []traceLine{line}
	if event.ApprovalReused {
		lines = append(lines, traceReason("Accord de session réutilisé."))
	}
	if event.Err != nil {
		lines = append(lines, traceReason(event.Err.Error()))
	}
	if event.Mutation != nil {
		if event.Mutation.Preview == "" {
			lines = append(lines, traceReason("Aucun changement."))
		} else {
			for part := range strings.SplitSeq(event.Mutation.Preview, "\n") {
				lines = append(lines, traceLine{detail: "    " + part})
			}
		}
	}
	return lines
}

func traceArguments(event agent.ToolExecution) string {
	args := event.Arguments
	if path, ok := args["path"].(string); ok {
		quoted := strconv.QuoteToASCII(path)
		if path == "" || quoted != `"`+path+`"` || strings.ContainsRune(path, ' ') {
			path = quoted
		}
		if start, ok := args["start_line"].(int); event.Name == "read" && ok && len(args) == 3 {
			if count, ok := args["line_count"].(int); ok {
				unit := "lignes"
				if count == 1 {
					unit = "ligne"
				}
				return fmt.Sprintf("  %s · départ %d · limite %d %s", path, start, count, unit)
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
		return strconv.QuoteToASCII(operation) + " · contenu vide (0 octet)"
	}
	unit := "octets"
	if len(content) == 1 {
		unit = "octet"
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
	return traceLine{"– " + visibleRaw(name), "  " + visibleRaw(received), p.gray}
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
	return traceLine{detail: "  └─ " + reason}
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
		lines = append(lines, traceReason("Lot non exécuté."))
	}
	if requests.Overflow {
		lines = append(lines, traceReason(fmt.Sprintf("Limite : %d appels par inférence. Les demandes suivantes ne sont pas affichées.", agent.MaxToolCallsPerInference)))
	}
	if requests.Cause != nil {
		lines = append(lines, traceReason("Flux non confirmé."))
		if errors.Is(requests, agent.ErrContextWindowExceeded) {
			lines = append(lines, traceReason(agent.ErrContextWindowExceeded.Error()))
		}
	}
	return lines
}

func (s SessionInfo) toolMode(fullscreen bool) string {
	if s.debug {
		return "mode -debug"
	}
	if !fullscreen {
		return "mode texte"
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
	const help = "Utilisation : /tools · /tools enable NOM · /tools disable NOM"
	if len(words) == 1 {
		statuses := s.Tools.Status(a, s.toolMode(fullscreen))
		if len(statuses) == 0 {
			return "Aucun outil natif."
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
	b.WriteString("Outil non exécuté.")
	if len(requests.Calls) > 1 || requests.Overflow {
		b.WriteString(" Appels multiples.")
	}
	if requests.Overflow {
		b.WriteString(" Les demandes suivantes ne sont pas affichées.")
	}
	if requests.Cause != nil {
		b.WriteString(" Flux non confirmé.")
	}
	// Citer chaque valeur sur une seule ligne, y compris les contrôles Unicode.
	for _, call := range requests.Calls {
		fmt.Fprintf(&b, "\nNom : %s\nArguments : %s", strconv.QuoteToASCII(call.Name), strconv.QuoteToASCII(call.Arguments))
		if problem := call.Problem; problem != "" {
			fmt.Fprintf(&b, "\nMotif : %s.", problem)
		}
	}
	return b.String()
}
