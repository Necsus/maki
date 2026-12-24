package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func (p palette) contextHeading(block contextBlock) (string, tint) {
	switch block.role {
	case "system":
		return "SYSTEM · " + strings.TrimSuffix(block.title, ":"), p.salmon
	case "tools":
		return "TOOLS · " + strings.TrimSuffix(block.title, ":"), p.salmon
	case "user":
		return "USER", p.blue
	case "assistant":
		return "ASSISTANT", p.green
	case "call":
		return "TOOL CALL · " + block.tool + " (" + block.id + ")", p.command
	case "result":
		return "TOOL RESULT · " + block.tool + " (" + block.id + ")", p.yellow
	default:
		return block.title, p.gray
	}
}

func (p palette) contextView(blocks []contextBlock, width int) string {
	var b strings.Builder
	for i, block := range blocks {
		if i > 0 {
			b.WriteString("\n\n")
		}
		title, color := p.contextHeading(block)
		if title == "" {
			b.WriteString(color.paint(ansi.Hardwrap(ansi.Wordwrap(block.body, width, ""), width, true)))
			continue
		}
		b.WriteString(color.paint(ansi.Hardwrap(title, width, true)))
		prefix := ""
		if width >= 4 {
			prefix = color.paint("│") + " "
		}
		// Poser la barre après le repli : même une ligne isolée par le défilement garde son origine.
		space := width - ansi.StringWidth(prefix)
		body := strings.ReplaceAll(block.body, "\t", "    ")
		if block.role != "call" && block.role != "result" {
			body = ansi.Wordwrap(body, space, "")
		}
		for line := range strings.SplitSeq(ansi.Hardwrap(body, space, true), "\n") {
			b.WriteByte('\n')
			b.WriteString(prefix)
			b.WriteString(line)
		}
	}
	return b.String()
}
