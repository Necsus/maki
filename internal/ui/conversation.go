package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Les échanges ne servent qu’à l’affichage. Le texte non replié permet
// de recalculer les lignes après un changement de largeur.
type exchange struct {
	question string
	local    bool
	tools    []toolBlock
	liveTool []traceLine
	answer   strings.Builder
	notice   string
}

type toolBlock struct {
	before string
	lines  []traceLine
}

func (x *exchange) addTools(lines []traceLine) {
	x.tools = append(x.tools, toolBlock{x.answer.String(), lines})
	x.answer.Reset()
}

func (x *exchange) appendNotice(text string) {
	if x.notice != "" {
		x.notice += "\n"
	}
	x.notice += text
}

func (m *tui) addLocalNotice(text string) {
	m.inspection = ""
	m.exchanges = append(m.exchanges, &exchange{local: true, question: text})
	m.reflow()
	m.viewport.GotoBottom()
}

func (m *tui) current() *exchange {
	return m.exchanges[len(m.exchanges)-1]
}

func (m *tui) inset() int {
	return min(2, (m.width-1)/2)
}

// Ne pas remettre en forme les tours précédents à chaque fragment.
func (m *tui) reflow() {
	if m.inspection != "" {
		if m.inspectedContext != nil {
			m.viewport.SetContent(m.styles.contextView(m.inspectedContext, m.width))
		} else {
			text := lipgloss.NewStyle().Width(m.width).Render(m.inspection)
			m.viewport.SetContent(m.styles.command.paint(text))
		}
		return
	}
	m.inspectedContext = nil
	welcome := m.welcome()
	if len(m.exchanges) == 0 {
		m.viewport.SetContent(welcome)
		m.viewport.GotoTop()
		return
	}
	var content strings.Builder
	content.WriteString(welcome)
	content.WriteString("\n\n")
	padding := m.inset()
	if m.styles.question == "" {
		// Sans fond ni préfixe, le retrait distingue la question de la réponse.
		padding = min(4, (m.width-1)/2)
	}
	question := lipgloss.NewStyle().Width(m.width).Padding(1, padding)
	for i, x := range m.exchanges {
		if i > 0 {
			content.WriteString(m.response(m.exchanges[i-1]))
		}
		// Un envoi bloqué affiche seulement l’avertissement, sans bulle de question.
		if x.question == "" {
			continue
		}
		if i > 0 {
			content.WriteByte('\n')
		}
		block := question.Render(x.question)
		if x.local {
			block = m.styles.command.paint(block)
		}
		content.WriteString(m.styles.question.paint(block))
	}
	m.history = content.String()
	m.refresh()
}

func (m *tui) refresh() {
	if len(m.exchanges) == 0 {
		return
	}
	follow := m.viewport.AtBottom()
	m.viewport.SetContent(m.history + m.response(m.current()))
	m.layoutViewport(follow)
}

func (m *tui) layoutViewport(follow bool) {
	rows, hint := m.commandMenuSize()
	if hint {
		rows++
	}
	m.viewport.Height = max(0, m.height-m.editor.Height()-4-rows)
	if follow {
		m.viewport.GotoBottom()
	} else {
		m.viewport.SetYOffset(m.viewport.YOffset)
	}
}

func (m *tui) response(x *exchange) string {
	if x.answer.Len() == 0 && len(x.tools) == 0 && len(x.liveTool) == 0 && x.notice == "" {
		return ""
	}

	// Cinq lignes pour l’éditeur et ses deux barres, trois pour le texte et ses marges.
	vertical := m.height >= 8
	var block strings.Builder
	if vertical {
		block.WriteByte('\n')
	}
	width := m.width - 2*m.inset()
	style := lipgloss.NewStyle().Width(width)
	prefix := "\n" + strings.Repeat(" ", m.inset())
	writeText := func(text string) {
		for line := range strings.SplitSeq(text, "\n") {
			block.WriteString(prefix)
			// Seules les lignes à replier ont besoin du remplissage de Lip Gloss.
			if strings.ContainsRune(line, '\t') || lipgloss.Width(line) > width {
				line = strings.ReplaceAll(style.Render(line), "\n", prefix)
			}
			block.WriteString(line)
		}
	}
	for i, tool := range x.tools {
		if tool.before != "" {
			if i > 0 {
				block.WriteByte('\n')
			}
			writeText(tool.before)
			block.WriteByte('\n')
		}
		for _, line := range tool.lines {
			line.write(&block, prefix, width)
		}
	}
	for _, line := range x.liveTool {
		line.write(&block, prefix, width)
	}
	if x.answer.Len() > 0 {
		if len(x.tools) > 0 || len(x.liveTool) > 0 {
			block.WriteByte('\n')
		}
		writeText(x.answer.String())
	}
	if x.notice != "" {
		writeText(x.notice)
	}
	if vertical {
		block.WriteByte('\n')
	}
	return block.String()
}
