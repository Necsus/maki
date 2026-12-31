package ui

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

type contextProvider struct {
	chatFunc
	inputs  [][]agent.Message
	waiting chan struct{}
}

func (p *contextProvider) Chat(ctx context.Context, _ string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	p.inputs = append(p.inputs, slices.Clone(prompt.Messages))
	q := prompt.Messages[len(prompt.Messages)-1].Content
	if q == "refus" {
		return agent.Usage{}, errors.New("contexte trop long")
	}
	if q == "avant" {
		close(p.waiting)
	} else {
		if _, err := io.WriteString(out, " Bon\njour \x1b[2J"); err != nil {
			return agent.Usage{}, err
		}
	}
	if q == "avant" || q == "après" {
		<-ctx.Done()
		return agent.Usage{}, ctx.Err()
	}
	if q == "sans mesures" {
		return agent.Usage{}, nil
	}
	input, output, cached := 12400, 842, 10240
	return agent.Usage{Input: &input, Output: &output, Cached: &cached}, nil
}

func contextAgent(t *testing.T) (*agent.Agent, *contextProvider) {
	t.Helper()
	p := &contextProvider{waiting: make(chan struct{})}
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	return a, p
}

func TestContextTUI(t *testing.T) {
	for _, provider := range []string{"ollama", "omlx", "openai"} {
		t.Run(provider, func(t *testing.T) {
			checkContextTUI(t, SessionInfo{Provider: provider, Model: "test", Profile: "default"})
		})
	}
}

func checkContextTUI(t *testing.T, session SessionInfo) {
	t.Helper()
	a, p := contextAgent(t)
	m := newTUI(t.Context(), a, session, false)
	if m.conversation == nil {
		t.Fatal("contexte interactif désactivé")
	}
	send := func(q string) {
		m.editor.SetValue(q)
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	}
	send("/context")
	if m.turn != nil || !strings.Contains(m.inspection, "Maki instructions:\n"+agent.SystemInstructions) || !strings.Contains(m.View(), "No messages in memory.") {
		t.Fatal("inspection initiale incorrecte")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if strings.Contains(m.View(), "No messages in memory.") {
		t.Fatal("inspection toujours visible")
	}
	send("  Q1\n suite ")
	m.Update(m.turn.next())
	if !strings.Contains(m.View(), "Bon") || len(m.conversation.Messages) != 0 {
		t.Fatal("le premier fragment doit être visible, mais non mémorisé")
	}
	m.Update(nextTranscriptFragment(m))
	const stats = "↑ 12.4k  ↓ 842  ◈ 10.2k  Cache 82.6%  Context ≈13.2k"
	if !strings.HasSuffix(m.footer(), stats) || lipgloss.Width(m.footer()) != m.width {
		t.Fatal(m.footer())
	}
	checkFailedTurns(t, m, p, send)
	send("/context")
	if m.turn != nil || len(p.inputs) != 5 || strings.ContainsAny(m.inspection, "\x1b") || !strings.Contains(m.inspection, "user:\n  Q1\n suite \n\nassistant:\n Bon\njour [2J") {
		t.Fatalf("inspection incorrecte : %q", m.inspection)
	}
	if strings.Contains(m.inspection, "Estimated context") || strings.Contains(m.inspection, "Input:") || strings.Contains(m.inspection, "Cached:") {
		t.Fatalf("mesures encore dans /context plein écran : %q", m.inspection)
	}
	send("/stats")
	if !strings.Contains(m.inspection, "Current occupancy: 13242 tokens · Window: — · Usage: — · Estimated remaining: —") ||
		!strings.Contains(m.inspection, "Last inference") ||
		!strings.Contains(m.inspection, "  Input: 12400   Output: 842") {
		t.Fatalf("mesures absentes de /stats : %s", m.inspection)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	for _, width := range []int{8, 24, 36, 80} {
		m.resize(width, 12)
		if lipgloss.Width(m.View()) != width || lipgloss.Height(m.View()) != 12 {
			t.Fatalf("inspection à %d colonnes : %q", width, m.View())
		}
	}
	send("sans mesures")
	m.Update(m.turn.next())
	m.Update(nextTranscriptFragment(m))
	want := []agent.Message{{Role: "user", Content: "  Q1\n suite "}, {Role: "assistant", Content: " Bon\njour \x1b[2J"}, {Role: "user", Content: "sans mesures"}}
	if !slices.Equal(p.inputs[5], want) || !strings.HasSuffix(m.footer(), emptyStats) {
		t.Fatalf("reprise : %#v, %q", p.inputs[5], m.footer())
	}
	send("/clear")
	if len(m.conversation.Messages) != 0 || m.turn != nil || len(m.exchanges) != 1 || !m.exchanges[0].local ||
		!strings.Contains(transcript(m), "Memory only") || strings.Contains(transcript(m), "Q1") ||
		m.conversation.Estimate != nil || !strings.HasSuffix(m.footer(), emptyStats) {
		t.Fatal("réinitialisation incorrecte")
	}
	send("Q4")
	m.Update(m.turn.next())
	m.Update(nextTranscriptFragment(m))
	if len(p.inputs) != 7 || len(p.inputs[6]) != 1 || p.inputs[6][0].Content != "Q4" {
		t.Fatalf("historique après /clear : %#v", p.inputs)
	}
	other := newTUI(t.Context(), a, session, false)
	if len(other.conversation.Messages) != 0 || other.conversation.Usage.Input != nil {
		t.Fatal("contexte partagé entre deux sessions")
	}
}

func checkFailedTurns(t *testing.T, m *tui, p *contextProvider, send func(string)) {
	t.Helper()
	previous, footer := m.conversation, m.footer()
	for _, q := range []string{"avant", "après", "tardive", "refus"} {
		send(q)
		switch q {
		case "avant":
			select {
			case <-p.waiting:
			case <-time.After(3 * time.Second):
				t.Fatal("le fournisseur n’a pas démarré")
			}
			m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		case "après":
			m.Update(m.turn.next())
			m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		case "tardive":
			m.Update(m.turn.next())
		}
		end := nextTranscriptFragment(m)
		if q == "tardive" {
			// Le fournisseur a fini, mais la TUI n’a pas encore accepté le tour.
			m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		}
		m.Update(end)
		if m.turn != nil || m.conversation != previous || m.footer() != footer {
			t.Fatalf("%s : contexte modifié", q)
		}
	}
}

func TestContextText(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		a, p := contextAgent(t)
		var output strings.Builder
		out := &terminalText{file: &output, conversation: initialContext(true)}
		input := "  Q1  \nrefus\n/context\n/model\n/provider\nQ3\n/clear\n/context\nQ4\n/quit\n"
		if err := out.runText(t.Context(), a, strings.NewReader(input), buffered); err != nil {
			t.Fatal(err)
		}
		text := output.String()
		if !strings.HasPrefix(text, "Me: ") || strings.Contains(text, "Provider") {
			t.Fatalf("accueil inattendu en mode texte : %q", text)
		}
		for _, want := range []string{"contexte trop long", "Input: 12400   Output: 842\nCached: 10240   Cache rate: 82.6%   Uncached: 2160", "user:\n  Q1  ", "No messages in memory.", "available in full-screen mode"} {
			if !strings.Contains(text, want) || strings.Contains(text, "\x1b") {
				t.Fatalf("sortie : %q", text)
			}
		}
		if len(p.inputs) != 4 || len(p.inputs[2]) != 3 || p.inputs[2][0].Content != "  Q1  " || p.inputs[2][2].Content != "Q3" || len(p.inputs[3]) != 1 {
			t.Fatalf("commandes ou tour échoué transmis : %#v", p.inputs)
		}
	}
}

func TestCommandColors(t *testing.T) {
	const trueColor = 0 // termenv.TrueColor
	const lavender = "\x1b[38;2;196;167;231m"
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(trueColor)

	a, p := contextAgent(t)
	var output strings.Builder
	out := &terminalText{file: &output, color: "\x1b[32m", conversation: initialContext(true)}
	if err := out.runText(t.Context(), a, strings.NewReader("/context\n/clear\nQ1\n"), true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{lavender + "Maki instructions:", "No messages in memory.\x1b[0m\nMe: ", lavender + "Context cleared. This session is not recorded; nothing can be resumed from disk.\x1b[0m\nMe: ", "\x1b[32mAgent: "} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("sortie texte : %q", output.String())
		}
	}
	if len(p.inputs) != 1 || len(p.inputs[0]) != 1 || p.inputs[0][0].Content != "Q1" {
		t.Fatalf("envoi inattendu : %#v", p.inputs)
	}

	m := newTUI(t.Context(), a, SessionInfo{Provider: "openai", Model: "test", Profile: "default"}, true)
	welcome := m.viewport.View()
	for _, want := range []string{
		"\x1b[38;2;250;128;114m ███", "\x1b[38;2;144;144;144m Provider",
		"\x1b[38;2;105;181;120mOpenAI", lavender + " /context",
	} {
		if !strings.Contains(welcome, want) {
			t.Fatalf("couleur absente %q : %q", want, welcome)
		}
	}
	m.editor.SetValue("/context")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.View(), "\x1b[38;2;250;128;114mSYSTEM · Maki instructions\x1b[0m") || strings.Contains(m.inspection, "\x1b") {
		t.Fatalf("inspection : %q", m.View())
	}
	m.editor.SetValue("/clear")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.resize(60, 16)
	if got := transcript(m); !strings.Contains(got, lavender+" /clear") || m.inspection != "" {
		t.Fatalf("retour à l’accueil : %q", got)
	}
}

func TestContextRoles(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(0) // termenv.TrueColor
	p := newPalette(true)
	c := &agent.Conversation{Messages: []agent.Message{
		{Role: "user", Content: "Une question"},
		{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{{
			Call:   agent.ToolCall{Name: "read", CallID: "c1", Arguments: `{"path":"a  b.txt"}`},
			Output: "ASSISTANT\n\x1b[31mtexte fictif",
		}}}},
		{Role: "assistant", Content: "Une réponse"},
	}}
	blocks := contextBlocks(c, []agent.ToolDefinition{{Name: "read", Description: "Lire"}})
	view, _ := p.contextView(blocks, 80)
	for _, want := range []string{
		p.gray.paint("Last successful turn (tokens)"),
		p.salmon.paint("SYSTEM · Maki instructions"),
		p.salmon.paint("TOOLS · Tool available on the next request") + "\n" + p.salmon.paint("│") + " read: Lire",
		"\x1b[38;2;137;180;250mUSER\x1b[0m\n" + p.blue.paint("│") + " Une question",
		p.command.paint(`TOOL CALL · "read" ("c1")`) + "\n" + p.command.paint("│") + ` "{\"path\":\"a  b.txt\"}"`,
		"\x1b[38;2;229;192;123mTOOL RESULT · \"read\" (\"c1\")\x1b[0m\n" + p.yellow.paint("│") + " ASSISTANT\n" + p.yellow.paint("│") + " [31mtexte fictif",
		p.green.paint("ASSISTANT") + "\n" + p.green.paint("│") + " Une réponse",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q absent du contexte : %q", want, view)
		}
	}
	if strings.Contains(view, "\x1b[31m") || strings.Count(view, p.green.paint("ASSISTANT")) != 1 {
		t.Fatal("le contenu d’un résultat a modifié la présentation")
	}
	for _, width := range []int{1, 4, 17, 80} {
		view, _ := p.contextView(blocks, width)
		if plain, _ := (palette{}).contextView(blocks, width); plain != ansi.Strip(view) || lipgloss.Width(view) > width {
			t.Fatalf("affichage différent sans couleur ou trop large à %d colonnes : %q", width, view)
		}
	}
}

func TestContextInspectionReflow(t *testing.T) {
	a, _ := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test"}, false)
	m.styles = palette{blue: "34", command: "35"}
	m.conversation.Messages = []agent.Message{{Role: "user", Content: "premier deuxième troisième"}}
	submitModelTest(m, "/context")
	m.resize(12, 24)
	if got := transcript(m); !strings.Contains(got, "\x1b[34m│\x1b[0m premier\n\x1b[34m│\x1b[0m deuxième\n\x1b[34m│\x1b[0m troisième") {
		t.Fatalf("barres absentes après repli : %q", got)
	}
	submitModelTest(m, "/permissions")
	if got := transcript(m); strings.Contains(got, "premier") || !strings.Contains(got, "\x1b[35mTool") {
		t.Fatalf("contexte encore affiché dans /permissions : %q", got)
	}
	submitModelTest(m, "/context")
	submitModelTest(m, "/clear")
	if m.inspectedContext != nil || m.inspection != "" {
		t.Fatal("inspection conservée après /clear")
	}
}

func TestIndependentText(t *testing.T) {
	a, p := contextAgent(t)
	out := &terminalText{file: io.Discard, conversation: initialContext(false)}
	questions := []string{"Q1", "Q2", "/context", "/clear", "/tools", "/compact", "/autocompact", "/provider", "/model"}
	if err := out.runText(t.Context(), a, strings.NewReader(strings.Join(questions, "\n")), false); err != nil {
		t.Fatal(err)
	}
	if len(p.inputs) != len(questions) || out.conversation != nil {
		t.Fatalf("entrée redirigée traitée comme interactive : %#v", p.inputs)
	}
	for i, q := range questions {
		if len(p.inputs[i]) != 1 || p.inputs[i][0] != (agent.Message{Role: "user", Content: q}) {
			t.Fatalf("question non indépendante : %#v", p.inputs[i])
		}
	}
}

func TestContextOutputFailure(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		a, p := contextAgent(t)
		out := &terminalText{file: io.Discard, conversation: &agent.Conversation{}}
		if err := out.answer(t.Context(), a, "Q1", buffered); err != nil {
			t.Fatal(err)
		}
		before := out.conversation
		out.file = frameWriter(func([]byte) (int, error) { return 0, io.ErrClosedPipe })
		if err := out.answer(t.Context(), a, "Q2", buffered); !errors.Is(err, io.ErrClosedPipe) || out.conversation != before {
			t.Fatalf("erreur d’écriture : %v, contexte %+v", err, out.conversation)
		}
		out.file = io.Discard
		if err := out.answer(t.Context(), a, "Q3", buffered); err != nil {
			t.Fatal(err)
		}
		if len(p.inputs) != 3 || len(p.inputs[2]) != 3 || !slices.Equal(p.inputs[2][:2], before.Messages) || p.inputs[2][2].Content != "Q3" {
			t.Fatalf("reprise après erreur d’écriture : %#v", p.inputs)
		}
	}
}

const emptyStats = "↑ —  ↓ —  ◈ —  Cache —  Context —"

func TestContextIndicators(t *testing.T) {
	zero, ten := 0, 10
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	c := m.conversation
	c.Messages = []agent.Message{{Role: "user", Content: "Q"}}
	c.Usage = agent.Usage{Input: &ten, Cached: &zero}
	c.Estimate = &agent.Estimate{Window: &ten}
	if !strings.HasSuffix(m.footer(), "↑ 10  ↓ —  ◈ 0  Cache 0.0%  Context —") {
		t.Fatal(m.footer())
	}
	c.Usage = agent.Usage{Input: &zero, Output: &zero, Cached: &zero}
	c.Estimate.Occupied = &zero
	if !strings.HasSuffix(m.footer(), "↑ 0  ↓ 0  ◈ 0  Cache —  Context ≈0 0.0%") ||
		!strings.Contains(contextCommand(c, "/context", nil), "Uncached: 0") {
		t.Fatal(m.footer())
	}
	c.Usage = agent.Usage{Input: &ten, Output: &ten}
	twenty := 20
	c.Estimate.Occupied = &twenty
	detail := contextCommand(c, "/context", nil)
	if !strings.HasSuffix(m.footer(), "Cache —  Context ≈20 200.0% !") ||
		!strings.Contains(detail, "Uncached: —") || !strings.Contains(detail, "Estimated overflow: 10") || strings.Contains(detail, "Estimated remaining") {
		t.Fatalf("%s\n%s", m.footer(), detail)
	}
}
