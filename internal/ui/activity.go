package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const activityInterval = 35 * time.Millisecond

type tickMsg struct{ turn *turn }

type activity struct {
	head, direction int
}

func (a *activity) resize(oldWidth, width int) {
	a.head = a.head * (width - 1) / max(1, oldWidth-1)
}

func (a *activity) step(width int) {
	if width <= 1 {
		return
	}
	if next := a.head + a.direction; next < 0 || next >= width {
		a.direction = -a.direction
	}
	a.head += a.direction
}

func (a activity) rule(width int, p palette) string {
	if p.sweep[0] == "" {
		gap := min(3, width-1)
		start := min(max(0, a.head-gap/2), width-gap)
		return strings.Repeat("━", start) + strings.Repeat(" ", gap) + strings.Repeat("━", width-start-gap)
	}
	start, end := a.head, min(width, a.head+len(p.sweep))
	if a.direction > 0 {
		start, end = max(0, a.head-len(p.sweep)+1), a.head+1
	}
	var out strings.Builder
	if start > 0 {
		out.WriteString(p.rule.paint(strings.Repeat("━", start)))
	}
	for col := start; col < end; col++ {
		out.WriteString(p.sweep[(a.head-col)*a.direction].paint("━"))
	}
	if end < width {
		out.WriteString(p.rule.paint(strings.Repeat("━", width-end)))
	}
	return out.String()
}

func (m *tui) animating() bool {
	return (m.turn != nil && m.turn.ctx.Err() == nil) ||
		(m.acpTurn != nil && m.acpTurn.ctx.Err() == nil)
}

func (m *tui) activityTick() tea.Cmd {
	if !m.animating() {
		return nil
	}
	if m.acpTurn != nil {
		t := m.acpTurn
		return tea.Tick(activityInterval, func(time.Time) tea.Msg { return acpTickMsg{t} })
	}
	turn := m.turn
	return tea.Tick(activityInterval, func(time.Time) tea.Msg { return tickMsg{turn} })
}
