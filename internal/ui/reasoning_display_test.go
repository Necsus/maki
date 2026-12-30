package ui

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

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
	if !strings.Contains(view, "Réflexion") || !strings.Contains(view, "PENSEE_AVANT") ||
		!strings.Contains(view, "PENSEE_ENTRE") || !strings.Contains(view, "Réponse finale") ||
		strings.Index(view, "Réflexion") > strings.Index(view, "Réponse finale") {
		t.Fatalf("bloc de réflexion absent ou confondu avec la réponse : %q", view)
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
	if len(m.exchanges) != 0 || strings.Contains(transcript(m), "Réflexion") {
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
	if !strings.Contains(view, "Réflexion") || !strings.Contains(view, "réflexion tronquée") || !strings.Contains(view, "fin") {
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
	if strings.ContainsAny(view, "\x1b\x00\x07") || !strings.Contains(view, "début[2J") ||
		!strings.Contains(view, "Réflexion") || !strings.Contains(view, "RÉPONSE") ||
		strings.Index(view, "Réflexion") > strings.Index(view, "RÉPONSE") {
		t.Fatalf("échappement ou séparation incorrecte : %q", view)
	}
	for i, line := range strings.Split(view, "\n") {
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
		if !strings.Contains(rendered, m.styles.gray.paint("Réflexion")) ||
			strings.Contains(rendered, m.styles.gray.paint("RÉPONSE")) {
			t.Fatalf("styles de réflexion et de réponse confondus : %q", rendered)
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
	if !strings.Contains(view, "Réflexion") || !strings.Contains(view, "réflexion partielle") ||
		!strings.Contains(view, "Generation interrupted.") || strings.Contains(view, "tardive") {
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
