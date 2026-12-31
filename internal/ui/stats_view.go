package ui

import "strings"

// statsView rend le bilan de detail() selon la palette. Le texte brut reste
// celui de detail(), utilisé par les tests et les vues locales.
func (p palette) statsView(detail string, width int) string {
	view, _ := p.statsPanelView(detail, width)
	return view
}

// statsPanelView rend /stats et associe chaque ligne affichée au texte de
// detail() pour que la sélection copie le texte source, sans les barres ni
// les coupures dues à la largeur du panneau.
func (p palette) statsPanelView(detail string, width int) (string, textRows) {
	if width < 1 {
		width = 1
	}
	var out []string
	var rows textRows
	add := func(text string, color tint) {
		pieces := wrapPanelText(text, width)
		for _, piece := range pieces {
			out = append(out, color.paint(piece))
		}
		rows.wrapped(text, strings.Join(pieces, "\n"), 0, contextWrap)
	}
	addBody := func(body string, render func(string) string) {
		pieces := wrapPanelText(body, width-2)
		for _, piece := range pieces {
			out = append(out, render(piece))
		}
		rows.wrapped(body, strings.Join(pieces, "\n"), 2, contextWrap)
	}
	section := ""
	for _, line := range strings.Split(detail, "\n") {
		switch {
		case line == "":
			out = append(out, "")
			rows.wrapped("", "", 0, contextWrap)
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
			rows = append(rows, textRow{})
			add(line, p.command)
		case line == "No turn recorded since startup." || line == "No successful turn since startup.":
			section = ""
			add(line, p.gray)
		case strings.HasPrefix(line, "Inference "):
			section = "usage"
			pieces := wrapPanelText(line, width)
			for _, piece := range pieces {
				styled := strings.Replace(piece, "confirmed", p.green.paint("confirmed"), 1)
				styled = strings.Replace(styled, "incomplete", p.yellow.paint("incomplete"), 1)
				styled = strings.ReplaceAll(styled, "—", p.gray.paint("—"))
				out = append(out, styled)
			}
			rows.wrapped(line, strings.Join(pieces, "\n"), 0, contextWrap)
		case strings.HasPrefix(line, "  "):
			body := strings.TrimPrefix(line, "  ")
			if section == "tool" {
				prefix := p.command.paint("│") + " "
				color := p.toolFieldTint(body)
				addBody(body, func(piece string) string { return prefix + color.paint(piece) })
				continue
			}
			if strings.HasPrefix(body, "Cells: first 4 hex") {
				section = "cacheGrid"
			}
			if section == "cacheGrid" {
				if body == "Provider cache counters (per inference)" {
					section = ""
				} else {
					addBody(body, func(piece string) string { return "  " + p.cacheGridLine(piece) })
					continue
				}
			}
			addBody(body, func(piece string) string { return "  " + p.gray.paint(piece) })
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
	return strings.Join(out, "\n"), rows
}

// cacheGridLine colore les empreintes de la grille : vert sans divergence,
// rouge sur une cellule marquée `!`. Le reste de la ligne reste gris.
func (p palette) cacheGridLine(line string) string {
	var b strings.Builder
	last := 0
	for i := 0; i < len(line); {
		if !isCacheFingerprint(line, i) {
			i++
			continue
		}
		end := i + 4
		cellEnd := end
		if cellEnd < len(line) && line[cellEnd] == ' ' {
			j := cellEnd + 1
			for j < len(line) && line[j] >= '0' && line[j] <= '9' {
				j++
			}
			if j > cellEnd+1 && j < len(line) && line[j] == 'B' {
				cellEnd = j + 1
			}
		}
		divergent := cellEnd < len(line) && line[cellEnd] == '!'
		if divergent {
			cellEnd++
		}
		b.WriteString(p.gray.paint(line[last:i]))
		color := p.green
		if divergent {
			color = p.red
		}
		if color == "" {
			color = p.gray
		}
		b.WriteString(color.paint(line[i:end]))
		if divergent {
			if end < cellEnd-1 {
				b.WriteString(p.gray.paint(line[end : cellEnd-1]))
			}
			if p.red != "" {
				b.WriteString(p.red.paint("!"))
			} else {
				b.WriteString(p.gray.paint("!"))
			}
		} else if end < cellEnd {
			b.WriteString(p.gray.paint(line[end:cellEnd]))
		}
		last = cellEnd
		i = cellEnd
	}
	b.WriteString(p.gray.paint(line[last:]))
	return b.String()
}

func isCacheFingerprint(line string, i int) bool {
	if i > 0 && line[i-1] != ' ' {
		return false
	}
	if i+4 > len(line) {
		return false
	}
	for _, c := range []byte(line[i : i+4]) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	if i+4 == len(line) {
		return true
	}
	return line[i+4] == ' ' || line[i+4] == '!'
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
