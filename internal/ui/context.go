package ui

import (
	"fmt"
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
func contextCommand(c *agent.Conversation, text string, tools []string) string {
	if c == nil {
		return ""
	}
	switch strings.TrimSpace(text) {
	case "/clear":
		*c = *agent.NewConversation()
		return "Contexte réinitialisé."
	case "/context":
		instructions := "Instructions de Maki :\n" + agent.SystemInstructions
		if len(tools) == 1 {
			instructions += "\n\nOutil proposé au prochain envoi :\n" + tools[0]
		} else if len(tools) > 1 {
			instructions += "\n\nOutils proposés au prochain envoi :\n" + strings.Join(tools, "\n\n")
		}
		if len(c.Messages) == 0 {
			return instructions + "\n\nAucun échange en mémoire."
		}
		var b strings.Builder
		writeContextUsage(&b, c)
		b.WriteString("\n\n")
		b.WriteString(instructions)
		b.WriteString("\n\nÉchanges avant la prochaine question :")
		for _, msg := range c.Messages {
			switch msg.Type {
			case "function_call":
				fmt.Fprintf(&b, "\n\nAppel %s (%s) :\n%s", strconv.QuoteToASCII(msg.Name), strconv.QuoteToASCII(msg.CallID), strconv.QuoteToASCII(msg.Arguments))
			case "function_call_output":
				fmt.Fprintf(&b, "\n\nRésultat (%s) :", strconv.QuoteToASCII(msg.CallID))
				for line := range strings.SplitSeq(terminalSafe(msg.Output), "\n") {
					b.WriteString("\n│ ")
					b.WriteString(line)
				}
			default:
				fmt.Fprintf(&b, "\n\n%s :\n%s", msg.Role, terminalSafe(msg.Content))
			}
		}
		return b.String()
	default:
		return ""
	}
}

func writeContextUsage(b *strings.Builder, c *agent.Conversation) {
	if !c.CanCompact() {
		b.WriteString("Contexte estimé : — (en attente d’un tour sur le contexte résumé)")
		return
	}
	b.WriteString("Dernier tour réussi (tokens)\n")
	if before := c.UsageBeforeTool; before != nil {
		label := before.Name
		if label == "read" {
			label = "lecture"
		}
		fmt.Fprintf(b, "Inférence 1 (demande de %s)\n", label)
		writeUsage(b, before.Usage)
		fmt.Fprintf(b, "\nInférence 2 (après %s)\n", label)
	} else {
		b.WriteString("Inférence 1\n")
	}
	writeUsage(b, c.Usage)
	b.WriteString(estimateDetails(c.Estimate))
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
