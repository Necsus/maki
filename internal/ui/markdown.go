package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// mdLine est une ligne logique du rendu Markdown. plain est le texte visible
// sans séquence ANSI, pour le repli et la sélection ; styled porte les styles.
// margin est l’indentation ajoutée par le rendu, hors texte sélectionnable.
type mdLine struct {
	plain, styled string
	margin        int
}

// mdAttrs décrit les attributs ANSI d’un segment de texte.
type mdAttrs struct {
	bold, italic, underline bool
	color                   tint
}

func (a mdAttrs) paint(text string) string {
	if text == "" || (!a.bold && !a.italic && !a.underline && a.color == "") {
		return text
	}
	var codes []string
	if a.bold {
		codes = append(codes, "1")
	}
	if a.italic {
		codes = append(codes, "3")
	}
	if a.underline {
		codes = append(codes, "4")
	}
	if a.color != "" {
		codes = append(codes, string(a.color))
	}
	start := "\x1b[" + strings.Join(codes, ";") + "m"
	return start + strings.ReplaceAll(text, "\n", "\x1b[0m\n"+start) + "\x1b[0m"
}

func (a mdAttrs) emphasize(width int) mdAttrs {
	if width >= 2 {
		a.bold = true
	}
	if width != 2 {
		a.italic = true
	}
	return a
}

func (a mdAttrs) withCode(color tint) mdAttrs {
	a.color = color
	return a
}

// renderMarkdown convertit le Markdown d’une réponse en lignes logiques.
// Seuls les titres, listes, emphases, codes en ligne et blocs de code sont
// traités ; les autres constructions conservent leur texte d’origine.
func (s palette) renderMarkdown(text string) []mdLine {
	text = terminalSafe(text)
	var lines []mdLine
	var fence string
	for _, raw := range strings.Split(text, "\n") {
		if fence != "" {
			if closingFence(raw, fence) {
				display := displayFence(raw)
				lines = append(lines, mdLine{plain: display, styled: s.mdFence(display)})
				fence = ""
				continue
			}
			lines = append(lines, mdLine{plain: raw, styled: raw, margin: 2})
			continue
		}
		if open, display, ok := openingFence(raw); ok {
			fence = open
			lines = append(lines, mdLine{plain: display, styled: s.mdFence(display)})
			continue
		}
		lines = append(lines, s.markdownLine(raw))
	}
	return lines
}

func (s palette) mdFence(text string) string {
	return mdAttrs{color: s.gray}.paint(text)
}

func (s palette) markdownLine(raw string) mdLine {
	if raw == "" {
		return mdLine{}
	}
	if isHorizontalRule(raw) || isRawBlock(raw) {
		return mdLine{plain: raw, styled: raw}
	}
	if level, content, ok := heading(raw); ok {
		return s.markdownHeading(level, content)
	}
	if prefix, content, ok := listItem(raw); ok {
		return s.markdownListItem(prefix, content)
	}
	plain, styled := s.markdownInline(raw, mdAttrs{})
	return mdLine{plain: plain, styled: styled}
}

func (s palette) markdownHeading(level int, content string) mdLine {
	attrs := mdAttrs{bold: true, underline: level == 1, color: s.command}
	plain, styled := s.markdownInline(content, attrs)
	if level >= 3 {
		prefix := strings.Repeat("#", level) + " "
		plain = prefix + plain
		styled = attrs.paint(prefix) + styled
	}
	return mdLine{plain: plain, styled: styled}
}

func (s palette) markdownListItem(prefix, content string) mdLine {
	plain, styled := s.markdownInline(content, mdAttrs{})
	return mdLine{
		plain:  prefix + plain,
		styled: mdAttrs{color: s.blue}.paint(prefix) + styled,
	}
}

// fencePrefix reconnaît une clôture de bloc de code indentée de zéro à trois espaces.
func fencePrefix(line string) (indent, run int) {
	for indent < len(line) && indent < 3 && line[indent] == ' ' {
		indent++
	}
	j := indent
	for j < len(line) && line[j] == '`' {
		j++
	}
	return indent, j - indent
}

func openingFence(line string) (fence, display string, ok bool) {
	indent, run := fencePrefix(line)
	if run < 3 || strings.Contains(line[indent+run:], "`") {
		return "", "", false
	}
	return line[indent : indent+run], displayFence(line), true
}

func closingFence(line, fence string) bool {
	indent, run := fencePrefix(line)
	return run >= len(fence) && strings.TrimSpace(line[indent+run:]) == ""
}

func displayFence(line string) string {
	return strings.TrimRight(strings.TrimLeft(line, " "), " \t")
}

func isHorizontalRule(line string) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 3 {
		return false
	}
	var mark byte
	count := 0
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == ' ' || c == '\t' {
			continue
		}
		if c != '-' && c != '*' && c != '_' {
			return false
		}
		if mark == 0 {
			mark = c
		} else if c != mark {
			return false
		}
		count++
	}
	return count >= 3
}

func isRawBlock(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	for _, prefix := range []string{">", "|", "<", "$$", "\\[", "\\("} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func heading(line string) (level int, content string, ok bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	start := i
	for i < len(line) && line[i] == '#' {
		i++
	}
	level = i - start
	if level < 1 || level > 6 {
		return 0, "", false
	}
	if i < len(line) && line[i] != ' ' && line[i] != '\t' {
		return 0, "", false
	}
	content = strings.TrimLeft(line[i:], " \t")
	trimmed := strings.TrimRight(content, " \t")
	cut := strings.TrimRight(trimmed, "#")
	if cut != trimmed && (cut == "" || strings.HasSuffix(cut, " ") || strings.HasSuffix(cut, "\t")) {
		content = strings.TrimRight(cut, " \t")
	}
	return level, content, true
}

func listItem(line string) (prefix, content string, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return "", "", false
	}
	start := i
	switch c := line[i]; {
	case c == '-' || c == '*' || c == '+':
		i++
	case c >= '0' && c <= '9':
		for i < len(line) && i-start < 9 && line[i] >= '0' && line[i] <= '9' {
			i++
		}
		if i >= len(line) || (line[i] != '.' && line[i] != ')') {
			return "", "", false
		}
		i++
	default:
		return "", "", false
	}
	if i < len(line) && line[i] != ' ' && line[i] != '\t' {
		return "", "", false
	}
	if i == len(line) {
		return line, "", true
	}
	return line[:i+1], line[i+1:], true
}

func (s palette) markdownInline(text string, base mdAttrs) (string, string) {
	var plain, styled strings.Builder
	s.writeInline(&plain, &styled, text, base)
	return plain.String(), styled.String()
}

func (s palette) writeInline(plain, styled *strings.Builder, text string, attrs mdAttrs) {
	var buf strings.Builder
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		seg := buf.String()
		plain.WriteString(seg)
		styled.WriteString(attrs.paint(seg))
		buf.Reset()
	}
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == '\\' && i+1 < len(text) && isMarkdownPunctuation(text[i+1]):
			buf.WriteByte(text[i+1])
			i += 2
		case c == '`':
			n := 1
			for i+n < len(text) && text[i+n] == '`' {
				n++
			}
			end := codeSpanClose(text, i+n, n)
			if end < 0 {
				buf.WriteString(text[i : i+n])
				i += n
				continue
			}
			flush()
			content := text[i+n : end]
			if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' && strings.TrimSpace(content) != "" {
				content = content[1 : len(content)-1]
			}
			plain.WriteString(content)
			styled.WriteString(attrs.withCode(s.yellow).paint(content))
			i = end + n
		case c == '*' || c == '_':
			run := 1
			for i+run < len(text) && text[i+run] == c {
				run++
			}
			n := min(run, 3)
			if end := emphasisClose(text, i, n, c); end > 0 {
				flush()
				s.writeInline(plain, styled, text[i+n:end], attrs.emphasize(n))
				i = end + n
			} else {
				buf.WriteString(text[i : i+run])
				i += run
			}
		case c == '$':
			// Une formule reste du texte brut, y compris ses marqueurs internes.
			delim := "$"
			if strings.HasPrefix(text[i:], "$$") {
				delim = "$$"
			}
			if end := strings.Index(text[i+len(delim):], delim); end >= 0 {
				end += i + len(delim)
				buf.WriteString(text[i : end+len(delim)])
				i = end + len(delim)
				continue
			}
			buf.WriteByte(c)
			i++
		default:
			buf.WriteByte(c)
			i++
		}
	}
	flush()
}

func isMarkdownPunctuation(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// codeSpanClose trouve une suite fermante de n backticks, distincte des suites plus longues.
func codeSpanClose(text string, from, n int) int {
	for i := from; i < len(text); {
		if text[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(text) && text[j] == '`' {
			j++
		}
		if j-i == n {
			return i
		}
		i = j
	}
	return -1
}

// emphasisClose valide l’ouverture et cherche un fermant non précédé d’un espace.
// Un délimiteur non fermé ou suivi d’un espace reste du texte brut.
func emphasisClose(text string, i, n int, mark byte) int {
	after := i + n
	if after >= len(text) {
		return -1
	}
	if r, _ := utf8.DecodeRuneInString(text[after:]); unicode.IsSpace(r) {
		return -1
	}
	if mark == '_' {
		if r, ok := runeBefore(text, i); ok && isWordRune(r) {
			return -1
		}
	}
	delim := strings.Repeat(string(mark), n)
	for from := after; ; {
		j := strings.Index(text[from:], delim)
		if j < 0 {
			return -1
		}
		j += from
		if j > after && closingValid(text, j, n, mark) {
			return j
		}
		from = j + 1
	}
}

func closingValid(text string, j, n int, mark byte) bool {
	r, ok := runeBefore(text, j)
	if !ok || unicode.IsSpace(r) {
		return false
	}
	if mark == '_' {
		if r, ok := runeAfter(text, j+n); ok && isWordRune(r) {
			return false
		}
	}
	return true
}

func runeBefore(text string, i int) (rune, bool) {
	if i <= 0 {
		return 0, false
	}
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return r, true
}

func runeAfter(text string, i int) (rune, bool) {
	if i >= len(text) {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(text[i:])
	return r, true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
