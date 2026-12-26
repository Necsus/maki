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

func (p palette) contextView(blocks []contextBlock, width int) (string, textRows) {
	var b strings.Builder
	var rows textRows
	for i, block := range blocks {
		if i > 0 {
			b.WriteString("\n\n")
			rows.blank()
		}
		title, color := p.contextHeading(block)
		if title == "" {
			wrapped := ansi.Hardwrap(ansi.Wordwrap(block.body, width, ""), width, true)
			rows.wrapped(block.body, wrapped, 0, contextWrap)
			b.WriteString(color.paint(wrapped))
			continue
		}
		heading := ansi.Hardwrap(title, width, true)
		rows.wrapped(title, heading, 0, hardWrap)
		b.WriteString(color.paint(heading))
		prefix := ""
		if width >= 4 {
			prefix = color.paint("│") + " "
		}
		// Poser la barre après le repli : même une ligne isolée par le défilement garde son origine.
		inset := ansi.StringWidth(prefix)
		space := width - inset
		body := strings.ReplaceAll(block.body, "\t", displayedTab)
		mode := hardWrap
		if block.role != "call" && block.role != "result" {
			body = ansi.Wordwrap(body, space, "")
			mode = contextWrap
		}
		wrapped := ansi.Hardwrap(body, space, true)
		rows.wrapped(block.body, wrapped, inset, mode)
		for line := range strings.SplitSeq(wrapped, "\n") {
			b.WriteByte('\n')
			b.WriteString(prefix)
			b.WriteString(line)
		}
	}
	return b.String(), rows
}
