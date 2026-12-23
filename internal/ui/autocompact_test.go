package ui

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

const autoCompactAnswerDelta = `data: {"type":"response.output_text.delta","delta":"La réponse finale."}` + "\n\n"

func measuredAnswer(occupied int) string {
	// Presque toute l’entrée est en cache. Elle doit tout de même compter.
	return autoCompactAnswerDelta + fmt.Sprintf(`data: {"type":"response.completed","response":{"usage":{"input_tokens":%d,"output_tokens":2,"input_tokens_details":{"cached_tokens":%d}}}}`, occupied-2, occupied-3) + "\n\n"
}

func enableAutoCompact(t *testing.T, m *tui) {
	t.Helper()
	submitModelTest(m, "/autocompact")
	key(m, tea.KeyCtrlY)
	if m.autoCompact != m.agent || m.turn != nil || m.compactConsent != noCompactConsent {
		t.Fatalf("activation sans inférence attendue : %s", m.View())
	}
}

func TestAutoCompactConsent(t *testing.T) {
	tr := &localTransport{window: 8192, streams: []string{measuredAnswer(6144)}}
	m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test"}, false)
	submitModelTest(m, "/autocompact")
	view := strings.Join(strings.Fields(m.View()), " ")
	for _, want := range []string{`Ollama / "test"`, "historique actif entier", "résultats d’outils", "un envoi par tour", "Ctrl+Y pour activer"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q absent de la confirmation : %s", want, view)
		}
	}
	key(m, tea.KeyEnter)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlY, Paste: true})
	m.resize(20, 6)
	key(m, tea.KeyCtrlY)
	if m.autoCompact != nil || m.compactConsent != consentAutoCompact || len(tr.requests) != 0 {
		t.Fatal("accord implicite ou avertissement invisible")
	}
	key(m, tea.KeyEsc)
	if m.compactConsent != noCompactConsent {
		t.Fatal("confirmation encore ouverte après Échap")
	}
	m.resize(80, 24)
	enableAutoCompact(t, m)
	submitModelTest(m, "/clear")
	if m.autoCompact != m.agent {
		t.Fatal("/clear a retiré l’accord")
	}
	submitModelTest(m, "/autocompact")
	finishModelTurn(t, m, "Après désactivation")
	if m.autoCompact != nil || len(tr.requests) != 1 {
		t.Fatal("compactage après désactivation")
	}
}

func TestAutoCompactThreshold(t *testing.T) {
	const missingUsage = autoCompactAnswerDelta + `data: {"type":"response.completed","response":{"usage":{"input_tokens":7000}}}` + "\n\n"
	largeSummary := strings.Replace(measuredAnswer(7100), "La réponse finale.", strings.Repeat("mot ", 7100), 1)
	for _, tc := range []struct {
		name, stream, notice string
		window, calls        int
		enabled              bool
	}{
		{"désactivé", measuredAnswer(6145), "", 8192, 1, false},
		{"sous le seuil arrondi à 75 %", measuredAnswer(6143), "", 8192, 1, true},
		{"juste au seuil", measuredAnswer(6144), autoCompactStarted, 8192, 2, true},
		{"juste au-dessus", measuredAnswer(6145), autoCompactStarted, 8192, 2, true},
		{"fenêtre non divisible par quatre", measuredAnswer(6144), "", 8193, 1, true},
		{"marge exacte", measuredAnswer(3072), autoCompactStarted, 4096, 2, true},
		{"marge insuffisante au seuil", measuredAnswer(3072), "marge inférieure", 4095, 1, true},
		{"marge insuffisante au-dessus", measuredAnswer(3073), "marge inférieure", 4096, 1, true},
		{"fenêtre dépassée", measuredAnswer(8193), "marge inférieure", 8192, 1, true},
		{"mesure absente", missingUsage, "occupation indisponible", 8192, 1, true},
		{"fenêtre inconnue", measuredAnswer(6144), "fenêtre inconnue", 0, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := &localTransport{window: tc.window, streams: []string{tc.stream, largeSummary}}
			m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test"}, false)
			if tc.enabled {
				enableAutoCompact(t, m)
			}
			finishModelTurn(t, m, "Question synthétique")
			if len(tr.requests) != tc.calls || !slices.Equal(tr.lookups, []int{1}) {
				t.Fatalf("%d inférences, mesures de fenêtre après %v", len(tr.requests), tr.lookups)
			}
			x := transcript(m)
			if tc.notice != "" && !strings.Contains(x, tc.notice) || tc.notice == "" && strings.Contains(x, autoCompactSkipped) {
				t.Fatal(x)
			}
			if tc.calls == 2 {
				input := tr.requests[1].Input
				if len(input) != 3 || input[0].Content != "Question synthétique" || input[1].Content != "La réponse finale." || !strings.Contains(input[2].Content, "sans appeler d’outil") {
					t.Fatalf("historique envoyé pour le résumé : %+v", input)
				}
				_, rest, _ := strings.Cut(x, "La réponse finale.")
				if !strings.Contains(rest, autoCompactStarted) || !strings.Contains(rest, compactDone) {
					t.Fatalf("annonce avant la fin du tour ou résultat manquant : %s", x)
				}
				inspection := contextCommand(m.conversation, "/context", nil)
				if len(m.conversation.Messages) != 1 || m.conversation.Estimate != nil ||
					!strings.Contains(inspection, "Résumé généré par Maki") || strings.Contains(inspection, "Question synthétique") {
					t.Fatalf("ancien contexte ou mesures du résumé conservés : %s", inspection)
				}
			}
		})
	}
}

func TestAutoCompactFailed(t *testing.T) {
	const partialSummary = `data: {"type":"response.output_text.delta","delta":"Résumé partiel"}` + "\n\n"
	tr := &localTransport{show: `{"capabilities":["completion"]}`, window: 8192, streams: []string{measuredAnswer(6144), partialSummary, partialSummary}}
	m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test"}, false)
	enableAutoCompact(t, m)
	finishModelTurn(t, m, "Tour à conserver")
	before := m.conversation
	if m.cost.session.inferences != 2 || m.cost.last.inferences != 2 || m.cost.session.label(true) != "Local" {
		t.Fatal(m.cost.detail())
	}
	if len(tr.requests) != 2 || len(before.Messages) != 2 || before.Messages[0].Content != "Tour à conserver" ||
		before.Estimate == nil || !strings.Contains(m.current().notice, "flux interrompu") || strings.Contains(transcript(m), "Résumé partiel") {
		t.Fatalf("contexte perdu ou relance après l’échec du résumé : %s", transcript(m))
	}
	finishModelTurn(t, m, "Tour en échec")
	if len(tr.requests) != 3 || !slices.Equal(tr.lookups, []int{1}) || m.conversation != before {
		t.Fatal("le tour en échec a été compacté ou mémorisé")
	}
}

func TestAutoCompactNotTransferred(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "")
	tr := &localTransport{window: 8192, streams: []string{measuredAnswer(6144), compactStream}}
	m := newTUI(t.Context(), readAgent(t, "ollama", &localTransport{}), SessionInfo{Provider: "ollama", Model: "test"}, false)
	enableAutoCompact(t, m)
	m.selection = &selection{provider: "omlx", chosen: "test"}
	m.applySelection(readAgent(t, "omlx", tr))
	if m.autoCompact != nil || !strings.Contains(transcript(m), autoCompactDeactivated) {
		t.Fatal("accord transféré au nouveau fournisseur")
	}
	finishModelTurn(t, m, "Nouveau destinataire")
	if len(tr.requests) != 1 {
		t.Fatal("envoi automatique au nouveau fournisseur")
	}
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)
	if len(tr.requests) != 2 || m.autoCompact != nil {
		t.Fatal("compactage manuel indisponible ou accord implicite")
	}
}

type interruptibleCompactBackend struct {
	chatFunc
}

func (interruptibleCompactBackend) ContextWindow(context.Context, string) *int {
	window := 8192
	return &window
}

func (p interruptibleCompactBackend) Chat(ctx context.Context, model string, prompt agent.Prompt, w io.Writer) (agent.Usage, error) {
	input, output := 6142, 2
	_, err := p.chatFunc.Chat(ctx, model, prompt, w)
	return agent.Usage{Input: &input, Output: &output}, err
}

func TestAutoCompactInterrupted(t *testing.T) {
	started := make(chan struct{})
	calls := 0
	p := interruptibleCompactBackend{func(ctx context.Context, w io.Writer) error {
		calls++
		if calls == 1 {
			_, err := io.WriteString(w, "Réponse finale")
			return err
		}
		if _, err := io.WriteString(w, "Résumé partiel"); err != nil {
			return err
		}
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test"}, false)
	enableAutoCompact(t, m)
	submitModelTest(m, "Dernier tour")
	for m.turn != nil && !m.turn.compact {
		m.Update(m.turn.next())
	}
	if m.turn == nil || !strings.Contains(transcript(m), autoCompactStarted) {
		t.Fatal("compactage automatique non annoncé")
	}
	defer m.turn.cancel()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("compactage non démarré")
	}
	before, footer := m.conversation, m.footer()
	key(m, tea.KeyEsc)
	finishCompact(t, m)
	submitModelTest(m, "/context")
	if calls != 2 || m.turn != nil || m.conversation != before || m.footer() != footer || m.current().notice != "Compactage interrompu." ||
		!strings.Contains(m.inspection, "Dernier tour") || !strings.Contains(m.inspection, "Réponse finale") || strings.Contains(m.inspection, "Résumé partiel") {
		t.Fatalf("%d envois, contexte : %s", calls, m.inspection)
	}
}

func TestAutoCompactText(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		tr := &localTransport{window: 8192, streams: []string{measuredAnswer(6144), measuredAnswer(6144), compactStream, measuredAnswer(6144)}}
		a := readAgent(t, "ollama", tr)
		var output strings.Builder
		out := &terminalText{file: &output, conversation: initialContext(true), session: SessionInfo{Provider: "ollama", Model: "test"}}
		input := "/autocompact\nnon\nQ1\n/autocompact\noui\nQ2\n/context\n/autocompact\nQ3\n/quit\n"
		if err := out.runText(t.Context(), a, strings.NewReader(input), buffered); err != nil {
			t.Fatal(err)
		}
		if len(tr.requests) != 4 || !slices.Equal(tr.lookups, []int{1, 2, 4}) || strings.Count(output.String(), autoCompactStarted) != 1 {
			t.Fatalf("%d inférences, fenêtres : %v, sortie : %s", len(tr.requests), tr.lookups, output.String())
		}
		_, rest, _ := strings.Cut(output.String(), "Agent : La réponse finale.\n")
		_, rest, _ = strings.Cut(rest, "Agent : La réponse finale.\n")
		_, rest, announced := strings.Cut(rest, autoCompactStarted)
		if !announced || !strings.Contains(rest, "Résumé généré par Maki (/compact) :\nRésumé de l’essai.") ||
			len(tr.requests[3].Input) != 2 || tr.requests[3].Input[0].Role != "assistant" || tr.requests[3].Input[1].Content != "Q3" {
			t.Fatalf("ordre, résumé ou reprise : %s", output.String())
		}
	}
}
