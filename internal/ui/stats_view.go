package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// statsView rend le bilan de detail() selon la palette. Le texte brut reste
// celui de detail(), utilisé par les tests et les vues locales.
func (p palette) statsView(detail string, width int) string {
	if width < 1 {
		width = 1
	}
	var out []string
	wrap := func(text string, space int) []string {
		wrapped := ansi.Wordwrap(text, max(1, space), "")
		wrapped = ansi.Hardwrap(wrapped, max(1, space), true)
		return strings.Split(wrapped, "\n")
	}
	add := func(text string, color tint) {
		for _, piece := range wrap(text, width) {
			out = append(out, color.paint(piece))
		}
	}
	section := ""
	for _, line := range strings.Split(detail, "\n") {
		switch {
		case line == "":
			out = append(out, "")
			section = ""
		case line == "Stats · Esc to return":
			section = ""
			add(line, p.command)
		case line == "Context and session", line == "Last inference",
			strings.HasPrefix(line, "Session total"), strings.HasPrefix(line, "Structured prompt bytes"),
			strings.HasPrefix(line, "Prefix and cache"), strings.HasPrefix(line, "Chain "),
			strings.TrimPrefix(line, "  ") == "Divergences":
			section = ""
			add(line, p.command)
		case strings.HasPrefix(line, "Current occupancy:"), strings.HasPrefix(line, "Peak occupancy:"):
			section = ""
			add(line, "")
		case line == "Last attempt":
			section = ""
			add(line, p.command)
		case line == "Last successful turn":
			section = ""
			out = append(out, p.rule.paint(strings.Repeat("─", width)))
			add(line, p.command)
		case line == "No turn recorded since startup." || line == "No successful turn since startup.":
			section = ""
			add(line, p.gray)
		case strings.HasPrefix(line, "Inference "):
			section = "usage"
			for _, piece := range wrap(line, width) {
				piece = strings.Replace(piece, "confirmed", p.green.paint("confirmed"), 1)
				piece = strings.Replace(piece, "incomplete", p.yellow.paint("incomplete"), 1)
				piece = strings.ReplaceAll(piece, "—", p.gray.paint("—"))
				out = append(out, piece)
			}
		case strings.HasPrefix(line, "  "):
			body := strings.TrimPrefix(line, "  ")
			if section == "tool" {
				prefix := p.command.paint("│") + " "
				color := p.toolFieldTint(body)
				for _, piece := range wrap(body, width-2) {
					out = append(out, prefix+color.paint(piece))
				}
				continue
			}
			for _, piece := range wrap(body, width-2) {
				out = append(out, "  "+p.gray.paint(piece))
			}
		case strings.HasPrefix(line, "Tool: "):
			section = "tool"
			add(line, p.command)
		case strings.HasPrefix(line, "Stop: "):
			section = ""
			add(line, p.stopTint(strings.TrimPrefix(line, "Stop: ")))
		case strings.HasPrefix(line, "Missing data"):
			section = ""
			add(line, p.yellow)
		case strings.HasPrefix(line, "Context after last inference:"):
			section = ""
			add(line, p.gray)
		default:
			section = ""
			add(line, "")
		}
	}
	return strings.Join(out, "\n")
}

func (p palette) toolFieldTint(line string) tint {
	label, value, ok := strings.Cut(line, ": ")
	if !ok {
		return ""
	}
	switch label {
	case "Rule":
		switch value {
		case "automatic", "approved once":
			return p.blue
		case "YOLO":
			return p.yellow
		case "refused":
			return p.red
		default:
			return p.gray
		}
	case "Approval wait":
		if strings.HasPrefix(value, "—") {
			return p.gray
		}
	case "Execution":
		if value == "none" {
			return p.gray
		}
		if strings.HasPrefix(value, "failed locally") {
			return p.red
		}
	case "Result":
		switch {
		case strings.HasPrefix(value, "sent "):
			return p.green
		case strings.HasPrefix(value, "delivery unconfirmed"):
			return p.yellow
		default:
			return p.red
		}
	}
	return ""
}

func (p palette) stopTint(reason string) tint {
	switch reason {
	case "final answer":
		return p.green
	case "interrupted":
		return p.yellow
	default:
		return p.red
	}
}
