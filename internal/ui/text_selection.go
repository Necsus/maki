package ui

import (
	"context"
	"image"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type textSelection struct {
	anchor      image.Point
	snapshot    string
	rows        textRows
	highlighted string
	dragging    bool
}

type clipboardResult struct{ err error }
type copyNoticeExpired struct{ now time.Time }

func pbcopy(ctx context.Context, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func (m *tui) mouse(msg tea.MouseMsg) tea.Cmd {
	if m.updates.open || m.selection != nil || m.quitting {
		return nil
	}
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		m.mark = textSelection{}
		m.viewport, _ = m.viewport.Update(msg)
		return nil
	}
	if m.copyText == nil || m.copying || m.toolConsent != nil || m.modePicker != nil || m.compactConsent != noCompactConsent {
		return nil
	}
	if len(m.inspectedContext) == 0 && (m.inspection != "" || len(m.exchanges) == 0) {
		return nil
	}
	point := image.Pt(msg.X, msg.Y)
	if msg.Action == tea.MouseActionPress {
		m.mark, m.copyFailed = textSelection{}, false
		if msg.Button == tea.MouseButtonLeft && point.In(image.Rect(0, 0, m.viewport.Width, m.viewport.Height)) {
			view := m.viewport.View()
			top := min(m.viewport.YOffset, len(m.rows))
			bottom := min(top+m.viewport.Height, len(m.rows))
			m.mark = textSelection{
				anchor: point, snapshot: view, highlighted: view, dragging: true,
				rows: slices.Clone(m.rows[top:bottom]),
			}
		}
		return nil
	}
	if !m.mark.dragging || (msg.Button != tea.MouseButtonLeft && msg.Button != tea.MouseButtonNone) {
		return nil
	}
	point.X = min(max(0, point.X), m.viewport.Width-1)
	point.Y = min(max(0, point.Y), m.viewport.Height-1)
	var text string
	m.mark.highlighted, text = highlightSelection(m.mark.snapshot, m.mark.rows, m.mark.anchor, point)
	if msg.Action != tea.MouseActionRelease {
		return nil
	}
	m.mark.dragging = false
	m.mark.rows = nil
	if text == "" {
		m.mark = textSelection{}
		return nil
	}
	m.copying = true
	ctx, copyText := m.ctx, m.copyText
	return func() tea.Msg { return clipboardResult{copyText(ctx, text)} }
}

func (m *tui) conversationView() string {
	// Le flux continue pendant le geste, mais la cible sous la souris reste fixe.
	if m.mark.dragging {
		return m.mark.highlighted
	}
	view := m.viewport.View()
	if view == m.mark.snapshot {
		return m.mark.highlighted
	}
	return view
}

// Les deux cellules pointées sont incluses. Le texte vient exclusivement
// du panneau figé ; le rendu fournit les bornes et les séparateurs.
func highlightSelection(view string, rows textRows, from, to image.Point) (string, string) {
	if from == to {
		return view, ""
	}
	if from.Y > to.Y || (from.Y == to.Y && from.X > to.X) {
		from, to = to, from
	}
	// Un glissement vertical dans la marge ne sélectionne pas les lignes traversées.
	if !rows.intersects(from, to) {
		return view, ""
	}
	lines := strings.Split(view, "\n")
	var text strings.Builder
	last := -1
	for y := from.Y; y <= to.Y && y < len(lines) && y < len(rows); y++ {
		line := lines[y]
		plain := ansi.Strip(line)
		left, right := rows[y].left, min(rows[y].right, ansi.StringWidth(plain))
		if y == from.Y {
			left = max(left, from.X)
		}
		if y == to.Y {
			right = min(right, to.X+1)
		}
		if left >= right {
			continue
		}
		left, right = wholeCells(plain, left, right)
		selected := ansi.Cut(plain, left, right)
		if last >= 0 {
			for _, row := range rows[last+1 : y+1] {
				text.WriteString(row.before)
			}
		}
		last = y
		rows[y].writeSelection(&text, plain, left, selected)
		lines[y] = ansi.Cut(line, 0, left) + tint("7").paint(selected) + ansi.TruncateLeft(line, right, "")
	}
	return strings.Join(lines, "\n"), text.String()
}

// Une tabulation partiellement sélectionnée reste une suite d’espaces.
func (row textRow) writeSelection(text *strings.Builder, plain string, left int, selected string) {
	if len(row.tabs) > 0 {
		start := len(ansi.Cut(plain, row.left, left))
		for _, tab := range row.tabs {
			i := tab - start
			if i < 0 || i+len(displayedTab) > len(selected) || !strings.HasPrefix(selected[i:], displayedTab) {
				continue
			}
			text.WriteString(selected[:i])
			text.WriteByte('\t')
			selected = selected[i+len(displayedTab):]
			start = tab + len(displayedTab)
		}
	}
	text.WriteString(selected)
}

func (rows textRows) intersects(from, to image.Point) bool {
	for y := from.Y; y <= to.Y && y < len(rows); y++ {
		if max(rows[y].left, min(from.X, to.X)) < min(rows[y].right, max(from.X, to.X)+1) {
			return true
		}
	}
	return false
}

// Une cellule peut être la seconde moitié d’un même graphème (ex. 界).
func wholeCells(s string, left, right int) (int, int) {
	for x, state := 0, -1; len(s) > 0 && x < right; {
		_, rest, width, next := ansi.FirstGraphemeCluster(s, state)
		if x <= left && left < x+width {
			left = x
		}
		x += width
		if x >= right {
			return left, x
		}
		s, state = rest, next
	}
	return left, right
}
