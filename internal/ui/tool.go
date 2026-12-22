package ui

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func (t *turn) observeTool(event agent.ToolExecution) {
	select {
	case t.fragments <- fragmentMsg{turn: t, tool: &event}:
	case <-t.ctx.Done():
	}
}

func toolTrace(event agent.ToolExecution) string {
	status := "exécuté"
	if !event.Succeeded {
		status = "échec"
	}
	var args []string
	for _, key := range slices.Sorted(maps.Keys(event.Arguments)) {
		value := event.Arguments[key]
		if s, ok := value.(string); ok {
			value = strconv.QuoteToASCII(s)
		}
		args = append(args, fmt.Sprintf("%s=%v", key, value))
	}
	return fmt.Sprintf("Outil · %s(%s) · %s", event.Name, strings.Join(args, ", "), status)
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
