package ui

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/provider/responses"
)

const compactStream = `data: {"type":"response.output_text.delta","delta":"Résumé de l’essai."}` + "\n\n" +
	`data: {"type":"response.completed","response":{"usage":{"input_tokens":777,"output_tokens":8}}}` + "\n\n"

func finishCompact(t *testing.T, m *tui) {
	t.Helper()
	if m.turn == nil || !m.turn.compact {
		t.Fatal("le compactage n’a pas démarré")
	}
	defer m.turn.cancel()
	end := nextTranscriptFragment(m)
	if !end.done {
		t.Fatal("le compactage a publié un fragment ou demandé une lecture")
	}
	m.Update(end)
}

func TestCompactConfirmation(t *testing.T) {
	a, p := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{Provider: "openai", Model: "test", Profile: "default"}, false)
	submitModelTest(m, "/compact")
	if m.compactConsent != noCompactConsent || m.turn != nil || len(p.inputs) != 0 || !strings.Contains(m.current().question, compactEmpty) {
		t.Fatal("compactage sans historique")
	}
	finishModelTurn(t, m, "Garde le mot coquelicot.")
	before := m.conversation
	submitModelTest(m, "/compact")
	view := strings.Join(strings.Fields(m.View()), " ")
	for _, want := range []string{`OpenAI / "test" (profil "default")`, "historique actif entier sera transmis", "omettre ou déformer", "Ctrl+Y", "Échap"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q absent de la confirmation : %s", want, m.View())
		}
	}
	key(m, tea.KeyEnter)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlY, Paste: true})
	m.resize(20, 6)
	key(m, tea.KeyCtrlY)
	if m.compactConsent != consentManualCompact || m.turn != nil || len(p.inputs) != 1 {
		t.Fatal("envoi sans avertissement visible ni accord explicite")
	}
	key(m, tea.KeyEsc)
	if m.compactConsent != noCompactConsent || m.turn != nil || m.conversation != before {
		t.Fatal("contexte modifié malgré l’annulation")
	}
}

func TestCompactFailedStreamKeepsContext(t *testing.T) {
	const partial = `data: {"type":"response.output_text.delta","delta":"fragment à jeter"}` + "\n\n"
	for _, tc := range []struct{ name, stream, notice string }{
		{"vide", `data: {"type":"response.completed"}` + "\n\n", "réponse vide"},
		{"outil", partial + readStream, "Le compactage n’exécute pas d’outil."},
		{"flux interrompu", partial, "flux interrompu avant confirmation"},
		{"fenêtre dépassée", `data: {"type":"response.failed","response":{"error":{"code":"context_length_exceeded"}}}` + "\n\n", "fenêtre de contexte dépassée"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := &localTransport{streams: []string{compactStream, tc.stream}}
			m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test"}, false)
			finishModelTurn(t, m, "Ancienne question")
			before, footer := m.conversation, m.footer()
			submitModelTest(m, "/compact")
			key(m, tea.KeyCtrlY)
			finishCompact(t, m)
			if text := transcript(m); len(tr.requests) != 2 || !slices.Equal(tr.lookups, []int{1}) || m.conversation != before || m.footer() != footer ||
				!strings.Contains(text, tc.notice) || strings.Contains(text, "fragment à jeter") {
				t.Fatalf("requêtes : %d, fenêtres : %v, fil : %q, pied : %q", len(tr.requests), tr.lookups, text, m.footer())
			}
		})
	}
}

func TestCompactInterrupted(t *testing.T) {
	started := make(chan struct{})
	calls := 0
	a := testAgent(t, func(ctx context.Context, w io.Writer) error {
		calls++
		if calls == 1 {
			_, err := io.WriteString(w, "Réponse initiale")
			return err
		}
		if _, err := io.WriteString(w, "Résumé partiel"); err != nil {
			return err
		}
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test"}, false)
	finishModelTurn(t, m, "Question initiale")
	before, footer := m.conversation, m.footer()
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	if m.turn == nil {
		t.Fatal("compactage non démarré")
	}
	select {
	case <-started:
	case msg := <-m.turn.fragments:
		t.Fatalf("compactage terminé ou fragment publié avant interruption : %+v", msg)
	case <-time.After(3 * time.Second):
		m.turn.cancel()
		t.Fatal("le fournisseur n’a pas démarré")
	}
	key(m, tea.KeyEsc)
	finishCompact(t, m)
	if calls != 2 || m.conversation != before || m.footer() != footer || m.current().notice != "Compactage interrompu." {
		t.Fatal("ancien contexte ou mesures perdus à l’interruption")
	}
}

func TestCompactText(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		tr := &localTransport{streams: []string{plainStream, compactStream, plainStream}}
		a := readAgent(t, "ollama", tr)
		var output strings.Builder
		out := &terminalText{file: &output, conversation: initialContext(true), session: SessionInfo{Provider: "ollama", Model: "test"}}
		input := "/compact\nQ1\n/compact\nnon\n/compact\noui\n/context\n/compact\nQ2\n/clear\n/compact\n/quit\n"
		if err := out.runText(t.Context(), a, strings.NewReader(input), buffered); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`Ollama / "test"`, "Compactage annulé.", compactDone, "Contexte estimé : —", "Résumé généré par Maki (/compact) :\nRésumé de l’essai."} {
			if !strings.Contains(output.String(), want) {
				t.Fatalf("%q absent : %s", want, output.String())
			}
		}
		if len(tr.requests) != 3 || strings.Count(output.String(), compactEmpty) != 3 || strings.Contains(output.String(), "777") {
			t.Fatalf("%d inférences, sortie : %s", len(tr.requests), output.String())
		}
		want := []responses.InputItem{{Role: "assistant", Content: "Résumé généré par Maki (/compact) :\nRésumé de l’essai."}, {Role: "user", Content: "Q2"}}
		if !slices.Equal(tr.requests[2].Input, want) || len(out.conversation.Messages) != 0 {
			t.Fatalf("requête suivante : %+v, contexte final : %+v", tr.requests[2], out.conversation)
		}
	}
}
