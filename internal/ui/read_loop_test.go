//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

const (
	readFixture  = "maki-read/fictif.txt"
	readUsage    = `data: {"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3,"input_tokens_details":{"cached_tokens":0}}}}`
	answerDelta  = `data: {"type":"response.output_text.delta","delta":"La réponse finale."}` + "\n\n"
	answeredRead = answerDelta + `data: {"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":2}}}` + "\n\n"
	partialUsage = answerDelta + `data: {"type":"response.completed","response":{"usage":{"output_tokens":1,"input_tokens_details":{"cached_tokens":7}}}}` + "\n\n"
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
	return newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test", Tools: selectNativeTools(t)}, false), tr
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
	for _, want := range []string{readFixture, "Lignes : 2 à 2", `Ollama / "test"`, "changement de modèle ou de fournisseur", "/clear", "Ctrl+Y", "Échap"} {
		if !strings.Contains(m.View(), want) {
			t.Errorf("%q absent de la confirmation : %s", want, m.View())
		}
	}
	if strings.Contains(m.View(), "extrait autorisé") {
		t.Fatal("extrait visible avant autorisation")
	}
}

func readOneLine() string {
	return strings.NewReplacer("fictif.txt", readFixture, `\"line_count\":5`, `\"line_count\":1`,
		`data: {"type":"response.completed"}`, readUsage).Replace(readStream)
}

func drainReadTurn(m *tui) {
	for m.turn != nil {
		m.Update(m.turn.next())
	}
}

func TestReadLoopSuccess(t *testing.T) {
	m, tr := newReadLoop(t, plainStream, readOneLine(), answeredRead, partialUsage)
	finishModelTurn(t, m, "Bonjour ?")
	previous := m.conversation
	showReadConsent(t, m)
	if len(tr.requests) != 2 || !slices.Equal(tr.lookups, []int{1}) || m.conversation != previous {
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
	if len(tr.requests) != 3 || !slices.Equal(tr.lookups, []int{1, 3}) {
		t.Fatalf("inférences : %d, mesures de fenêtre après %v", len(tr.requests), tr.lookups)
	}
	first, next := tr.requests[1], tr.requests[2]
	wire, err := json.MarshalIndent(tr.requests[1:3], "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Requêtes synthétiques du tour avec read :\n%s", wire)
	if len(first.Input) != 3 || len(next.Input) != len(first.Input)+2 || !slices.Equal(first.Input, next.Input[:len(first.Input)]) ||
		first.Model != next.Model || first.Instructions != agent.SystemInstructions || first.Instructions != next.Instructions ||
		len(first.Tools) != 1 || len(next.Tools) != 1 || string(first.Tools[0]) != string(next.Tools[0]) {
		t.Fatalf("préfixe modifié :\n%s", wire)
	}
	call, output := next.Input[len(first.Input)], next.Input[len(first.Input)+1]
	if call.Type != "function_call" || call.Name != "read" || call.CallID != "call_1" || !strings.Contains(call.Arguments, readFixture) ||
		output.Type != "function_call_output" || output.CallID != call.CallID || !strings.HasSuffix(output.Output, "\nextrait autorisé\n") || strings.Contains(output.Output, "AVANT") || strings.Contains(output.Output, "APRÈS") {
		t.Fatalf("appel et résultat : %+v, %+v", call, output)
	}
	if !m.conversation.HasReadResult() || !strings.HasSuffix(m.footer(), "↑ 20  ↓ 2  ◈ —  Cache —  Contexte ≈22 0.1%") {
		t.Fatalf("contexte ou compteurs incorrects : %s", m.footer())
	}
	checkReadInspection(t, m,
		"Inférence 1 (demande de lecture)\nEntrée : 10   Sortie : 3\nCache : 0   Taux de cache : 0.0%   Hors cache : 10",
		"Inférence 2 (après lecture)\nEntrée : 20   Sortie : 2\nCache : —   Taux de cache : —   Hors cache : —",
		"Contexte estimé : 22", `Appel "read" ("call_1")`, `Résultat ("call_1")`, "│ extrait autorisé", "assistant :\nLa réponse finale.")
	finishModelTurn(t, m, "Suite ?")
	if len(tr.requests) != 4 || !slices.Equal(tr.lookups, []int{1, 3, 4}) || len(tr.requests[3].Input) != len(next.Input)+2 ||
		!slices.Equal(tr.requests[3].Input[:len(next.Input)], next.Input) || tr.requests[3].Input[len(next.Input)].Content != "La réponse finale." {
		t.Fatalf("historique rejoué : %+v, lectures de fenêtre après %v", tr.requests, tr.lookups)
	}
	checkReadInspection(t, m, "Inférence 1\nEntrée : —   Sortie : 1\nCache : 7   Taux de cache : —   Hors cache : —", "Contexte estimé : —")
	if strings.Contains(m.inspection, "Inférence 2") || m.conversation.UsageBeforeTool != nil || len(tr.requests) != 4 || !slices.Equal(tr.lookups, []int{1, 3, 4}) {
		t.Fatalf("mesures du tour précédent conservées ou requête supplémentaire : %s", m.inspection)
	}
}

func checkReadInspection(t *testing.T, m *tui, parts ...string) {
	t.Helper()
	submitModelTest(m, "/context")
	t.Logf("/context :\n%s", m.inspection)
	inspection := m.inspection
	for _, part := range parts {
		_, rest, found := strings.Cut(inspection, part)
		if !found {
			t.Fatalf("%q absent ou dans le mauvais ordre : %s", part, m.inspection)
		}
		inspection = rest
	}
}

func TestCompactKeepsReadHistory(t *testing.T) {
	m, tr := newReadLoop(t, readOneLine(), answeredRead, compactStream, answeredRead)
	showReadConsent(t, m)
	key(m, tea.KeyCtrlY)
	drainReadTurn(m)
	before := m.conversation
	original := tr.requests[1]
	submitModelTest(m, "/compact")
	if len(tr.requests) != 2 || m.compactConsent != consentManualCompact || m.conversation != before {
		t.Fatal("requête ou modification avant confirmation")
	}
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)
	if len(tr.requests) != 3 || !slices.Equal(tr.lookups, []int{2}) {
		t.Fatalf("inférences : %d, fenêtres : %v", len(tr.requests), tr.lookups)
	}
	request := tr.requests[2]
	if request.Model != original.Model || request.Instructions != original.Instructions || len(request.Tools) != 1 || string(request.Tools[0]) != string(original.Tools[0]) ||
		len(request.Input) != len(before.Messages)+1 || !slices.Equal(request.Input[:len(before.Messages)], before.Messages) ||
		request.Input[len(before.Messages)].Role != "user" || !strings.Contains(request.Input[len(before.Messages)].Content, "sans appeler d’outil") {
		t.Fatalf("préfixe, paire appel/résultat ou consigne : %+v", request)
	}
	compact := m.conversation
	if !compact.HasReadResult() || compact.UsageBeforeTool != nil || compact.Estimate != nil || !strings.HasSuffix(m.footer(), emptyStats) ||
		!strings.Contains(transcript(m), "Lis la ligne 2.") || !strings.Contains(transcript(m), "La réponse finale.") {
		t.Fatalf("contexte, compteurs ou affichage : %+v / %s / %s", compact, m.footer(), transcript(m))
	}
	checkReadInspection(t, m, "Contexte estimé : —", "Outil proposé au prochain envoi", "Résumé généré par Maki (/compact) :\nRésumé de l’essai.")
	if strings.Contains(m.inspection, "extrait autorisé") || strings.Contains(m.inspection, "Lis la ligne 2.") || strings.Contains(m.inspection, "Entrée :") {
		t.Fatalf("ancien contexte ou mesures de la demande de résumé : %s", m.inspection)
	}
	finishModelTurn(t, m, "Suite ?")
	if len(tr.requests) != 4 || !slices.Equal(tr.lookups, []int{2, 4}) || !strings.Contains(m.footer(), "Contexte ≈22") {
		t.Fatalf("inférences : %d, fenêtres : %v, compteurs : %s", len(tr.requests), tr.lookups, m.footer())
	}
	next := tr.requests[3]
	if len(next.Input) != 2 || next.Input[0] != compact.Messages[0] ||
		next.Input[0].Role != "assistant" || next.Input[1] != (agent.Message{Role: "user", Content: "Suite ?"}) ||
		next.Instructions != original.Instructions || len(next.Tools) != 1 || string(next.Tools[0]) != string(original.Tools[0]) || !m.conversation.CanCompact() {
		t.Fatalf("requête suivante : %+v", next)
	}
}

func TestCopilotSwitchKeepsReadAndDerivedSummary(t *testing.T) {
	for _, mode := range []string{"lecture", "résumé", "/clear"} {
		t.Run(mode, func(t *testing.T) {
			m, local := newReadLoop(t, readOneLine(), answeredRead, compactStream)
			enableAutoCompact(t, m)
			showReadConsent(t, m)
			key(m, tea.KeyCtrlY)
			drainReadTurn(m)
			if mode == "résumé" {
				submitModelTest(m, "/compact")
				key(m, tea.KeyCtrlY)
				finishCompact(t, m)
			}
			if !m.conversation.HasReadResult() {
				t.Fatal("le test doit inclure un contexte dérivé d’une lecture")
			}
			if mode == "/clear" {
				submitModelTest(m, "/clear")
			}
			before, sends := m.conversation, len(local.requests)
			messages, usage := slices.Clone(before.Messages), before.Usage
			remote := &modelBackend{models: []string{"remote"}}
			m.actions.WithoutLogin = func(context.Context, string) (Catalog, error) { return remote.catalog(), nil }
			submitModelTest(m, "/provider")
			selectCopilot(t, m)
			finishSelection(t, m, key(m, tea.KeyEnter))
			pickModel(t, m)
			if m.conversation != before || !slices.Equal(before.Messages, messages) || before.Usage != usage || before.Estimate != nil || m.autoCompact != nil ||
				len(local.requests) != sends || len(remote.checked)+len(remote.requests) != 0 {
				t.Fatal("sélection a modifié l’historique ou effectué une requête")
			}
			if strings.Contains(m.history, "Contexte conservé, données de lecture comprises") != (mode != "/clear") {
				t.Fatal(m.history)
			}
			const question = "Première question à Copilot"
			finishModelTurn(t, m, question)
			if !slices.Equal(remote.checked, []string{"remote"}) || len(remote.requests) != 1 || remote.requests[0].readData != (mode != "/clear") ||
				!slices.Equal(m.conversation.Messages[:len(messages)], messages) || m.conversation.HasReadResult() != (mode != "/clear") {
				t.Fatal("vérification ou historique incorrect au premier envoi")
			}
			want := slices.Clone(messages)
			if mode == "lecture" {
				call, output := want[1], want[2]
				want[1] = agent.Message{Role: "assistant", Content: "Appel d’outil précédent : read " + call.Arguments}
				want[2] = agent.Message{Role: "assistant", Content: "Données renvoyées par l’outil lors d’un tour précédent :\n" + output.Output}
			}
			assertModelRequest(t, remote.requests[0], "remote", append(want, agent.Message{Role: "user", Content: question}))
		})
	}
}

func TestAutoCompactAfterRead(t *testing.T) {
	for _, tc := range []struct {
		name, first, final string
		calls              int
	}{
		{"seuil atteint à la relance", readOneLine(), measuredAnswer(6144), 3},
		{"première mesure seule au seuil", strings.Replace(readOneLine(), `"input_tokens":10`, `"input_tokens":6144`, 1), answeredRead, 2},
		{"dernière mesure absente", strings.Replace(readOneLine(), `"input_tokens":10`, `"input_tokens":6144`, 1), partialUsage, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, tr := newReadLoop(t, tc.first, tc.final, compactStream)
			tr.window = 8192
			enableAutoCompact(t, m)
			showReadConsent(t, m)
			if len(tr.requests) != 1 || len(tr.lookups) != 0 || len(m.conversation.Messages) != 0 {
				t.Fatal("le tour a été évalué ou poursuivi avant l’accord de lecture")
			}
			key(m, tea.KeyCtrlY)
			drainReadTurn(m)
			if len(tr.requests) != tc.calls || !slices.Equal(tr.lookups, []int{2}) {
				t.Fatalf("%d inférences, mesures de fenêtre après %v", len(tr.requests), tr.lookups)
			}
			if tc.calls == 3 {
				read, compact := tr.requests[1], tr.requests[2]
				if len(compact.Input) != len(read.Input)+2 || !slices.Equal(compact.Input[:len(read.Input)], read.Input) ||
					compact.Model != read.Model || !m.conversation.HasReadResult() || len(m.conversation.Messages) != 1 ||
					compact.Input[len(read.Input)].Content != "La réponse finale." {
					t.Fatalf("historique compacté ou destinataire incorrect : %+v", compact)
				}
			}
		})
	}
}

func TestReadLoopClear(t *testing.T) {
	m, tr := newReadLoop(t, readOneLine(), answeredRead)
	showReadConsent(t, m)
	key(m, tea.KeyCtrlY)
	drainReadTurn(m)
	if m.conversation.UsageBeforeTool == nil {
		t.Fatal("première inférence non mémorisée")
	}
	submitModelTest(m, "/clear")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Aucun échange en mémoire.") || strings.Contains(m.inspection, "Inférence") ||
		!strings.HasSuffix(m.footer(), emptyStats) || m.conversation.UsageBeforeTool != nil || m.conversation.HasReadResult() ||
		len(tr.requests) != 2 || !slices.Equal(tr.lookups, []int{2}) {
		t.Fatalf("/clear : %s / %s, %d inférences, mesures après %v", m.inspection, m.footer(), len(tr.requests), tr.lookups)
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
			inspection := contextCommand(previous, "/context", m.session.Tools.Definitions(m.agent))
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
				contextCommand(m.conversation, "/context", m.session.Tools.Definitions(m.agent)) != inspection ||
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

func TestSameProviderModelSwitchKeepsReadForExplicitCompact(t *testing.T) {
	m, _ := newReadLoop(t, readOneLine(), answeredRead)
	showReadConsent(t, m)
	key(m, tea.KeyCtrlY)
	drainReadTurn(m)
	before := m.conversation
	b := &modelBackend{models: []string{"test", "autre"}}
	m.actions.Connect = func(context.Context, string) (Catalog, error) { return b.catalog(), nil }
	finishSelection(t, m, submitModelTest(m, "/model"))
	key(m, tea.KeyDown)
	pickModel(t, m)
	checkReadInspection(t, m, "extrait autorisé")
	submitModelTest(m, "/compact")
	if before != m.conversation || len(b.checked)+len(b.requests) != 0 {
		t.Fatal("le changement de modèle ou la demande de confirmation a modifié l’historique ou fait une requête")
	}
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)
	if len(b.requests) != 1 || b.requests[0].model != "autre" || !m.conversation.HasReadResult() {
		t.Fatal("le compactage confirmé n’a pas utilisé le modèle sélectionné")
	}
	if input := b.requests[0].input; input[2].Type != "" || !strings.Contains(input[2].Content, "extrait autorisé") {
		t.Fatalf("données de lecture non transmises en texte : %+v", input)
	}
}
