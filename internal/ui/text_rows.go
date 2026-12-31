package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Une entrée par ligne du viewport, y compris les marges verticales. Seuls
// les séparateurs entre deux portions sélectionnées peuvent être restitués.
type textRows []textRow

type textRow struct {
	left, right int
	before      string
	tabs        []int // positions en octets dans le texte affiché, hors marge
}

func (rows *textRows) blank() {
	*rows = append(*rows, textRow{})
}

const displayedTab = "    " // largeur par défaut de Lip Gloss et de /context

// wrapPanelText replie une ligne de panneau sans couper les mots lorsque
// c’est possible. Le texte source reste distinct des lignes affichées.
func wrapPanelText(text string, width int) []string {
	width = max(1, width)
	wrapped := ansi.Wordwrap(text, width, "")
	wrapped = ansi.Hardwrap(wrapped, width, true)
	return strings.Split(wrapped, "\n")
}

func (rows *textRows) add(left int, text, before string) {
	row := textRow{left: left, before: before}
	if strings.ContainsRune(text, '\t') {
		for i, r := range text {
			if r == '\t' {
				row.tabs = append(row.tabs, i+len(row.tabs)*(len(displayedTab)-1))
			}
		}
		text = strings.ReplaceAll(text, "\t", displayedTab)
	}
	row.right = left + ansi.StringWidth(text)
	*rows = append(*rows, row)
}

type wrapMode int

const (
	contextWrap wrapMode = iota
	hardWrap             // conserve tous les espaces, même à la coupure
	questionWrap
	answerWrap
)

// Le moteur de repli peut remplacer des espaces par un retour visuel, ou
// couper un mot sans rien consommer. Avancer dans la source au même rythme
// que les lignes rendues, sans rechercher un mot plus loin dans le texte.
func (rows *textRows) wrapped(source, rendered string, inset int, mode wrapMode) {
	before := "\n"
	padded := mode == questionWrap || mode == answerWrap
	start, end := len(*rows), len(*rows)+strings.Count(rendered, "\n")
	for line := range strings.SplitSeq(rendered, "\n") {
		// Le rendu Markdown fournit des lignes stylées : les séquences ANSI ne
		// comptent ni dans le texte visible ni dans sa correspondance.
		line = ansi.Strip(line)
		if mode == questionWrap {
			// La bulle de question a une ligne de marge en haut et en bas.
			if len(*rows) == start || len(*rows) == end || len(line) < 2*inset {
				rows.blank()
				continue
			}
			line = line[inset : len(line)-inset]
		}
		body := line
		if padded {
			body = strings.TrimRight(line, " ")
		}
		rest, ok := cutDisplayed(source, body)
		if !ok {
			next := strings.TrimLeftFunc(source, func(r rune) bool { return r == '\t' || unicode.Is(unicode.Zs, r) })
			before += source[:len(source)-len(next)]
			source = next
			rest, ok = cutDisplayed(source, body)
			if !ok {
				rows.blank()
				continue
			}
		}
		content := source[:len(source)-len(rest)]
		// Le repli par mots omet les espaces de fin de ligne qui débordent.
		// Ne compter que ceux effectivement affichés avant le remplissage.
		if mode != hardWrap {
			next := strings.TrimLeft(rest, " \t")
			if next != rest && (next == "" || next[0] == '\n') {
				trailing := strings.ReplaceAll(rest[:len(rest)-len(next)], "\t", displayedTab)
				if len(trailing) <= len(line)-len(body) {
					content = source[:len(source)-len(next)]
				}
				rest = next
			}
		}
		rows.add(inset, content, before)
		source, before = rest, ""
		if strings.HasPrefix(source, "\n") {
			source, before = source[1:], "\n"
		}
	}
}

// Une tabulation de la source occupe quatre cellules dans le panneau.
func cutDisplayed(source, line string) (string, bool) {
	for len(line) > 0 {
		i := strings.IndexByte(source[:min(len(source), len(line))], '\t')
		if i < 0 {
			return strings.CutPrefix(source, line)
		}
		if !strings.HasPrefix(line, source[:i]) || !strings.HasPrefix(line[i:], displayedTab) {
			return source, false
		}
		source, line = source[i+1:], line[i+len(displayedTab):]
	}
	return source, true
}
