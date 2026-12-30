package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Les échanges ne servent qu’à l’affichage. Le texte non replié permet
// de recalculer les lignes après un changement de largeur.
type exchange struct {
	question           string
	local              bool
	tools              []toolBlock
	liveTool           []traceLine
	answer             strings.Builder
	reasoning          strings.Builder
	reasoningTruncated bool
	notice             string
}

type toolBlock struct {
	before string
	lines  []traceLine
}

func (x *exchange) addTools(lines []traceLine) {
	x.tools = append(x.tools, toolBlock{x.answer.String(), lines})
	x.answer.Reset()
}

func (x *exchange) appendReasoning(text string, truncated bool) {
	x.reasoning.WriteString(text)
	x.reasoningTruncated = x.reasoningTruncated || truncated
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
	m.rows = nil
	if m.inspection != "" {
		if m.inspectedStats != nil {
			m.inspection = m.inspectedStats.detailWidth(m.width)
			m.viewport.SetContent(m.styles.statsView(m.inspection, m.width))
		} else if m.inspectedContext != nil {
			content, rows := m.styles.contextView(m.inspectedContext, m.width)
			m.rows = rows
			m.viewport.SetContent(content)
		} else {
			text := lipgloss.NewStyle().Width(m.width).Render(m.inspection)
			m.viewport.SetContent(m.styles.command.paint(text))
		}
		return
	}
	m.inspectedContext = nil
	m.inspectedStats = nil
	welcome := m.welcome()
	if len(m.exchanges) == 0 {
		m.viewport.SetContent(welcome)
		m.viewport.GotoTop()
		return
	}
	var content strings.Builder
	content.WriteString(welcome)
	content.WriteString("\n\n")
	// La première question commence sur la dernière ligne de ce préambule.
	m.rows = make(textRows, strings.Count(content.String(), "\n"))
	if m.exchanges[0].question == "" {
		m.rows.blank()
	}
	padding := m.inset()
	if m.styles.question == "" {
		// Sans fond ni préfixe, le retrait distingue la question de la réponse.
		padding = min(4, (m.width-1)/2)
	}
	question := lipgloss.NewStyle().Width(m.width).Padding(1, padding)
	for i, x := range m.exchanges {
		if i > 0 {
			content.WriteString(m.renderResponse(m.exchanges[i-1], &m.rows))
		}
		// Un envoi bloqué affiche seulement l’avertissement, sans bulle de question.
		if x.question == "" {
			continue
		}
		if i > 0 {
			content.WriteByte('\n')
		}
		block := question.Render(x.question)
		m.rows.wrapped(x.question, block, padding, questionWrap)
		if m.styles.question == "" && !x.local && padding >= 2 {
			block = addQuestionGutter(block, padding)
		}
		if x.local {
			block = m.styles.command.paint(block)
		}
		content.WriteString(m.styles.question.paint(block))
	}
	m.history, m.historyRows = content.String(), len(m.rows)
	m.refresh()
}

// Sans couleur, une gouttière remplace le fond coloré pour marquer la question
// dans la marge gauche, sans modifier la largeur du texte ni le repli.
func addQuestionGutter(block string, padding int) string {
	prefix := strings.Repeat(" ", padding-2) + "▌ "
	lines := strings.Split(block, "\n")
	if len(lines) < 3 {
		return block
	}
	for i := 1; i < len(lines)-1; i++ {
		lines[i] = prefix + lines[i][padding:]
	}
	return strings.Join(lines, "\n")
}

func (m *tui) refresh() {
	if len(m.exchanges) == 0 {
		return
	}
	follow := m.viewport.AtBottom()
	m.rows = m.rows[:m.historyRows]
	m.viewport.SetContent(m.history + m.renderResponse(m.current(), &m.rows))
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

func (m *tui) renderResponse(x *exchange, rows *textRows) string {
	hasReasoning := x.reasoning.Len() > 0 || x.reasoningTruncated
	if x.answer.Len() == 0 && len(x.tools) == 0 && len(x.liveTool) == 0 && x.notice == "" && !hasReasoning {
		return ""
	}

	// Cinq lignes pour l’éditeur et ses deux barres, trois pour le texte et ses marges.
	vertical := m.height >= 8
	var block strings.Builder
	blank := func() {
		block.WriteByte('\n')
		rows.blank()
	}
	if vertical && (!hasReasoning || m.styles.color) {
		blank()
	}
	inset := m.inset()
	width := m.width - 2*inset
	style := lipgloss.NewStyle().Width(width)
	prefix := "\n" + strings.Repeat(" ", inset)
	writeText := func(text string) {
		for line := range strings.SplitSeq(text, "\n") {
			block.WriteString(prefix)
			// Seules les lignes à replier ont besoin du remplissage de Lip Gloss.
			if strings.ContainsRune(line, '\t') || lipgloss.Width(line) > width {
				wrapped := style.Render(line)
				rows.wrapped(line, wrapped, inset, answerWrap)
				line = strings.ReplaceAll(wrapped, "\n", prefix)
			} else {
				rows.add(inset, line, "\n")
			}
			block.WriteString(line)
		}
	}
	writeMarkdown := func(text string) {
		for _, line := range m.styles.renderMarkdown(text) {
			indent := inset + line.margin
			linePrefix := "\n" + strings.Repeat(" ", indent)
			block.WriteString(linePrefix)
			if line.plain == "" && line.styled == "" {
				rows.add(indent, "", "\n")
				continue
			}
			inner := max(1, width-line.margin)
			// Seules les lignes à replier ont besoin du remplissage de Lip Gloss.
			if strings.ContainsRune(line.plain, '\t') || lipgloss.Width(line.styled) > inner {
				wrapped := lipgloss.NewStyle().Width(inner).Render(line.styled)
				rows.wrapped(line.plain, wrapped, indent, answerWrap)
				block.WriteString(strings.ReplaceAll(wrapped, "\n", linePrefix))
			} else {
				rows.add(indent, line.plain, "\n")
				block.WriteString(line.styled)
			}
		}
	}
	if hasReasoning {
		m.writeReasoning(x, &block, rows, inset, width, prefix)
		if len(x.tools) > 0 || len(x.liveTool) > 0 ||
			(m.styles.color && (x.answer.Len() > 0 || x.notice != "")) {
			blank()
		}
	}
	for i, tool := range x.tools {
		if tool.before != "" {
			if i > 0 {
				blank()
			}
			writeMarkdown(tool.before)
			blank()
		}
		for _, line := range tool.lines {
			line.writeRows(&block, prefix, width, rows)
		}
	}
	for _, line := range x.liveTool {
		line.writeRows(&block, prefix, width, rows)
	}
	if x.answer.Len() > 0 {
		if len(x.tools) > 0 || len(x.liveTool) > 0 {
			blank()
		}
		writeMarkdown(x.answer.String())
	}
	if x.notice != "" {
		writeText(x.notice)
	}
	if vertical {
		blank()
	}
	return block.String()
}

func (m *tui) writeReasoning(x *exchange, block *strings.Builder, rows *textRows, inset, width int, prefix string) {
	line := func(text string) mdLine {
		if text == "" {
			return mdLine{}
		}
		return mdLine{plain: text, styled: m.styles.gray.paint(text)}
	}
	var lines []mdLine
	if !m.styles.color {
		lines = append(lines, line(strings.Repeat("─", max(1, width))))
	}
	if text := strings.TrimSuffix(x.reasoning.String(), "\n"); text != "" {
		for row := range strings.SplitSeq(text, "\n") {
			lines = append(lines, line(row))
		}
	}
	if x.reasoningTruncated {
		lines = append(lines, line("… (réflexion tronquée)"))
	}
	if !m.styles.color {
		lines = append(lines, line(strings.Repeat("─", max(1, width))))
	}
	style := lipgloss.NewStyle().Width(width)
	for _, row := range lines {
		block.WriteString(prefix)
		if strings.ContainsRune(row.plain, '\t') || lipgloss.Width(row.styled) > width {
			wrapped := style.Render(row.styled)
			rows.wrapped(row.plain, wrapped, inset, answerWrap)
			block.WriteString(strings.ReplaceAll(wrapped, "\n", prefix))
		} else {
			rows.add(inset, row.plain, "\n")
			block.WriteString(row.styled)
		}
	}
}
