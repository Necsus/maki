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

const instructionWarning = "Active instructions go to every selected model and may appear in -debug traces."

func instructionNotice(files agent.InstructionFiles) string {
	if files == (agent.InstructionFiles{}) || files.Global.Status == "not found" && files.Local.Status == "not found" {
		return ""
	}
	text := "Global: " + files.Global.Status + " · Project: " + files.Local.Status + ". See /context."
	if files.Active() {
		text += " " + instructionWarning
	}
	return text
}

// Une chaîne vide laisse la saisie suivre le chemin normal d’inférence.
func contextCommand(c *agent.Conversation, text string, tools []agent.ToolDefinition) string {
	if c == nil {
		return ""
	}
	switch strings.TrimSpace(text) {
	case "/clear":
		files := c.Files
		*c = *agent.NewConversation()
		c.Files = files
		return "Context cleared. This session is not recorded; nothing can be resumed from disk."
	case "/context":
		return contextText(contextBlocks(c, tools))
	default:
		return ""
	}
}

// Les rôles viennent de la conversation, jamais des lignes du contenu inspecté.
type contextBlock struct {
	role, title, body string
	tool, id          string
}

func contextBlocks(c *agent.Conversation, tools []agent.ToolDefinition) []contextBlock {
	return contextBlocksWithUsage(c, tools, true)
}

// contextContentBlocks ne retient que le contenu du prochain envoi, sans mesure.
func contextContentBlocks(c *agent.Conversation, tools []agent.ToolDefinition) []contextBlock {
	return contextBlocksWithUsage(c, tools, false)
}

func contextBlocksWithUsage(c *agent.Conversation, tools []agent.ToolDefinition, includeUsage bool) []contextBlock {
	var blocks []contextBlock
	if includeUsage && len(c.Messages) > 0 {
		var usage strings.Builder
		writeContextUsage(&usage, c)
		blocks = append(blocks, contextBlock{body: usage.String()})
	}
	blocks = append(blocks, contextBlock{role: "system", title: "Maki instructions:", body: agent.SystemInstructions})
	if c.Files != (agent.InstructionFiles{}) {
		for _, source := range []struct {
			label string
			file  agent.InstructionFile
		}{
			{"Global · ~/.maki/AGENTS.md", c.Files.Global},
			{"Project · ./AGENTS.md", c.Files.Local},
		} {
			blocks = append(blocks, contextBlock{role: "system", title: source.label + " · " + source.file.Status, body: terminalSafe(source.file.Text)})
		}
		if c.Files.Active() {
			blocks = append(blocks, contextBlock{body: instructionWarning})
		}
	}
	if len(tools) > 0 {
		title := "Tools available on the next request:"
		if len(tools) == 1 {
			title = "Tool available on the next request:"
		}
		defs := make([]string, len(tools))
		for i, tool := range tools {
			defs[i] = toolDefinitionText(tool)
		}
		blocks = append(blocks, contextBlock{role: "tools", title: title, body: strings.Join(defs, "\n\n")})
	}
	if len(c.Messages) == 0 {
		return append(blocks, contextBlock{body: "No messages in memory."})
	}
	blocks = append(blocks, contextBlock{body: "Messages before the next question:"})
	for _, msg := range c.Messages {
		if msg.Batch == nil {
			blocks = append(blocks, contextBlock{role: msg.Role, title: msg.Role + ":", body: terminalSafe(msg.Content)})
			continue
		}
		if n := len(msg.Batch.Exchanges); n > 1 {
			blocks = append(blocks, contextBlock{body: fmt.Sprintf("Batch of %d calls (one inference)", n)})
		}
		for _, e := range msg.Batch.Exchanges {
			name, id := strconv.QuoteToASCII(e.Call.Name), strconv.QuoteToASCII(e.Call.CallID)
			blocks = append(blocks,
				contextBlock{role: "call", tool: name, id: id, body: strconv.QuoteToASCII(e.Call.Arguments)},
				contextBlock{role: "result", tool: name, id: id, body: terminalSafe(e.Output)})
		}
	}
	return blocks
}

func contextText(blocks []contextBlock) string {
	var b strings.Builder
	for i, block := range blocks {
		if i > 0 {
			b.WriteString("\n\n")
		}
		switch block.role {
		case "call":
			fmt.Fprintf(&b, "Call %s (%s):\n", block.tool, block.id)
		case "result":
			fmt.Fprintf(&b, "Result (%s):", block.id)
			for line := range strings.SplitSeq(block.body, "\n") {
				b.WriteString("\n│ ")
				b.WriteString(line)
			}
			continue
		default:
			if block.title != "" {
				b.WriteString(block.title)
				b.WriteByte('\n')
			}
		}
		b.WriteString(block.body)
	}
	return b.String()
}

func toolDefinitionText(tool agent.ToolDefinition) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s", tool.Name, terminalSafe(tool.Description))
	if len(tool.Parameters) == 0 {
		return b.String() + "\nNo parameters."
	}
	b.WriteString("\nParameters (no other keys accepted):")
	for _, name := range slices.Sorted(maps.Keys(tool.Parameters)) {
		p := tool.Parameters[name]
		fmt.Fprintf(&b, "\n  %s: %s", name, p.Type)
		if p.DefaultInt != nil {
			fmt.Fprintf(&b, ", optional (default: %d)", *p.DefaultInt)
		} else {
			b.WriteString(", required")
		}
		if p.Minimum != nil {
			fmt.Fprintf(&b, ", min %d", *p.Minimum)
		}
		if p.Maximum != nil {
			fmt.Fprintf(&b, ", max %d", *p.Maximum)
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
		b.WriteString("Estimated context: — (waiting for a turn using the summarized context)")
		return
	}
	unfinished := c.Messages[len(c.Messages)-1].Batch != nil
	if unfinished {
		b.WriteString("Last turn: write status retained, final response unconfirmed (tokens)\n")
	} else {
		b.WriteString("Last successful turn (tokens)\n")
	}
	for i, before := range c.UsageBeforeTools {
		fmt.Fprintf(b, "Inference %d (request for %s)\n", i+1, toolUsageLabel(before))
		writeUsage(b, before.Usage)
		b.WriteByte('\n')
	}
	if unfinished {
		return
	}
	fmt.Fprintf(b, "Inference %d", len(c.UsageBeforeTools)+1)
	if n := len(c.UsageBeforeTools); n > 0 {
		fmt.Fprintf(b, " (after %s)", toolUsageLabel(c.UsageBeforeTools[n-1]))
	}
	b.WriteByte('\n')
	writeUsage(b, c.Usage)
	b.WriteString(estimateDetails(c.Estimate))
}

func toolUsageLabel(u agent.ToolUsage) string {
	if u.Calls > 1 {
		return fmt.Sprintf("batch of %d calls", u.Calls)
	}
	return u.Name
}

func writeUsage(b *strings.Builder, u agent.Usage) {
	uncached := "—"
	if u.Input != nil && u.Cached != nil {
		uncached = strconv.Itoa(*u.Input - *u.Cached)
	}
	fmt.Fprintf(b, "Input: %s   Output: %s\n", count(u.Input), count(u.Output))
	fmt.Fprintf(b, "Cached: %s   Cache rate: %s   Uncached: %s\n", count(u.Cached), rate(u.Cached, u.Input), uncached)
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
		return "Estimated context: — (previous model's counts)"
	}
	rest := "Estimated remaining: —"
	if e.Occupied != nil && e.Window != nil {
		remaining := *e.Window - *e.Occupied
		if remaining < 0 {
			rest = fmt.Sprintf("Estimated overflow: %d", -remaining)
		} else {
			rest = fmt.Sprintf("Estimated remaining: %d", remaining)
		}
	}
	return fmt.Sprintf("Estimated context: %s   Window: %s   Usage: %s\n%s\nInput + output of the last inference, excluding the next question. Tokenization may change.",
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
	return fmt.Sprintf("Cache %s  Context %s", rate(c.Usage.Cached, c.Usage.Input), occupancy)
}
