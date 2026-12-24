package ui

import tea "github.com/charmbracelet/bubbletea"

type inputHistory struct {
	sent   []string
	offset int // 0 pour le brouillon, 1 pour la dernière question.
	draft  string
}

// Laisser l’éditeur se déplacer tant qu’il reste une ligne, même repliée.
func (m *tui) recall(key tea.KeyType) bool {
	h := &m.input
	switch key {
	case tea.KeyUp:
		if m.editor.Line() != 0 || m.editor.LineInfo().RowOffset != 0 {
			return false
		}
		if h.offset == len(h.sent) {
			return true
		}
		if h.offset == 0 {
			h.draft = m.editor.Value()
		}
		h.offset++
	case tea.KeyDown:
		if h.offset == 0 || m.editor.Line() != m.editor.LineCount()-1 {
			return false
		}
		if line := m.editor.LineInfo(); line.RowOffset+1 < line.Height {
			return false
		}
		h.offset--
	default:
		return false
	}
	if h.offset == 0 {
		m.editor.SetValue(h.draft)
		h.draft = ""
	} else {
		m.editor.SetValue(h.sent[len(h.sent)-h.offset])
	}
	return true
}
