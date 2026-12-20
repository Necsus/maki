//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

const (
	readFixture  = "maki-read/fictif.txt"
	readUsage    = `data: {"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":2}}}` + "\n\n"
	answeredRead = `data: {"type":"response.output_text.delta","delta":"La réponse finale."}` + "\n\n" + readUsage
)

func newReadLoop(t *testing.T, streams ...string) (*tui, *localTransport) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("maki-read", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readFixture, []byte("AVANT\nextrait autorisé\nAPRÈS\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: streams}
	return newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test"}, false), tr
}

func showReadConsent(t *testing.T, m *tui) {
	t.Helper()
	submitModelTest(m, "Lis la ligne 2.")
	for m.turn != nil && m.readConsent == nil {
		m.Update(m.turn.next())
	}
	if m.readConsent == nil {
		t.Fatalf("confirmation manquante : %s", m.current().notice)
	}
	for _, want := range []string{readFixture, "Lignes : 2 à 2", `Ollama / "test"`, "historique", "Ctrl+Y", "Échap"} {
		if !strings.Contains(m.View(), want) {
			t.Errorf("%q absent de la confirmation : %s", want, m.View())
		}
	}
	if strings.Contains(m.View(), "extrait autorisé") {
		t.Fatal("extrait visible avant autorisation")
	}
}

func readOneLine() string {
	return strings.NewReplacer("fictif.txt", readFixture, `\"line_count\":5`, `\"line_count\":1`).Replace(readStream)
}

func drainReadTurn(m *tui) {
	for m.turn != nil {
		m.Update(m.turn.next())
	}
}

func TestReadLoopSuccess(t *testing.T) {
	m, tr := newReadLoop(t, readOneLine(), answeredRead, plainStream)
	previous := m.conversation
	showReadConsent(t, m)
	if len(tr.requests) != 1 || len(tr.lookups) != 0 || m.conversation != previous {
		t.Fatal("le premier appel a déjà été suivi d’une relance ou d’une mise en mémoire")
	}
	key(m, tea.KeyEnter)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlY, Paste: true})
	if m.readConsent == nil {
		t.Fatal("accord implicite")
	}
	m.resize(20, 6)
	key(m, tea.KeyCtrlY)
	if m.readConsent == nil {
		t.Fatal("accord alors que les détails ne tiennent pas à l’écran")
	}
	m.resize(80, 24)
	key(m, tea.KeyCtrlY)
	drainReadTurn(m)
	if len(tr.requests) != 2 || !slices.Equal(tr.lookups, []int{2}) {
		t.Fatalf("inférences : %d, mesures de fenêtre après %v", len(tr.requests), tr.lookups)
	}
	first, next := tr.requests[0], tr.requests[1]
	if len(first.Input) != 1 || len(first.Tools) != 1 || len(next.Input) != 3 || len(next.Tools) != 0 || first.Model != next.Model {
		t.Fatalf("requêtes : %+v puis %+v", first, next)
	}
	call, output := next.Input[1], next.Input[2]
	if call.Type != "function_call" || call.Name != "read" || call.CallID != "call_1" || !strings.Contains(call.Arguments, readFixture) ||
		output.Type != "function_call_output" || output.CallID != call.CallID || !strings.HasSuffix(output.Output, "\nextrait autorisé\n") || strings.Contains(output.Output, "AVANT") || strings.Contains(output.Output, "APRÈS") {
		t.Fatalf("appel et résultat : %+v, %+v", call, output)
	}
	if !m.conversation.HasReadResult() || m.conversation.Estimate == nil || m.conversation.Estimate.Occupied == nil || *m.conversation.Estimate.Occupied != 22 {
		t.Fatalf("contexte ou occupation incorrects : %+v", m.conversation)
	}
	submitModelTest(m, "/context")
	inspection := m.inspection
	for _, part := range []string{`Appel "read" ("call_1")`, `Résultat ("call_1")`, "│ extrait autorisé", "assistant :\nLa réponse finale."} {
		_, rest, found := strings.Cut(inspection, part)
		if !found {
			t.Fatalf("%q absent ou dans le mauvais ordre : %s", part, m.inspection)
		}
		inspection = rest
	}
	finishModelTurn(t, m, "Suite ?")
	if len(tr.requests) != 3 || len(tr.requests[2].Input) != 5 || !slices.Equal(tr.requests[2].Input[:3], next.Input) || tr.requests[2].Input[3].Content != "La réponse finale." {
		t.Fatalf("historique rejoué : %+v", tr.requests)
	}
}

func TestReadLoopStopsWithoutSaving(t *testing.T) {
	for _, tc := range []struct{ name, response, notice string }{
		{"refus", "", "lecture refusée"},
		{"annulation", "", "Génération interrompue"},
		{"ligne absente", "", "la première ligne demandée n’a pas été atteinte"},
		{"second appel", readOneLine(), "redemandé un outil"},
		{"échec après envoi", `data: {"type":"response.failed"}` + "\n\n", "échec de la génération"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, tr := newReadLoop(t, plainStream, readOneLine(), tc.response)
			finishModelTurn(t, m, "Avant l’essai")
			previous := m.conversation
			if tc.name == "ligne absente" {
				if err := os.WriteFile(readFixture, []byte("une seule ligne\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			showReadConsent(t, m)
			wantRequests := 2
			switch tc.name {
			case "refus":
				key(m, tea.KeyEsc)
			case "annulation":
				key(m, tea.KeyCtrlC)
			case "ligne absente":
				key(m, tea.KeyCtrlY)
			default:
				key(m, tea.KeyCtrlY)
				wantRequests++
			}
			drainReadTurn(m)
			if len(tr.requests) != wantRequests || !slices.Equal(tr.lookups, []int{1}) || m.conversation != previous ||
				!strings.Contains(m.current().notice, tc.notice) || strings.Contains(m.current().notice, "extrait autorisé") {
				t.Fatalf("inférences : %d, mesures : %v, avis : %q", len(tr.requests), tr.lookups, m.current().notice)
			}
			if tc.response == "" {
				wire, err := json.Marshal(tr.requests)
				if err != nil || strings.Contains(string(wire), "extrait autorisé") || m.current().answer.Len() != 0 {
					t.Fatalf("lecture sans accord : %s (%v)", wire, err)
				}
			}
		})
	}
}

func TestReadLoopDoesNotTransferHistoryToNewDestination(t *testing.T) {
	for _, target := range []modelChoice{{Provider: "omlx", Model: "test"}, {Provider: "ollama", Model: "autre"}} {
		t.Run(target.Provider+"/"+target.Model, func(t *testing.T) {
			m, _ := newReadLoop(t, readOneLine(), answeredRead)
			showReadConsent(t, m)
			key(m, tea.KeyCtrlY)
			drainReadTurn(m)
			old := m.conversation
			if !old.HasReadResult() {
				t.Fatal("lecture absente")
			}
			b := &modelBackend{}
			a, err := agent.New(t.Context(), b, target.Model)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := a.Ask(t.Context(), old, "test", io.Discard); err == nil || len(b.requests) != 0 {
				t.Fatal("l’agent a transmis le contexte au nouveau destinataire")
			}
			m.selection = &selection{provider: target.Provider, chosen: target.Model}
			m.applySelection(a)
			if m.conversation.HasReadResult() || len(m.conversation.Messages) != 0 || !strings.Contains(m.current().question, "Contexte réinitialisé") {
				t.Fatalf("ancien contexte encore actif : %+v", m.conversation)
			}
			finishModelTurn(t, m, "Nouvelle question")
			if len(b.requests) != 1 || !slices.Equal(b.requests[0].input, []agent.Message{{Role: "user", Content: "Nouvelle question"}}) {
				t.Fatalf("envoi au nouveau destinataire : %+v", b.requests)
			}
		})
	}
}
