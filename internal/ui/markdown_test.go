package ui

import (
	"context"
	"fmt"
	"image"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

var testMarkdownPalette = palette{blue: "34", yellow: "33", gray: "90", command: "35"}

func TestMarkdownInline(t *testing.T) {
	s := testMarkdownPalette
	for _, tc := range []struct {
		name, in, plain string
		contains        []string
		absent          []string
	}{
		{"gras et italique", "Un **gras** et *italique* fin", "Un gras et italique fin", []string{"\x1b[1mgras\x1b[0m", "\x1b[3mitalique\x1b[0m"}, nil},
		{"emphase non fermee", "Un **gras", "Un **gras", nil, []string{"\x1b[1m"}},
		{"code en ligne", "Un `code` fin", "Un code fin", []string{"\x1b[33mcode\x1b[0m"}, nil},
		{"code non ferme", "Un `code", "Un `code", nil, []string{"\x1b[33m"}},
		{"code avec etoiles", "`a*b*`", "a*b*", []string{"\x1b[33ma*b*\x1b[0m"}, []string{"\x1b[3m"}},
		{"identifiant", "supports_tools", "supports_tools", nil, []string{"\x1b[3m"}},
		{"snake_case encadre", "_snake_case_", "snake_case", []string{"\x1b[3msnake_case\x1b[0m"}, nil},
		{"echappement", `foo\*bar`, "foo*bar", nil, []string{"\x1b["}},
		{"etoile isolee", "2 * 3", "2 * 3", nil, []string{"\x1b["}},
		{"imbrication", "**a *b* c**", "a b c", []string{"\x1b[1;3mb\x1b[0m"}, nil},
		{"triple", "***tout***", "tout", []string{"\x1b[1;3mtout\x1b[0m"}, nil},
		{"formule", "Prix $a *b*$ et **fort**", "Prix $a *b*$ et fort", []string{"\x1b[1mfort\x1b[0m"}, []string{"\x1b[3m"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain, styled := s.markdownInline(tc.in, mdAttrs{})
			if plain != tc.plain {
				t.Errorf("plain = %q, attendu %q", plain, tc.plain)
			}
			if got := ansi.Strip(styled); got != plain {
				t.Errorf("texte stylé = %q, attendu %q", got, plain)
			}
			for _, want := range tc.contains {
				if !strings.Contains(styled, want) {
					t.Errorf("style %q absent de %q", want, styled)
				}
			}
			for _, bad := range tc.absent {
				if strings.Contains(styled, bad) {
					t.Errorf("style inattendu %q dans %q", bad, styled)
				}
			}
		})
	}
}

func TestMarkdownBlocks(t *testing.T) {
	s := testMarkdownPalette
	lines := s.renderMarkdown("# Titre\n## Sous-titre\n### Section\n#### Sous-section\n\n- un\n  - imbriqué\n1. premier\n\n```go\n# pas titre\n- pas liste\n```\nAprès")
	want := []struct {
		text   string
		margin int
		styled bool
	}{
		{"Titre", 0, true},
		{"Sous-titre", 0, true},
		{"### Section", 0, true},
		{"#### Sous-section", 0, true},
		{"", 0, false},
		{"- un", 0, true},
		{"  - imbriqué", 0, true},
		{"1. premier", 0, true},
		{"", 0, false},
		{"```go", 0, true},
		{"# pas titre", 2, false},
		{"- pas liste", 2, false},
		{"```", 0, true},
		{"Après", 0, false},
	}
	if len(lines) != len(want) {
		t.Fatalf("%d lignes rendues, %d attendues : %#v", len(lines), len(want), lines)
	}
	for i, expect := range want {
		line := lines[i]
		if line.plain != expect.text || line.margin != expect.margin {
			t.Errorf("ligne %d = %q marge %d, attendu %q marge %d", i, line.plain, line.margin, expect.text, expect.margin)
		}
		if got := ansi.Strip(line.styled); got != expect.text {
			t.Errorf("ligne %d visible = %q, attendu %q", i, got, expect.text)
		}
		if styled := line.styled != line.plain; styled != expect.styled {
			t.Errorf("ligne %d stylée = %v, attendu %v", i, styled, expect.styled)
		}
	}
	if !strings.Contains(lines[0].styled, "\x1b[1;4;35m") {
		t.Errorf("titre de niveau 1 non souligné : %q", lines[0].styled)
	}
	if strings.Contains(lines[1].styled, "\x1b[1;4") {
		t.Errorf("titre de niveau 2 souligné : %q", lines[1].styled)
	}
	if !strings.Contains(lines[2].styled, "\x1b[1;35m### ") {
		t.Errorf("préfixe du titre de niveau 3 absent : %q", lines[2].styled)
	}
	if !strings.Contains(lines[5].styled, "\x1b[34m- ") || !strings.Contains(lines[7].styled, "\x1b[34m1. ") {
		t.Errorf("marqueurs de liste non stylés : %q / %q", lines[5].styled, lines[7].styled)
	}
	if !strings.Contains(lines[9].styled, "\x1b[90m```go") || !strings.Contains(lines[12].styled, "\x1b[90m```") {
		t.Errorf("délimiteurs de code non stylés : %q / %q", lines[9].styled, lines[12].styled)
	}
}

func TestMarkdownCodeBlockUnclosed(t *testing.T) {
	lines := testMarkdownPalette.renderMarkdown("```\n*ligne*\n")
	if len(lines) != 3 || lines[0].plain != "```" || lines[1].plain != "*ligne*" || lines[2].plain != "" {
		t.Fatalf("bloc non fermé incorrectement découpé : %#v", lines)
	}
	for _, i := range []int{1, 2} {
		if lines[i].margin != 2 || lines[i].styled != lines[i].plain {
			t.Errorf("ligne %d doit rester du code brut : %#v", i, lines[i])
		}
	}
}

func TestMarkdownRawBlocks(t *testing.T) {
	raw := "| a | *b* |\n> *citation*\n---\n<div>html</div>\n$$x *y*$$\n$in *line*$\n[lien](https://exemple.test)"
	lines := testMarkdownPalette.renderMarkdown(raw)
	expected := strings.Split(raw, "\n")
	if len(lines) != len(expected) {
		t.Fatalf("%d lignes rendues, %d attendues", len(lines), len(expected))
	}
	for i, line := range lines {
		if line.plain != expected[i] || line.styled != expected[i] || line.margin != 0 {
			t.Errorf("construction hors périmètre modifiée : %#v, attendu %q", line, expected[i])
		}
	}
}

func TestMarkdownControlChars(t *testing.T) {
	lines := testMarkdownPalette.renderMarkdown("\x1b[31mrouge\x1b[0m **gras**\x00\x07")
	if len(lines) != 1 {
		t.Fatalf("%d lignes rendues", len(lines))
	}
	line := lines[0]
	if line.plain != "[31mrouge[0m gras" {
		t.Errorf("texte visible = %q", line.plain)
	}
	if strings.ContainsAny(line.plain, "\x00\x07\x1b") || strings.Contains(line.styled, "\x1b[31m") {
		t.Errorf("caractère de contrôle conservé : %q", line.styled)
	}
	if !strings.Contains(line.styled, "\x1b[1mgras\x1b[0m") {
		t.Errorf("style inattendu : %q", line.styled)
	}
}

func TestMarkdownWithoutColor(t *testing.T) {
	lines := palette{}.renderMarkdown("# Titre\n## Sous-titre\n### Section\n- item\n```go\ncode\n```")
	for _, line := range lines {
		if strings.Contains(line.styled, "33") || strings.Contains(line.styled, "34") || strings.Contains(line.styled, "35") || strings.Contains(line.styled, "90") {
			t.Errorf("couleur présente sans palette : %q", line.styled)
		}
	}
	if lines[0].plain != "Titre" || !strings.Contains(lines[0].styled, "\x1b[1;4m") {
		t.Errorf("titre de niveau 1 sans attributs : %#v", lines[0])
	}
	if lines[1].plain != "Sous-titre" || !strings.Contains(lines[1].styled, "\x1b[1m") || strings.Contains(lines[1].styled, "\x1b[1;4m") {
		t.Errorf("titre de niveau 2 sans attributs : %#v", lines[1])
	}
	if lines[2].plain != "### Section" || !strings.Contains(lines[2].styled, "\x1b[1m### ") {
		t.Errorf("titre de niveau 3 sans repère : %#v", lines[2])
	}
	if lines[3].plain != "- item" || lines[3].styled != "- item" {
		t.Errorf("marqueur de liste modifié sans couleur : %#v", lines[3])
	}
	if lines[4].plain != "```go" || lines[4].styled != "```go" || lines[6].plain != "```" || lines[6].styled != "```" {
		t.Errorf("délimiteurs de code modifiés sans couleur : %#v / %#v", lines[4], lines[6])
	}
	if lines[5].plain != "code" || lines[5].margin != 2 || lines[5].styled != "code" {
		t.Errorf("contenu de code modifié sans couleur : %#v", lines[5])
	}
}

type streamingProvider struct {
	chatFunc
	fragments []string
	prompts   chan []agent.Message
}

func (p *streamingProvider) Chat(_ context.Context, _ string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	if p.prompts != nil {
		p.prompts <- prompt.Messages
	}
	for _, fragment := range p.fragments {
		if _, err := io.WriteString(out, fragment); err != nil {
			return agent.Usage{}, err
		}
	}
	return agent.Usage{}, nil
}

func TestTUIMarkdownStream(t *testing.T) {
	prefix := "# Titre\n\nIntro **gra"
	middle := "s** et *italique*.\n\n- un\n  - deux\n\n```go\nx := 1\n"
	end := "```\n\n### Section\n\nFin"
	full := prefix + middle + end
	provider := &streamingProvider{fragments: []string{prefix, middle, end}}
	a, err := agent.New(t.Context(), provider, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "local", Model: "test"}, false)
	m.resize(60, 30)
	m.editor.SetValue("Question")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	m.Update(nextTranscriptFragment(m))
	got := ansi.Strip(transcript(m))
	if !strings.Contains(got, "Titre") || strings.Contains(got, "# Titre") {
		t.Fatalf("titre non rendu pendant la génération : %q", got)
	}
	if !strings.Contains(got, "Intro **gra") {
		t.Fatalf("emphase non fermée altérée : %q", got)
	}
	if !strings.Contains(transcript(m), "\x1b[1;4m") {
		t.Fatalf("attribut de titre absent : %q", transcript(m))
	}

	m.Update(nextTranscriptFragment(m))
	got = ansi.Strip(transcript(m))
	for _, want := range []string{"Intro gras et italique.", "- un", "  - deux", "```go", "x := 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q absent du rendu : %q", want, got)
		}
	}
	if strings.Contains(got, "**") || strings.Contains(got, "*italique*") {
		t.Errorf("marqueurs d’emphase encore visibles : %q", got)
	}
	if strings.Count(got, "```") != 1 {
		t.Errorf("fermeture de bloc ajoutée avant sa réception : %q", got)
	}

	m.Update(nextTranscriptFragment(m))
	got = ansi.Strip(transcript(m))
	if strings.Count(got, "```") != 2 || !strings.Contains(got, "### Section") {
		t.Errorf("fin du rendu incorrecte : %q", got)
	}
	checkFinalText(t, m, "  Fin")

	if len(m.conversation.Messages) != 2 || m.conversation.Messages[1].Content != full {
		t.Fatalf("conversation altérée : %#v", m.conversation.Messages)
	}
	m.editor.SetValue("/context")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.turn != nil {
		t.Fatal("inspection pendant un tour")
	}
	for _, want := range []string{"# Titre", "**gras**", "*italique*", "```go", "### Section"} {
		if !strings.Contains(m.inspection, want) {
			t.Errorf("%q absent de /context : %q", want, m.inspection)
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})

	capture := &streamingProvider{fragments: []string{"ok"}, prompts: make(chan []agent.Message, 1)}
	m.agent, err = agent.New(t.Context(), capture, "test")
	if err != nil {
		t.Fatal(err)
	}
	m.editor.SetValue("Suite")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(nextTranscriptFragment(m))
	checkFinalText(t, m, "  ok")
	prompt := <-capture.prompts
	found := false
	for _, msg := range prompt {
		if msg.Role == "assistant" && msg.Content == full {
			found = true
		}
	}
	if !found {
		t.Fatalf("Markdown original absent du prochain envoi : %#v", prompt)
	}
}

func TestTUIMarkdownInterrupt(t *testing.T) {
	m := newConversation(t, func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, "```go\nx := 1\n# pas titre\n"); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
	m.resize(48, 16)
	m.Update(nextTranscriptFragment(m))
	got := ansi.Strip(transcript(m))
	if !strings.Contains(got, "```go") || !strings.Contains(got, "x := 1") || !strings.Contains(got, "# pas titre") {
		t.Fatalf("bloc en cours illisible : %q", got)
	}
	if strings.Count(got, "```") != 1 {
		t.Fatalf("fermeture de bloc présente avant l’interruption : %q", got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	checkFinalText(t, m, "  Generation interrupted.")
	got = ansi.Strip(transcript(m))
	if strings.Count(got, "```") != 1 || strings.Count(got, "Generation interrupted.") != 1 {
		t.Fatalf("interruption mal rendue : %q", got)
	}
}

func TestTUIMarkdownResize(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.resize(60, 20)
	const answer = "# Titre\n\n- un\n  - deux\n\n```go\nconst message = \"une ligne de code assez longue pour être repliée proprement\"\n```\n"
	x := &exchange{question: "Question"}
	x.answer.WriteString(answer)
	m.exchanges = []*exchange{x}
	m.reflow()
	m.viewport.GotoBottom()
	before := ansi.Strip(transcript(m))
	if !strings.Contains(before, "```go") || strings.Count(before, "```") != 2 {
		t.Fatalf("bloc de code absent : %q", before)
	}
	if lipgloss.Width(m.View()) != 60 || lipgloss.Height(m.View()) != 20 {
		t.Fatalf("taille incorrecte à 60 colonnes")
	}
	m.resize(28, 20)
	if lipgloss.Width(m.View()) != 28 || lipgloss.Height(m.View()) != 20 {
		t.Fatalf("taille incorrecte à 28 colonnes")
	}
	got := ansi.Strip(transcript(m))
	if strings.Count(got, "```") != 2 {
		t.Fatalf("bloc de code altéré après redimensionnement : %q", got)
	}
	inBlock, seen := false, false
	for _, line := range strings.Split(got, "\n") {
		switch strings.TrimSpace(line) {
		case "```go":
			inBlock = true
			continue
		case "```":
			if inBlock {
				inBlock = false
				continue
			}
		}
		if inBlock && strings.TrimSpace(line) != "" {
			seen = true
			if !strings.HasPrefix(line, "    ") {
				t.Fatalf("marge de continuation du code absente : %q", line)
			}
		}
	}
	if !seen {
		t.Fatalf("contenu de code absent : %q", got)
	}
	m.resize(60, 20)
	if after := ansi.Strip(transcript(m)); after != before {
		t.Fatalf("rendu différent après retour à la largeur initiale :\n%q\n%q", before, after)
	}
}

func TestTUIMarkdownScrollDuringStream(t *testing.T) {
	fragments := []string{"# Titre\n"}
	for i := range 24 {
		fragments = append(fragments, fmt.Sprintf("- ligne %02d\n", i))
	}
	provider := &streamingProvider{fragments: fragments}
	a, err := agent.New(t.Context(), provider, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "local", Model: "test"}, false)
	m.resize(48, 10)
	m.editor.SetValue("Question")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	for range 19 {
		m.Update(nextTranscriptFragment(m))
	}
	if got := ansi.Strip(transcript(m)); !strings.Contains(got, "- ligne 17") {
		t.Fatalf("suivi initial absent : %q", got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	reading := m.viewport.View()
	if m.viewport.AtBottom() {
		t.Fatal("la page précédente n’a pas remonté le fil")
	}
	for range 6 {
		m.Update(nextTranscriptFragment(m))
	}
	if m.viewport.View() != reading {
		t.Fatal("la lecture a bougé pendant l’arrivée des fragments")
	}
	checkFinalText(t, m, "  - ligne 23")
	if m.viewport.AtBottom() {
		t.Fatal("la fin de génération a ramené en bas")
	}
}

func TestMarkdownRedirectedOutput(t *testing.T) {
	var buf strings.Builder
	out := &terminalText{file: &buf, conversation: initialContext(true)}
	a := testAgent(t, func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "**gras**\n```go\nx := 1\n```\n")
		return err
	})
	if err := out.answer(t.Context(), a, "question", false); err != nil {
		t.Fatal(err)
	}
	want := "Agent: **gras**\n```go\nx := 1\n```\n"
	if buf.String() != want {
		t.Fatalf("sortie redirigée = %q, attendue %q", buf.String(), want)
	}
	if strings.Contains(buf.String(), "\x1b") {
		t.Fatalf("séquence ANSI dans la sortie redirigée : %q", buf.String())
	}
}

func TestCopyMarkdownAnswer(t *testing.T) {
	m, copied := copyPanel(t, "answer", "**gras** et `code`\n```go\n  x := 1\n```", 40, 20)
	view := ansi.Strip(m.viewport.View())
	y := -1
	for i, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "gras et code") {
			y = i
			break
		}
	}
	if y < 0 {
		t.Fatalf("ligne rendue absente : %q", view)
	}
	dragCopy(t, m, image.Pt(0, y), image.Pt(39, y))
	if *copied != "gras et code" {
		t.Fatalf("copie = %q", *copied)
	}
	view = ansi.Strip(m.viewport.View())
	y = -1
	for i, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "x := 1") {
			y = i
			break
		}
	}
	if y < 0 {
		t.Fatalf("ligne de code absente : %q", view)
	}
	dragCopy(t, m, image.Pt(0, y), image.Pt(39, y))
	if *copied != "  x := 1" {
		t.Fatalf("copie du code = %q", *copied)
	}
}
