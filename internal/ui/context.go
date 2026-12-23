package ui

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func initialContext(interactive bool) *agent.Conversation {
	if interactive {
		return agent.NewConversation()
	}
	return nil
}

// Une chaîne vide laisse la saisie suivre le chemin normal d’inférence.
func contextCommand(c *agent.Conversation, text string, tools []agent.ToolDefinition) string {
	if c == nil {
		return ""
	}
	switch strings.TrimSpace(text) {
	case "/clear":
		*c = *agent.NewConversation()
		return "Contexte réinitialisé."
	case "/context":
		var b strings.Builder
		if len(c.Messages) > 0 {
			writeContextUsage(&b, c)
			b.WriteString("\n\n")
		}
		b.WriteString("Instructions de Maki :\n" + agent.SystemInstructions)
		if len(tools) == 1 {
			b.WriteString("\n\nOutil proposé au prochain envoi :")
		} else if len(tools) > 1 {
			b.WriteString("\n\nOutils proposés au prochain envoi :")
		}
		for i, tool := range tools {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteByte('\n')
			b.WriteString(toolDefinitionText(tool))
		}
		if len(c.Messages) == 0 {
			b.WriteString("\n\nAucun échange en mémoire.")
			return b.String()
		}
		b.WriteString("\n\nÉchanges avant la prochaine question :")
		for _, msg := range c.Messages {
			if msg.Batch != nil {
				writeToolBatch(&b, msg.Batch)
			} else {
				fmt.Fprintf(&b, "\n\n%s :\n%s", msg.Role, terminalSafe(msg.Content))
			}
		}
		return b.String()
	default:
		return ""
	}
}

func writeToolBatch(b *strings.Builder, batch *agent.ToolBatch) {
	if n := len(batch.Exchanges); n > 1 {
		fmt.Fprintf(b, "\n\nLot de %d appels (une inférence)", n)
	}
	for _, e := range batch.Exchanges {
		call := e.Call
		id := strconv.QuoteToASCII(call.CallID)
		fmt.Fprintf(b, "\n\nAppel %s (%s) :\n%s", strconv.QuoteToASCII(call.Name), id, strconv.QuoteToASCII(call.Arguments))
		fmt.Fprintf(b, "\n\nRésultat (%s) :", id)
		for line := range strings.SplitSeq(terminalSafe(e.Output), "\n") {
			b.WriteString("\n│ ")
			b.WriteString(line)
		}
	}
}

func toolDefinitionText(tool agent.ToolDefinition) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s : %s", tool.Name, terminalSafe(tool.Description))
	if len(tool.Parameters) == 0 {
		return b.String() + "\nAucun paramètre."
	}
	b.WriteString("\nParamètres (aucune autre clé acceptée) :")
	for _, name := range slices.Sorted(maps.Keys(tool.Parameters)) {
		p := tool.Parameters[name]
		fmt.Fprintf(&b, "\n  %s : %s", name, p.Type)
		if p.DefaultInt != nil {
			fmt.Fprintf(&b, ", facultatif (défaut : %d)", *p.DefaultInt)
		} else {
			b.WriteString(", obligatoire")
		}
		if p.Minimum != nil {
			fmt.Fprintf(&b, ", min. %d", *p.Minimum)
		}
		if p.Maximum != nil {
			fmt.Fprintf(&b, ", max. %d", *p.Maximum)
		}
		if p.Description != "" {
			b.WriteString(". ")
			b.WriteString(terminalSafe(p.Description))
		}
	}
	return b.String()
}

func writeContextUsage(b *strings.Builder, c *agent.Conversation) {
	if !c.CanCompact() {
		b.WriteString("Contexte estimé : — (en attente d’un tour sur le contexte résumé)")
		return
	}
	unfinished := c.Messages[len(c.Messages)-1].Batch != nil
	if unfinished {
		b.WriteString("Dernier tour : statut d’écriture conservé, réponse finale non confirmée (tokens)\n")
	} else {
		b.WriteString("Dernier tour réussi (tokens)\n")
	}
	for i, before := range c.UsageBeforeTools {
		fmt.Fprintf(b, "Inférence %d (demande de %s)\n", i+1, toolUsageLabel(before))
		writeUsage(b, before.Usage)
		b.WriteByte('\n')
	}
	if unfinished {
		return
	}
	fmt.Fprintf(b, "Inférence %d", len(c.UsageBeforeTools)+1)
	if n := len(c.UsageBeforeTools); n > 0 {
		fmt.Fprintf(b, " (après %s)", toolUsageLabel(c.UsageBeforeTools[n-1]))
	}
	b.WriteByte('\n')
	writeUsage(b, c.Usage)
	b.WriteString(estimateDetails(c.Estimate))
}

func toolUsageLabel(u agent.ToolUsage) string {
	if u.Calls > 1 {
		return fmt.Sprintf("lot de %d appels", u.Calls)
	}
	if u.Name == "read" {
		return "lecture"
	}
	return u.Name
}

func writeUsage(b *strings.Builder, u agent.Usage) {
	uncached := "—"
	if u.Input != nil && u.Cached != nil {
		uncached = strconv.Itoa(*u.Input - *u.Cached)
	}
	fmt.Fprintf(b, "Entrée : %s   Sortie : %s\n", count(u.Input), count(u.Output))
	fmt.Fprintf(b, "Cache : %s   Taux de cache : %s   Hors cache : %s\n", count(u.Cached), rate(u.Cached, u.Input), uncached)
}

func count(n *int) string {
	if n == nil {
		return "—"
	}
	return strconv.Itoa(*n)
}

func shortCount(n *int) string {
	if n != nil && *n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(*n)/1000)
	}
	return count(n)
}

func rate(part, total *int) string {
	if part == nil || total == nil || *total <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(*part)/float64(*total))
}

func estimateDetails(e *agent.Estimate) string {
	if e == nil {
		return "Contexte estimé : — (compteurs du modèle précédent)"
	}
	rest := "Reste estimé : —"
	if e.Occupied != nil && e.Window != nil {
		remaining := *e.Window - *e.Occupied
		if remaining < 0 {
			rest = fmt.Sprintf("Dépassement estimé : %d", -remaining)
		} else {
			rest = fmt.Sprintf("Reste estimé : %d", remaining)
		}
	}
	return fmt.Sprintf("Contexte estimé : %s   Fenêtre : %s   Remplissage : %s\n%s\nEntrée + sortie de la dernière inférence, hors prochaine question. La tokenisation peut changer.",
		count(e.Occupied), count(e.Window), rate(e.Occupied, e.Window), rest)
}

func indicators(c *agent.Conversation) string {
	occupancy := "—"
	if e := c.Estimate; e != nil && e.Occupied != nil {
		occupancy = "≈" + shortCount(e.Occupied)
		if e.Window != nil {
			occupancy += " " + rate(e.Occupied, e.Window)
			if *e.Occupied > *e.Window {
				occupancy += " !"
			}
		}
	}
	return fmt.Sprintf("Cache %s  Contexte %s", rate(c.Usage.Cached, c.Usage.Input), occupancy)
}
