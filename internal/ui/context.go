package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func initialContext(provider string, interactive bool) *agent.Conversation {
	if provider == "openai" && interactive {
		return &agent.Conversation{}
	}
	return nil
}

// Une chaîne vide laisse la saisie suivre le chemin normal d’inférence.
func contextCommand(c *agent.Conversation, text string) string {
	if c == nil {
		return ""
	}
	switch strings.TrimSpace(text) {
	case "/clear":
		*c = agent.Conversation{}
		return "Contexte réinitialisé."
	case "/context":
		if len(c.Messages) == 0 {
			return "Contexte vide."
		}
		var b strings.Builder
		u := c.Usage
		fmt.Fprintf(&b, "Dernière inférence (tokens)\nEntrée : %s   Sortie : %s   Cache : %s   Taux : %s\n\nMessages avant la prochaine question :",
			count(u.Input), count(u.Output), count(u.Cached), cacheRate(u))
		for _, msg := range c.Messages {
			fmt.Fprintf(&b, "\n\n%s :\n%s", msg.Role, terminalSafe(msg.Content))
		}
		return b.String()
	default:
		return ""
	}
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

func cacheRate(u agent.Usage) string {
	if u.Input == nil || *u.Input == 0 || u.Cached == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(*u.Cached)/float64(*u.Input))
}

func indicators(u agent.Usage) string {
	return fmt.Sprintf("↑ %s  ↓ %s  ◈ %s  %s", shortCount(u.Input), shortCount(u.Output), shortCount(u.Cached), cacheRate(u))
}
