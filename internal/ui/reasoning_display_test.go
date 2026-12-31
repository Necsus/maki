package ui

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

type reasoningDisplayProvider struct {
	chats   []func(context.Context, io.Writer) (agent.Usage, error)
	prompts []agent.Prompt
}

func (p *reasoningDisplayProvider) CheckModel(context.Context, string) (agent.ModelCapabilities, error) {
	return agent.ModelCapabilities{}, nil
}

func (p *reasoningDisplayProvider) Chat(ctx context.Context, _ string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	p.prompts = append(p.prompts, prompt)
	if len(p.chats) == 0 {
		return agent.Usage{}, nil
	}
	chat := p.chats[0]
	p.chats = p.chats[1:]
	return chat(ctx, out)
}

func newReasoningDisplayTUI(t *testing.T, p *reasoningDisplayProvider, color bool, width, height int) *tui {
	t.Helper()
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "local", Model: "test"}, color)
	m.resize(width, height)
	return m
}

func testUsage(input, output int) agent.Usage {
	return agent.Usage{Input: &input, Output: &output}
}

func thinRuleLines(lines []string, width int) []int {
	rule := strings.Repeat("─", width)
	var found []int
	for i, line := range lines {
		if strings.TrimSpace(line) == rule {
			found = append(found, i)
		}
	}
	return found
}

func lineContaining(lines []string, text string) int {
	for i, line := range lines {
		if strings.Contains(line, text) {
			return i
		}
	}
	return -1
}

func TestTUIReasoningBlockSeparateAndPersistent(t *testing.T) {
	p := &reasoningDisplayProvider{chats: []func(context.Context, io.Writer) (agent.Usage, error){
		func(ctx context.Context, w io.Writer) (agent.Usage, error) {
			if err := agent.WriteReasoning(ctx, "PENSEE_AVANT\n"); err != nil {
				return agent.Usage{}, err
			}
			if _, err := io.WriteString(w, "Réponse "); err != nil {
				return agent.Usage{}, err
			}
			if err := agent.WriteReasoning(ctx, "PENSEE_ENTRE"); err != nil {
				return agent.Usage{}, err
			}
			_, err := io.WriteString(w, "finale")
			return agent.Usage{}, err
		},
	}}
	m := newReasoningDisplayTUI(t, p, false, 80, 24)
	finishModelTurn(t, m, "Question")
	x := m.current()
	if x.reasoning.String() != "PENSEE_AVANT\nPENSEE_ENTRE" || x.answer.String() != "Réponse finale" {
		t.Fatalf("réflexion %q, réponse %q", x.reasoning.String(), x.answer.String())
	}
	if len(m.conversation.Messages) != 2 || m.conversation.Messages[1].Content != "Réponse finale" {
		t.Fatalf("conversation : %+v", m.conversation.Messages)
	}
	view := transcript(m)
	lines := strings.Split(view, "\n")
	rules := thinRuleLines(lines, 76)
	before, between, answer := lineContaining(lines, "PENSEE_AVANT"), lineContaining(lines, "PENSEE_ENTRE"), lineContaining(lines, "Réponse finale")
	question := lineContaining(lines, "▌ Question")
	if strings.Contains(view, "Réflexion") || len(rules) != 2 ||
		!(rules[0] < before && before < between && between < rules[1] && rules[1] < answer) ||
		question < 0 || rules[0] != question+2 || answer != rules[1]+1 {
		t.Fatalf("cadre, séparation ou espacement de la réflexion incorrects : %q", view)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "PENSEE") {
		t.Fatalf("réflexion dans /context : %q", m.inspection)
	}
	key(m, tea.KeyEsc)
	exported, err := buildContextExport(m.conversation, nil)
	if err != nil || strings.Contains(string(exported), "PENSEE") {
		t.Fatalf("réflexion exportée : %v\n%s", err, exported)
	}
	submitModelTest(m, "/clear")
	if len(m.exchanges) != 1 || !m.exchanges[0].local || strings.Contains(transcript(m), "PENSEE") {
		t.Fatalf("réflexion conservée après /clear : %q", transcript(m))
	}
}

func TestTUIReasoningNotResentAndMeasuresUnchanged(t *testing.T) {
	p := &reasoningDisplayProvider{chats: []func(context.Context, io.Writer) (agent.Usage, error){
		func(ctx context.Context, w io.Writer) (agent.Usage, error) {
			if err := agent.WriteReasoning(ctx, "SECRET_PENSEE"); err != nil {
				return agent.Usage{}, err
			}
			_, err := io.WriteString(w, "visible")
			return testUsage(10, 5), err
		},
		func(_ context.Context, w io.Writer) (agent.Usage, error) {
			_, err := io.WriteString(w, "suite")
			return testUsage(12, 3), err
		},
	}}
	m := newReasoningDisplayTUI(t, p, false, 80, 24)
	finishModelTurn(t, m, "Q1")
	finishModelTurn(t, m, "Q2")
	if len(p.prompts) != 2 {
		t.Fatalf("requêtes : %d", len(p.prompts))
	}
	messages := p.prompts[1].Messages
	if len(messages) != 3 || messages[1].Role != "assistant" || messages[1].Content != "visible" {
		t.Fatalf("contexte de la requête suivante : %+v", messages)
	}
	for _, message := range messages {
		if strings.Contains(message.Content, "SECRET_PENSEE") {
			t.Fatalf("réflexion renvoyée : %+v", messages)
		}
	}
	if m.usage.input.value != 22 || m.usage.output.value != 8 || m.usage.inferences != 2 {
		t.Fatalf("mesures modifiées : %+v", m.usage)
	}
	exported, err := buildContextExport(m.conversation, nil)
	if err != nil || strings.Contains(string(exported), "SECRET_PENSEE") {
		t.Fatalf("réflexion exportée : %v\n%s", err, exported)
	}
}

func TestTUIReasoningTruncationVisible(t *testing.T) {
	p := &reasoningDisplayProvider{chats: []func(context.Context, io.Writer) (agent.Usage, error){
		func(ctx context.Context, w io.Writer) (agent.Usage, error) {
			for range 130 {
				if err := agent.WriteReasoning(ctx, strings.Repeat("a", 1024)); err != nil {
					return agent.Usage{}, err
				}
			}
			_, err := io.WriteString(w, "fin")
			return agent.Usage{}, err
		},
	}}
	m := newReasoningDisplayTUI(t, p, false, 80, 24)
	finishModelTurn(t, m, "Question")
	x := m.current()
	if x.reasoning.Len() != maxReasoningDisplay || !x.reasoningTruncated || x.answer.String() != "fin" {
		t.Fatalf("réflexion %d octets, tronquée=%t, réponse %q", x.reasoning.Len(), x.reasoningTruncated, x.answer.String())
	}
	view := transcript(m)
	lines := strings.Split(view, "\n")
	rules := thinRuleLines(lines, 76)
	truncated, answer := lineContaining(lines, "réflexion tronquée"), lineContaining(lines, "fin")
	if strings.Contains(view, "Réflexion") || len(rules) != 2 ||
		!(rules[0] < truncated && truncated < rules[1] && rules[1] < answer) {
		t.Fatalf("troncature ou réponse non signalée : %q", view[max(0, len(view)-300):])
	}
}

func TestTUIReasoningEscapedNarrowAndNoColor(t *testing.T) {
	chat := func(ctx context.Context, w io.Writer) (agent.Usage, error) {
		if err := agent.WriteReasoning(ctx, "début\x1b[2J\x00\x07\n"+strings.Repeat("mot ", 20)); err != nil {
			return agent.Usage{}, err
		}
		_, err := io.WriteString(w, "RÉPONSE")
		return agent.Usage{}, err
	}
	p := &reasoningDisplayProvider{chats: []func(context.Context, io.Writer) (agent.Usage, error){chat}}
	m := newReasoningDisplayTUI(t, p, false, 20, 16)
	finishModelTurn(t, m, "Question")
	view := transcript(m)
	lines := strings.Split(view, "\n")
	rules := thinRuleLines(lines, 16)
	body, answer := lineContaining(lines, "début[2J"), lineContaining(lines, "RÉPONSE")
	if strings.ContainsAny(view, "\x1b\x00\x07") || strings.Contains(view, "Réflexion") ||
		len(rules) != 2 || !(rules[0] < body && body < rules[1] && rules[1] < answer) {
		t.Fatalf("échappement ou séparation incorrecte : %q", view)
	}
	for i, line := range lines {
		if lipgloss.Width(line) > m.width {
			t.Fatalf("ligne %d trop large (%d > %d) : %q", i, lipgloss.Width(line), m.width, line)
		}
	}

	t.Run("style avec couleur", func(t *testing.T) {
		defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
		lipgloss.SetColorProfile(0)
		p := &reasoningDisplayProvider{chats: []func(context.Context, io.Writer) (agent.Usage, error){chat}}
		m := newReasoningDisplayTUI(t, p, true, 80, 24)
		finishModelTurn(t, m, "Question")
		rendered := m.response(m.current())
		plainRendered := ansi.Strip(rendered)
		lines := strings.Split(strings.TrimRight(plainRendered, "\n"), "\n")
		answerLine := lineContaining(lines, "RÉPONSE")
		if strings.Contains(rendered, "Réflexion") || strings.Contains(rendered, "─") ||
			!strings.Contains(rendered, m.styles.gray.paint("début[2J")) ||
			strings.Contains(rendered, m.styles.gray.paint("RÉPONSE")) ||
			answerLine < 1 || strings.TrimSpace(lines[answerLine-1]) != "" {
			t.Fatalf("styles, espacement ou séparation de la réflexion incorrects : %q", rendered)
		}
	})
}

func TestTUIReasoningInterrupt(t *testing.T) {
	started := make(chan struct{})
	a := testAgent(t, func(ctx context.Context, w io.Writer) error {
		if err := agent.WriteReasoning(ctx, "réflexion partielle"); err != nil {
			return err
		}
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	m := newTUI(t.Context(), a, SessionInfo{Provider: "local", Model: "test"}, false)
	m.resize(80, 24)
	m.editor.SetValue("Question")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(nextTranscriptFragment(m))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("la réflexion n’a pas été livrée")
	}
	key(m, tea.KeyEsc)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	view := transcript(m)
	lines := strings.Split(view, "\n")
	rules := thinRuleLines(lines, 76)
	body, interrupted := lineContaining(lines, "réflexion partielle"), lineContaining(lines, "Generation interrupted.")
	if strings.Contains(view, "Réflexion") || len(rules) != 2 ||
		!(rules[0] < body && body < rules[1] && rules[1] < interrupted) || strings.Contains(view, "tardive") {
		t.Fatalf("interruption incorrecte : %q", view)
	}
	if len(m.conversation.Messages) != 0 {
		t.Fatalf("tour incomplet conservé : %+v", m.conversation.Messages)
	}
}

func TestTextModeReasoningNotDisplayed(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		var buf strings.Builder
		out := &terminalText{file: &buf}
		a := testAgent(t, func(ctx context.Context, w io.Writer) error {
			if err := agent.WriteReasoning(ctx, "PENSEE_TEXTE"); err != nil {
				return err
			}
			_, err := io.WriteString(w, "visible")
			return err
		})
		if err := out.answer(t.Context(), a, "question", buffered); err != nil {
			t.Fatal(err)
		}
		if buf.String() != "Agent: visible\n" || strings.Contains(buf.String(), "PENSEE_TEXTE") {
			t.Fatalf("mode buffered=%t : %q", buffered, buf.String())
		}
	}
}
