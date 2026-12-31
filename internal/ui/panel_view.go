package ui

import "strings"

// plainPanelView rend un panneau textuel sans blocs de contexte et associe
// chaque ligne affichée à son texte source pour la sélection.
func (p palette) plainPanelView(text string, width int) (string, textRows) {
	if width < 1 {
		width = 1
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	var rows textRows
	for _, line := range lines {
		displayed := strings.ReplaceAll(line, "\t", displayedTab)
		pieces := wrapPanelText(displayed, width)
		for _, piece := range pieces {
			out = append(out, p.command.paint(piece))
		}
		rows.wrapped(line, strings.Join(pieces, "\n"), 0, contextWrap)
	}
	return strings.Join(out, "\n"), rows
}
