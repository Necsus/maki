//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

const (
	readFixture  = "docs/fictif.txt"
	readUsage    = `data: {"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3,"input_tokens_details":{"cached_tokens":0}}}}`
	partialUsage = answerDelta + `data: {"type":"response.completed","response":{"usage":{"output_tokens":1,"input_tokens_details":{"cached_tokens":7}}}}` + "\n\n"
)

func newReadLoop(t *testing.T, streams ...string) (*tui, *localTransport) {
	t.Helper()
	return newReadLoopWithModel(t, `{"capabilities":["tools"]}`, streams...)
}

func newReadLoopWithModel(t *testing.T, show string, streams ...string) (*tui, *localTransport) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("docs", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readFixture, []byte("AVANT\nextrait autorisé\nAPRÈS\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tr := &localTransport{show: show, streams: streams}
	return newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test", Tools: selectReadTool(t)}, false), tr
}

func TestReadWithoutRange(t *testing.T) {
	for _, show := range []string{`{"capabilities":["tools"]}`, `{"remote_host":"https://example.org","capabilities":["tools"]}`, `{"remote_model":"test","capabilities":["tools"]}`} {
		t.Run(show, func(t *testing.T) {
			const args = `{"path":"docs/fictif.txt"}`
			m, tr := newReadLoopWithModel(t, show, toolCallStream("read", args), answeredRead)
			finishModelTurn(t, m, "Lis le fichier.")
			if len(tr.requests) != 2 || len(tr.requests[1].Input) != 3 {
				t.Fatalf("lecture sans plage : %+v", tr.requests)
			}
			input := tr.requests[1].Input
			if input[1].Arguments != args || input[2].Output == nil || !strings.HasSuffix(*input[2].Output, "AVANT\nextrait autorisé\nAPRÈS\n") {
				t.Fatalf("appel ou extrait incorrect : %+v", input)
			}
			if trace := transcript(m); !strings.Contains(trace, `✓ read  docs/fictif.txt · start 1 · limit 200 lines`) || strings.Contains(trace, "extrait autorisé") {
				t.Fatalf("trace locale : %q", trace)
			}
		})
	}
}

func TestReadTraceColors(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(0) // termenv.TrueColor
	const args = `{"path":"docs/fictif.txt"}`
	invalidBatch := toolBatchStream(
		agent.ToolCall{CallID: "call_1", Name: "read", Arguments: args},
		agent.ToolCall{CallID: "call_2", Name: "read", Arguments: `{"path":"../autre.txt"}`},
	)
	for _, tc := range []struct {
		name, stream, retry, sgr string
		labels, details          []string
	}{
		{"succès", toolCallStream("read", args), answeredRead, "105;181;120",
			[]string{"✓ read"}, []string{"  docs/fictif.txt · start 1 · limit 200 lines"}},
		{"échec local", toolCallStream("read", `{"path":"../fictif.txt"}`), "", "224;90;90",
			[]string{"× read", ""}, []string{"  ../fictif.txt · start 1 · limit 200 lines", "  └─ read denied: path or line range out of scope"}},
		{"lot invalide", invalidBatch, "", "144;144;144",
			[]string{"– read", "– read", ""}, []string{`  ` + args, `  {"path":"../autre.txt"}`, "  └─ read denied: path or line range out of scope"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			if err := os.Unsetenv("NO_COLOR"); err != nil {
				t.Fatal(err)
			}
			var colored string
			for _, noColor := range []bool{false, true} {
				if noColor {
					t.Setenv("NO_COLOR", "")
				}
				m, tr := newReadLoop(t, tc.stream, tc.retry)
				m.styles = newPalette(colorsEnabled(true))
				finishModelTurn(t, m, "Lis le fichier.")
				got := m.response(m.current())
				lines := strings.Split(strings.Trim(got, "\n"), "\n")
				if len(lines) < len(tc.labels) {
					t.Fatalf("trace incomplète : %q", got)
				}
				for i, label := range tc.labels {
					if !noColor && label != "" {
						label = "\x1b[38;2;" + tc.sgr + "m" + label + "\x1b[0m"
					}
					if want := "  " + label + tc.details[i]; lines[i] != want {
						t.Fatalf("ligne %d : %q, attendu %q", i, lines[i], want)
					}
				}
				if noColor && got != ansi.Strip(colored) {
					t.Fatalf("NO_COLOR a changé le contenu : %q", got)
				}
				colored = got
				wire, err := json.Marshal(tr.requests)
				if err != nil || strings.ContainsAny(string(wire), "✓×└") || strings.Contains(string(wire), "· start ") || strings.Contains(got, "extrait autorisé") {
					t.Fatalf("mélange des rendus : %q, %s (%v)", got, wire, err)
				}
			}
		})
	}
}

func TestReadTraceSurvivesInterrupt(t *testing.T) {
	m, _ := newReadLoop(t, readOneLine(), answeredRead)
	submitModelTest(m, "Lis la ligne 2.")
	turn := m.turn
	if msg := nextTranscriptFragment(m); msg.tool == nil {
		t.Fatalf("statut local attendu avant la relance : %+v", msg)
	} else {
		key(m, tea.KeyEsc)
		m.Update(msg)
	}
	for m.turn != nil {
		m.Update(turn.next())
	}
	if text := transcript(m); !strings.Contains(text, "✓ read") || strings.Contains(text, "× read") || !strings.Contains(text, "Generation interrupted.") {
		t.Fatalf("trace après interruption : %q", text)
	}
}

func TestReadIgnoredWithoutSendingResult(t *testing.T) {
	m, tr := newReadLoop(t, plainStream, readOneLine())
	if err := os.WriteFile("docs/.agentignore", []byte("/fictif.txt\n# marqueur de règle\n"), 0600); err != nil {
		t.Fatal(err)
	}
	finishModelTurn(t, m, "Bonjour ?")
	before := m.conversation
	submitModelTest(m, "Lis la ligne 2.")
	awaitToolConsent(t, m, "read")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 2 || m.conversation != before {
		t.Fatalf("le refus a relancé le fournisseur ou modifié le contexte : %d requêtes", len(tr.requests))
	}
	wire, err := json.Marshal(tr.requests[1])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(wire), "extrait autorisé") || strings.Contains(string(wire), "marqueur de règle") {
		t.Fatal("le contenu du fichier ou des règles a été transmis")
	}
	if text := transcript(m); !strings.Contains(text, "Approval denied") || strings.Contains(text, "marqueur de règle") {
		t.Fatalf("refus local absent ou fuite : %s", text)
	}
}

func readOneLine() string {
	return strings.NewReplacer("fictif.txt", readFixture, `\"line_count\":5`, `\"line_count\":1`,
		`data: {"type":"response.completed"}`, readUsage).Replace(readStream)
}

func TestReadLoopSuccess(t *testing.T) {
	m, tr := newReadLoop(t, plainStream, readOneLine(), answeredRead, partialUsage)
	finishModelTurn(t, m, "Bonjour ?")
	previous := m.conversation
	submitModelTest(m, "Lis la ligne 2.")
	m.Update(nextTranscriptFragment(m))
	if m.conversation != previous || !strings.Contains(transcript(m), `✓ read  docs/fictif.txt · start 2 · limit 1 line`) || m.current().answer.Len() != 0 {
		t.Fatalf("trace attendue avant la réponse finale : %s", transcript(m))
	}
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	m.resize(120, 24)
	if text := transcript(m); !strings.Contains(text, "✓ read") || strings.Contains(text, "extrait autorisé") || strings.Index(text, "✓ read") > strings.Index(text, "La réponse finale.") {
		t.Fatalf("ordre ou confidentialité de la trace : %s", text)
	}
	if len(tr.requests) != 3 || !slices.Equal(tr.lookups, []int{1, 3}) {
		t.Fatalf("inférences : %d, mesures de fenêtre après %v", len(tr.requests), tr.lookups)
	}
	if m.cost.session.inferences != 3 || m.cost.last.inferences != 2 || m.cost.session.label(true) != "Local" {
		t.Fatal(m.cost.detail())
	}
	first, next := tr.requests[1], tr.requests[2]
	wire, err := json.MarshalIndent(tr.requests[1:3], "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Requêtes synthétiques du tour avec read :\n%s", wire)
	if len(first.Input) != 3 || len(next.Input) != len(first.Input)+2 || !slices.Equal(first.Input, next.Input[:len(first.Input)]) ||
		first.Model != next.Model || first.Instructions != agent.SystemInstructions || first.Instructions != next.Instructions ||
		len(first.Tools) != 1 || !reflect.DeepEqual(first.Tools, next.Tools) {
		t.Fatalf("préfixe modifié :\n%s", wire)
	}
	call, output := next.Input[len(first.Input)], next.Input[len(first.Input)+1]
	if call.Type != "function_call" || call.Name != "read" || call.CallID != "call_1" || !strings.Contains(call.Arguments, readFixture) ||
		output.Type != "function_call_output" || output.CallID != call.CallID || output.Output == nil || !strings.HasSuffix(*output.Output, "\nextrait autorisé\n") || strings.Contains(*output.Output, "AVANT") || strings.Contains(*output.Output, "APRÈS") {
		t.Fatalf("appel et résultat : %+v, %+v", call, output)
	}
	if !m.conversation.HasToolData() || !strings.HasSuffix(m.footer(), "↑ 20  ↓ 2  ◈ —  Cache —  Context ≈22 0.1%") {
		t.Fatalf("contexte ou compteurs incorrects : %s", m.footer())
	}
	checkReadInspection(t, m,
		`Call "read" ("call_1")`, `Result ("call_1")`, "│ extrait autorisé", "assistant:\nLa réponse finale.")
	if strings.Contains(m.inspection, "Input:") || strings.Contains(m.inspection, "Estimated context") {
		t.Fatalf("mesures dans /context : %s", m.inspection)
	}
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Current occupancy: 22 tokens",
		"Last inference",
		"  Input: 20   Output: 2",
		"  Cache read: —   Cache write: —   Uncached input: —",
		"  Cache rate: —",
		"Session total · Inferences: 3",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent de /stats : %s", want, m.inspection)
		}
	}
	key(m, tea.KeyEsc)
	finishModelTurn(t, m, "Suite ?")
	if len(tr.requests) != 4 || !slices.Equal(tr.lookups, []int{1, 3, 4}) || len(tr.requests[3].Input) != len(next.Input)+2 ||
		!reflect.DeepEqual(tr.requests[3].Input[:len(next.Input)], next.Input) || tr.requests[3].Input[len(next.Input)].Content != "La réponse finale." {
		t.Fatalf("historique rejoué : %+v, lectures de fenêtre après %v", tr.requests, tr.lookups)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "Inference") || strings.Contains(m.inspection, "Input:") ||
		strings.Contains(m.inspection, "Estimated context") || !strings.Contains(m.inspection, "Suite ?") {
		t.Fatalf("mesures encore dans /context : %s", m.inspection)
	}
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Current occupancy: —") ||
		!strings.Contains(m.inspection, "  Input: —   Output: 1") ||
		!strings.Contains(m.inspection, "  Cache read: 7   Cache write: —   Uncached input: —") ||
		strings.Contains(m.inspection, "Inference 2") {
		t.Fatalf("bilan ou mesures du tour précédent incorrects : %s", m.inspection)
	}
	key(m, tea.KeyEsc)
	if len(m.conversation.UsageBeforeTools) != 0 || len(tr.requests) != 4 || !slices.Equal(tr.lookups, []int{1, 3, 4}) {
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
	finishModelTurn(t, m, "Lis la ligne 2.")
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
	if request.Model != original.Model || request.Instructions != original.Instructions || !reflect.DeepEqual(request.Tools, original.Tools) ||
		len(request.Input) != len(original.Input)+2 || !reflect.DeepEqual(request.Input[:len(original.Input)], original.Input) ||
		request.Input[len(original.Input)] != (responses.InputItem{Role: "assistant", Content: "La réponse finale."}) ||
		request.Input[len(original.Input)+1].Role != "user" || !strings.Contains(request.Input[len(original.Input)+1].Content, "without calling any tools") {
		t.Fatalf("préfixe, paire appel/résultat ou consigne : %+v", request)
	}
	compact := m.conversation
	if !compact.HasToolData() || len(compact.UsageBeforeTools) != 0 || compact.Estimate != nil || !strings.HasSuffix(m.footer(), emptyStats) ||
		!strings.Contains(transcript(m), "Lis la ligne 2.") || !strings.Contains(transcript(m), "La réponse finale.") {
		t.Fatalf("contexte, compteurs ou affichage : %+v / %s / %s", compact, m.footer(), transcript(m))
	}
	checkReadInspection(t, m, "Tool available on the next request", "Summary generated by Maki (/compact):\nRésumé de l’essai.")
	if strings.Contains(m.inspection, "extrait autorisé") || strings.Contains(m.inspection, "Lis la ligne 2.") || strings.Contains(m.inspection, "Input:") || strings.Contains(m.inspection, "Estimated") {
		t.Fatalf("ancien contexte ou mesures de la demande de résumé : %s", m.inspection)
	}
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Current occupancy: —") || !strings.Contains(m.inspection, "Peak occupancy: 22 tokens") ||
		!strings.Contains(m.inspection, "Session total · Inferences: 3") {
		t.Fatalf("compactage non reflété dans /stats : %s", m.inspection)
	}
	key(m, tea.KeyEsc)
	finishModelTurn(t, m, "Suite ?")
	if len(tr.requests) != 4 || !slices.Equal(tr.lookups, []int{2, 4}) || !strings.Contains(m.footer(), "Context ≈22") {
		t.Fatalf("inférences : %d, fenêtres : %v, compteurs : %s", len(tr.requests), tr.lookups, m.footer())
	}
	next := tr.requests[3]
	if len(next.Input) != 2 || next.Input[0].Content != compact.Messages[0].Content ||
		next.Input[0].Role != "assistant" || next.Input[1] != (responses.InputItem{Role: "user", Content: "Suite ?"}) ||
		next.Instructions != original.Instructions || !reflect.DeepEqual(next.Tools, original.Tools) || !m.conversation.CanCompact() {
		t.Fatalf("requête suivante : %+v", next)
	}
}

func TestCopilotSwitchKeepsReadAndDerivedSummary(t *testing.T) {
	for _, mode := range []string{"lecture", "résumé", "/clear"} {
		t.Run(mode, func(t *testing.T) {
			m, local := newReadLoop(t, readOneLine(), answeredRead, compactStream)
			enableAutoCompact(t, m)
			finishModelTurn(t, m, "Lis la ligne 2.")
			if mode == "résumé" {
				submitModelTest(m, "/compact")
				key(m, tea.KeyCtrlY)
				finishCompact(t, m)
			}
			if !m.conversation.HasToolData() {
				t.Fatal("le test doit inclure un contexte dérivé d’une lecture")
			}
			if mode == "/clear" {
				submitModelTest(m, "/clear")
			}
			before, sends := m.conversation, len(local.requests)
			messages, usage := slices.Clone(before.Messages), before.Usage
			remote := &modelBackend{models: []string{"remote"}}
			m.actions.WithoutLogin = func(context.Context, string, string) (Catalog, error) { return remote.catalog(), nil }
			submitModelTest(m, "/provider")
			selectCopilot(t, m)
			finishSelection(t, m, key(m, tea.KeyEnter))
			pickModel(t, m)
			if m.conversation != before || !slices.Equal(before.Messages, messages) || before.Usage != usage || before.Estimate != nil || m.autoCompact != nil ||
				len(local.requests) != sends || len(remote.checked)+len(remote.requests) != 0 {
				t.Fatal("sélection a modifié l’historique ou effectué une requête")
			}
			if strings.Contains(m.history, "Context retained, including tool results") != (mode != "/clear") {
				t.Fatal(m.history)
			}
			const question = "Première question à Copilot"
			finishModelTurn(t, m, question)
			if !slices.Equal(remote.checked, []string{"remote"}) || len(remote.requests) != 1 || remote.requests[0].readData != (mode != "/clear") ||
				!slices.Equal(m.conversation.Messages[:len(messages)], messages) || m.conversation.HasToolData() != (mode != "/clear") {
				t.Fatal("vérification ou historique incorrect au premier envoi")
			}
			want := slices.Clone(messages)
			if mode == "lecture" {
				e := want[1].Batch.Exchanges[0]
				want = slices.Replace(want, 1, 2,
					agent.Message{Role: "assistant", Content: "Previous tool call: read " + e.Call.Arguments},
					agent.Message{Role: "assistant", Content: "Data returned by the tool in a previous turn:\n" + e.Output})
			}
			assertModelRequest(t, remote.requests[0], "remote", append(want, agent.Message{Role: "user", Content: question}))
		})
	}
}

func TestToolsKeepReadHistoryAndSelection(t *testing.T) {
	m, tr := newReadLoop(t, readOneLine(), answeredRead, plainStream)
	finishModelTurn(t, m, "Lis la ligne 2.")
	submitModelTest(m, "/tools disable read")
	if !strings.Contains(m.inspection, "read: disabled") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "Tool available") || !strings.Contains(m.inspection, "extrait autorisé") {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "Encore ?")
	if len(tr.requests) != 3 || len(tr.requests[2].Tools) != 0 || !strings.Contains(tr.requests[2].Input[2].Content, "extrait autorisé") {
		t.Fatalf("historique et catalogue après désactivation : %+v", tr.requests)
	}
	submitModelTest(m, "/clear")
	remote := &modelBackend{models: []string{"remote"}}
	m.actions.WithoutLogin = func(context.Context, string, string) (Catalog, error) { return remote.catalog(), nil }
	submitModelTest(m, "/provider")
	selectCopilot(t, m)
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)
	submitModelTest(m, "/tools")
	if !strings.Contains(m.inspection, "read: disabled · unavailable") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/tools enable read")
	finishModelTurn(t, m, "Question ordinaire")
	submitModelTest(m, "/tools")
	if !strings.Contains(m.inspection, "read: enabled · unavailable (provider or model does not support tools)") || len(remote.requests) != 1 || len(m.conversation.Messages) != 2 {
		t.Fatalf("changement de destinataire ou /clear : %q, %+v", m.inspection, m.conversation)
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
			finishModelTurn(t, m, "Lis la ligne 2.")
			if len(tr.requests) != tc.calls || !slices.Equal(tr.lookups, []int{2}) {
				t.Fatalf("%d inférences, mesures de fenêtre après %v", len(tr.requests), tr.lookups)
			}
			if tc.calls == 3 {
				read, compact := tr.requests[1], tr.requests[2]
				if len(compact.Input) != len(read.Input)+2 || !reflect.DeepEqual(compact.Input[:len(read.Input)], read.Input) ||
					compact.Model != read.Model || !m.conversation.HasToolData() || len(m.conversation.Messages) != 1 ||
					compact.Input[len(read.Input)].Content != "La réponse finale." {
					t.Fatalf("historique compacté ou destinataire incorrect : %+v", compact)
				}
			}
		})
	}
}

func TestReadLoopClear(t *testing.T) {
	m, tr := newReadLoop(t, readOneLine(), answeredRead)
	finishModelTurn(t, m, "Lis la ligne 2.")
	if len(m.conversation.UsageBeforeTools) != 1 {
		t.Fatal("première inférence non mémorisée")
	}
	submitModelTest(m, "/clear")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "No messages in memory.") || strings.Contains(m.inspection, "Inference") ||
		!strings.HasSuffix(m.footer(), emptyStats) || len(m.conversation.UsageBeforeTools) != 0 || m.conversation.HasToolData() ||
		len(tr.requests) != 2 || !slices.Equal(tr.lookups, []int{2}) {
		t.Fatalf("/clear : %s / %s, %d inférences, mesures après %v", m.inspection, m.footer(), len(tr.requests), tr.lookups)
	}
}

func TestCancelAfterReadBeforeRetry(t *testing.T) {
	m, tr := newReadLoop(t, readOneLine(), answeredRead)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	next, err := m.agent.AskWithTools(ctx, m.conversation, "Lis la ligne 2.", io.Discard, m.session.Tools, agent.ToolHooks{Observe: func(event agent.ToolExecution) {
		if event.Err != nil || event.Name != "read" {
			t.Fatalf("exécution : %+v", event)
		}
		cancel()
	}})
	if !errors.Is(err, context.Canceled) || next != nil || len(tr.requests) != 1 || len(m.conversation.Messages) != 0 {
		t.Fatalf("relance ou mémorisation malgré l’annulation : %+v, %v", tr.requests, err)
	}
}

func TestReadLoopStopsWithoutSaving(t *testing.T) {
	for _, tc := range []struct{ name, response, notice string }{
		{"hors racine", "", "read denied"},
		{"ligne absente", "", "requested first line not reached"},
		{"identifiant répété", readOneLine(), "call ID already used"},
		{"fenêtre dépassée", `data: {"type":"response.failed","response":{"error":{"code":"context_length_exceeded"}}}` + "\n\n", "context window exceeded"},
		{"échec après envoi", `data: {"type":"response.failed"}` + "\n\n", "generation failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := readOneLine()
			if tc.name == "hors racine" {
				stream = strings.ReplaceAll(stream, readFixture, "../fictif.txt")
			}
			m, tr := newReadLoop(t, plainStream, stream, tc.response)
			finishModelTurn(t, m, "Avant l’essai")
			previous := m.conversation
			inspection := contextCommand(previous, "/context", m.session.Tools.Definitions(m.agent))
			if tc.name == "ligne absente" {
				if err := os.WriteFile(readFixture, []byte("une seule ligne\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			m.resize(120, 24)
			finishModelTurn(t, m, "Lis la ligne 2.")
			wantRequests, status := 2, "× read"
			if tc.response != "" {
				wantRequests, status = 3, "✓ read"
			}
			text := transcript(m)
			if !strings.Contains(text, status) || strings.Contains(text, "extrait autorisé") ||
				!strings.Contains(text, tc.notice) || strings.Index(text, status) >= strings.Index(text, tc.notice) {
				t.Fatalf("trace d’exécution : %q", text)
			}
			if tc.name == "identifiant répété" && (!strings.Contains(text, `– read  {"path":"docs/fictif.txt","start_line":2,"line_count":1}`) ||
				strings.Index(text, "– read") <= strings.Index(text, status) || !strings.Contains(text, "Tool results sent: 1.")) {
				t.Fatalf("demande de relance ignorée : %q", text)
			}
			if tc.response != "" && tc.name != "identifiant répété" &&
				(!strings.Contains(text, "Tool results sent: 0.") || !strings.Contains(text, "Could not confirm delivery")) {
				t.Fatalf("envoi incertain non signalé : %q", text)
			}
			if len(tr.requests) != wantRequests || !slices.Equal(tr.lookups, []int{1}) || m.conversation != previous ||
				contextCommand(m.conversation, "/context", m.session.Tools.Definitions(m.agent)) != inspection {
				t.Fatalf("inférences : %d, mesures : %v, trace : %q", len(tr.requests), tr.lookups, text)
			}
			if tc.response == "" {
				wire, err := json.Marshal(tr.requests)
				if err != nil || strings.Contains(string(wire), "extrait autorisé") || m.current().answer.Len() != 0 {
					t.Fatalf("extrait malgré l’échec : %s (%v)", wire, err)
				}
			}
		})
	}
}

func TestSameProviderModelSwitchKeepsReadForExplicitCompact(t *testing.T) {
	m, _ := newReadLoop(t, readOneLine(), answeredRead)
	finishModelTurn(t, m, "Lis la ligne 2.")
	before := m.conversation
	b := &modelBackend{models: []string{"test", "autre"}}
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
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
	if len(b.requests) != 1 || b.requests[0].model != "autre" || !m.conversation.HasToolData() {
		t.Fatal("le compactage confirmé n’a pas utilisé le modèle sélectionné")
	}
	if input := b.requests[0].input; input[2].Batch != nil || !strings.Contains(input[2].Content, "extrait autorisé") {
		t.Fatalf("données de lecture non transmises en texte : %+v", input)
	}
}
