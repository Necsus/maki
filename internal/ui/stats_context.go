package ui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

type promptSizes struct {
	instructions, tools, messages int
}

// structuredPromptSizes mesure agent.Prompt avant toute sérialisation propre
// à un protocole. Les octets des messages ne couvrent que leurs champs textuels.
func structuredPromptSizes(conversation *agent.Conversation, tools []agent.ToolDefinition) promptSizes {
	prompt := conversation.NextPrompt(tools)
	sizes := promptSizes{instructions: len(prompt.Instructions)}
	if len(prompt.Tools) > 0 {
		if raw, err := json.Marshal(prompt.Tools); err == nil {
			sizes.tools = len(raw)
		}
	}
	for _, message := range prompt.Messages {
		if message.Batch == nil {
			sizes.messages += len(message.Content)
			continue
		}
		for _, exchange := range message.Batch.Exchanges {
			sizes.messages += len(exchange.Call.Name) + len(exchange.Call.Arguments) + len(exchange.Output)
		}
	}
	return sizes
}

type statsSnapshot struct {
	turns    sessionStats
	usage    usageTotal
	estimate *agent.Estimate
	prompt   promptSizes
	cache    cacheHistory
}

func (m *tui) statsSnapshot() statsSnapshot {
	tools := m.session.offeredTools().Definitions(m.agent)
	snapshot := statsSnapshot{
		turns:  m.stats,
		usage:  m.usage,
		prompt: structuredPromptSizes(m.conversation, tools),
		cache:  m.cache,
	}
	if e := m.conversation.Estimate; e != nil {
		cloned := &agent.Estimate{}
		if e.Occupied != nil {
			v := *e.Occupied
			cloned.Occupied = &v
		}
		if e.Window != nil {
			v := *e.Window
			cloned.Window = &v
		}
		snapshot.estimate = cloned
	}
	return snapshot
}

func (s statsSnapshot) detail() string {
	return s.detailWidth(0)
}

func (s statsSnapshot) detailWidth(width int) string {
	var b strings.Builder
	b.WriteString("Stats · Esc to return\n")
	b.WriteString("\nContext and session\n")
	writeContextSession(&b, s)
	writeCacheDetail(&b, s.cache, width)
	writeTurnsDetail(&b, s.turns)
	return b.String()
}

func writeContextSession(b *strings.Builder, s statsSnapshot) {
	occupied, window := "—", "—"
	usage, remaining := "—", "Estimated remaining: —"
	if e := s.estimate; e != nil {
		if e.Occupied != nil {
			occupied = fmt.Sprintf("%d tokens", *e.Occupied)
		}
		if e.Window != nil {
			window = fmt.Sprintf("%d", *e.Window)
		}
		usage = rate(e.Occupied, e.Window)
		if e.Occupied != nil && e.Window != nil {
			rest := *e.Window - *e.Occupied
			if rest < 0 {
				remaining = fmt.Sprintf("Estimated overflow: %d", -rest)
			} else {
				remaining = fmt.Sprintf("Estimated remaining: %d", rest)
			}
		}
	}
	fmt.Fprintf(b, "Current occupancy: %s · Window: %s · Usage: %s · %s\n", occupied, window, usage, remaining)
	peak := "—"
	if s.turns.peakOccupied != nil {
		peak = fmt.Sprintf("%d tokens", *s.turns.peakOccupied)
	}
	fmt.Fprintf(b, "Peak occupancy: %s\n", peak)

	var inference usageCounts
	if last := lastInference(s.turns.success); last != nil {
		inference = normalizeUsage(last.Usage)
	}
	b.WriteString("\nLast inference\n")
	fmt.Fprintf(b, "  Input: %s   Output: %s\n", count(inference.input), count(inference.output))
	fmt.Fprintf(b, "  Cache read: %s   Cache write: %s   Uncached input: %s\n",
		count(inference.cacheRead), count(inference.cacheWrite), count(inference.uncached))
	fmt.Fprintf(b, "  Cache rate: %s\n", cacheRateText(inference.cacheRate))

	fmt.Fprintf(b, "\nSession total · Inferences: %d\n", s.usage.inferences)
	fmt.Fprintf(b, "  Input: %s   Output: %s\n", s.usage.input.text(), s.usage.output.text())
	fmt.Fprintf(b, "  Cache read: %s   Cache write: %s   Uncached input: %s\n",
		s.usage.cacheRead.text(), s.usage.cacheWrite.text(), s.usage.uncached.text())
	if missing := s.usage.missingLine(); missing != "" {
		fmt.Fprintf(b, "  %s\n", missing)
	}

	b.WriteString("\nStructured prompt bytes (agent.Prompt, before protocol encoding)\n")
	fmt.Fprintf(b, "  Instructions: %d bytes   Tools: %d bytes   Messages: %d bytes\n",
		s.prompt.instructions, s.prompt.tools, s.prompt.messages)
}

func cacheRateText(rate *float64) string {
	if rate == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *rate)
}
