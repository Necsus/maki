package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/responses"
)

func syntheticTool(run func(context.Context, map[string]any) (string, error)) agent.Tool {
	return agent.Tool{
		ToolDefinition: agent.ToolDefinition{
			Name: "echo_test", Description: "Répète un mot synthétique.",
			Parameters: map[string]agent.ToolParameter{"word": {Type: "string"}},
		},
		Run: func(ctx context.Context, args map[string]any, _ agent.ToolAuthorize) (string, error) {
			return run(ctx, args)
		},
	}
}

func selectTestTools(t *testing.T, option *string, others ...agent.Tool) *agent.ToolSelection {
	t.Helper()
	selection, err := agent.SelectTools(append(agent.NativeTools(), others...), option)
	if err != nil {
		t.Fatal(err)
	}
	return selection
}

const (
	answerDelta  = `data: {"type":"response.output_text.delta","delta":"La réponse finale."}` + "\n\n"
	answeredRead = answerDelta + `data: {"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":2}}}` + "\n\n"
)

func awaitToolConsent(t *testing.T, m *tui, tool string) {
	t.Helper()
	t.Cleanup(m.turn.cancel)
	for m.turn != nil && m.toolConsent == nil {
		m.Update(m.turn.next())
	}
	if m.toolConsent == nil || m.toolConsent.request.Scope.Tool != tool {
		t.Fatalf("demande de %s attendue : %s", tool, transcript(m))
	}
}

func finishToolTurnWithoutPrompt(t *testing.T, m *tui) {
	t.Helper()
	t.Cleanup(m.turn.cancel)
	for m.turn != nil {
		if m.toolConsent != nil {
			t.Fatal("décision encore attendue")
		}
		m.Update(m.turn.next())
	}
}

func numberedToolCall(number int, name, args string) string {
	return strings.NewReplacer("fc_1", "fc_"+strconv.Itoa(number), "call_1", "call_"+strconv.Itoa(number),
		`"input_tokens":10`, fmt.Sprintf(`"input_tokens":%d`, 10*number)).Replace(toolCallStream(name, args))
}

func toolCallStream(name, args string) string {
	return toolBatchStream(agent.ToolCall{CallID: "call_1", Name: name, Arguments: args})
}

func toolBatchStream(calls ...agent.ToolCall) string {
	var items []string
	for i, call := range calls {
		items = append(items, fmt.Sprintf(`{"type":"function_call","id":"fc_%d","call_id":%q,"name":%q,"status":"completed","arguments":%q}`,
			i+1, call.CallID, call.Name, call.Arguments))
	}
	return fmt.Sprintf(`data: {"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3},"output":[%s]}}`, strings.Join(items, ",")) + "\n\n"
}

type simulatedResponsesProvider struct{ transport *localTransport }

func (p simulatedResponsesProvider) CheckModel(context.Context, string) (agent.ModelCapabilities, error) {
	p.transport.checks++
	return agent.ModelCapabilities{Tools: agent.ToolsSupported, StaticWindow: 65536}, nil
}

func (p simulatedResponsesProvider) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	body, err := json.Marshal(responses.NewRequest(model, prompt))
	if err != nil {
		return agent.Usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://responses.example/v1/responses", bytes.NewReader(body))
	if err != nil {
		return agent.Usage{}, err
	}
	resp, err := p.transport.RoundTrip(req)
	if err != nil {
		return agent.Usage{}, err
	}
	defer resp.Body.Close()
	return responses.ReadStream(ctx, resp.Body, out, nil)
}

func TestToolCatalogInspectionAndDispatch(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("read indisponible sur cette plateforme")
	}
	for _, name := range []string{"ollama", "omlx", "simulé"} {
		t.Run(name, func(t *testing.T) {
			checkToolCatalogTurn(t, name)
		})
	}
}

func checkToolCatalogTurn(t *testing.T, name string) {
	t.Helper()
	called := 0
	fake := syntheticTool(func(_ context.Context, args map[string]any) (string, error) {
		called++
		return "Résultat synthétique : " + args["word"].(string), nil
	})
	tr := &localTransport{show: `{"capabilities":["tools"]}`, window: 32768, streams: []string{
		plainStream, toolCallStream("echo_test", `{"word":"abricot"}`), measuredAnswer(22), toolCallStream("echo_test", `{"word":"résumé"}`),
	}}
	var p agent.Provider = simulatedResponsesProvider{tr}
	window, lookups := 65536, []int(nil)
	if name == "ollama" || name == "omlx" {
		var err error
		p, err = provider.New(name, "", "", &http.Client{Transport: tr}, nil)
		if err != nil {
			t.Fatal(err)
		}
		window, lookups = 32768, []int{1, 3}
	}
	a := agent.NewFromCatalog(p, "test")
	option := "echo_test, read, echo_test"
	m := newTUI(t.Context(), a, SessionInfo{Provider: name, Model: "test", Tools: selectTestTools(t, &option, fake)}, false)
	submitModelTest(m, "/context")
	if tr.checks != 0 || !strings.Contains(m.inspection, "on the next request") || strings.Contains(m.inspection, "Tool available on the next request") || strings.Contains(m.inspection, "Tools available on the next request") {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "Bonjour")
	submitModelTest(m, "/context")
	_, rendered, found := strings.Cut(m.inspection, "Tools available on the next request:\n")
	rendered, _, _ = strings.Cut(rendered, "\n\nMessages before the next question:")
	inspected := strings.Split(rendered, "\n\n")
	if !found || (name != "omlx" && tr.checks != 1) || len(tr.requests) != 1 || len(inspected) != 2 ||
		!strings.HasPrefix(inspected[0], "read:") || !strings.HasPrefix(inspected[1], "echo_test:") {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "Répète abricot")
	if called != 1 || (name != "omlx" && tr.checks != 1) || len(tr.requests) != 3 || !slices.Equal(tr.lookups, lookups) {
		t.Fatalf("traitement, relance ou vérification : %d, %+v", called, tr)
	}
	if text := transcript(m); !strings.Contains(text, `✓ echo_test  word="abricot"`) || strings.Contains(text, "Résultat synthétique") {
		t.Fatalf("trace d’outil : %q", text)
	}
	checkCatalogRoundTrip(t, m, tr.requests[1:3], inspected, window)
	previous := m.conversation
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)
	if text := transcript(m); called != 1 || len(tr.requests) != 4 || m.conversation != previous ||
		!strings.Contains(text, `– echo_test  "{\"word\":\"r\u00e9sum\u00e9\"}"`) || !strings.Contains(text, "Compaction does not run tools.") {
		t.Fatalf("outil exécuté ou demande absente pendant le compactage : %s", text)
	}
}

func checkCatalogRoundTrip(t *testing.T, m *tui, requests []responses.Request, inspected []string, window int) {
	t.Helper()
	first, next := requests[0], requests[1]
	if !reflect.DeepEqual(first.Tools, next.Tools) || len(next.Input) != 5 || !slices.Equal(first.Input, next.Input[:3]) {
		t.Fatalf("préfixe modifié à la relance : %+v", next)
	}
	call, result := next.Input[3], next.Input[4]
	if call.Type != "function_call" || call.Name != "echo_test" || call.CallID != "call_1" || call.Arguments != `{"word":"abricot"}` ||
		result.Type != "function_call_output" || result.CallID != call.CallID || result.Output == nil || *result.Output != "Résultat synthétique : abricot" {
		t.Fatalf("relance incorrecte : %+v", next.Input)
	}
	if m.conversation.Estimate.Window == nil || *m.conversation.Estimate.Window != window {
		t.Fatalf("fenêtre : %+v", m.conversation.Estimate)
	}
	submitModelTest(m, "/context")
	for _, want := range []string{`Call "echo_test" ("call_1")`, `Result ("call_1")`, *result.Output, strings.Join(inspected, "\n\n")} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent de /context : %s", want, m.inspection)
		}
	}
	if strings.Contains(m.inspection, "Input:") || strings.Contains(m.inspection, "Estimated context") {
		t.Fatalf("mesures dans /context : %s", m.inspection)
	}
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Inference 1 · confirmed",
		"  Input: 10   Output: 3",
		"Inference 2 · confirmed",
		"  Input: 20   Output: 2",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent de /stats : %s", want, m.inspection)
		}
	}
	key(m, tea.KeyEsc)
	checkInspectedDefinitions(t, first, inspected)
}

func checkInspectedDefinitions(t *testing.T, request responses.Request, inspected []string) {
	t.Helper()
	if len(request.Tools) != len(inspected) {
		t.Fatalf("définitions envoyées : %+v", request.Tools)
	}
	for i, wire := range request.Tools {
		params := make(map[string]agent.ToolParameter)
		var required []string
		for name, p := range wire.Parameters.Properties {
			params[name] = agent.ToolParameter(p)
			if p.DefaultInt == nil {
				required = append(required, name)
			}
		}
		slices.Sort(required)
		if !slices.Equal(wire.Parameters.Required, required) || wire.Parameters.AdditionalProperties {
			t.Fatalf("contrat Responses incorrect : %+v", wire)
		}
		if toolDefinitionText(agent.ToolDefinition{Name: wire.Name, Description: wire.Description, Parameters: params}) != inspected[i] {
			t.Fatalf("définition différente de /context : %+v", wire)
		}
	}
}

func TestToolCatalogRejectsUnannouncedOrInvalidCalls(t *testing.T) {
	for _, tc := range []struct{ label, name, args, setup, reason string }{
		{"inconnu", "unregistered", `{}`, "", "unknown tool"},
		{"inactif au démarrage", "echo_test", `{"word":"abricot"}`, "initial", "not offered"},
		{"désactivé", "echo_test", `{"word":"abricot"}`, "désactivé", "not offered"},
		{"modèle sans outils", "echo_test", `{"word":"abricot"}`, "incompatible", "not offered"},
		{"doublon", "echo_test", `{"word":"abricot","word":"poire"}`, "", "invalid arguments"},
		{"paramètre supplémentaire", "echo_test", `{"word":"abricot","extra":0}`, "", "invalid arguments"},
		{"JSON mal formé", "echo_test", `{"word":`, "", "invalid arguments"},
		{"incomplet", "echo_test", `{"word":"abricot"}`, "incomplet", "incomplete request"},
		{"outil hors périmètre du lot", "echo_test", `{"word":"abricot"}`, "multiple", "tool not allowed in a batch"},
		{"mauvais type", "echo_test", `{"word":0}`, "", "invalid arguments"},
		{"manquant", "echo_test", `{}`, "", "invalid arguments"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			calls := 0
			fake := syntheticTool(func(context.Context, map[string]any) (string, error) {
				calls++
				return "sortie inattendue", nil
			})
			show, option := `{"capabilities":["tools"]}`, "echo_test"
			switch tc.setup {
			case "initial":
				option = ""
			case "incompatible":
				show = `{"capabilities":["completion"]}`
			}
			stream := toolCallStream(tc.name, tc.args)
			switch tc.setup {
			case "incomplet":
				stream = strings.Replace(stream, `"status":"completed"`, `"status":"in_progress"`, 1)
			case "multiple":
				stream = toolBatchStream(
					agent.ToolCall{CallID: "call_1", Name: tc.name, Arguments: tc.args},
					agent.ToolCall{CallID: "call_2", Name: "echo_test", Arguments: `{"word":"deux"}`},
				)
			}
			tr := &localTransport{show: show, streams: []string{stream}}
			m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test", Tools: selectTestTools(t, &option, fake)}, false)
			if tc.setup == "désactivé" {
				submitModelTest(m, "/tools disable echo_test")
			}
			before := m.conversation
			finishModelTurn(t, m, "Question de test")
			if text := transcript(m); calls != 0 || len(tr.requests) != 1 || m.conversation != before || !strings.Contains(text, "– "+tc.name+"  "+tc.args) || !strings.Contains(text, tc.reason) {
				t.Fatalf("demande non bloquée : %d, %d, %q", calls, len(tr.requests), text)
			}
		})
	}
}

func TestToolsInitiallyDisabledCanBeEnabled(t *testing.T) {
	hasEcho := func(request responses.Request) bool {
		for _, tool := range request.Tools {
			if tool.Name == "echo_test" {
				return true
			}
		}
		return false
	}
	for _, option := range []string{"", "read"} {
		t.Run("-tools="+option, func(t *testing.T) {
			fake := syntheticTool(func(context.Context, map[string]any) (string, error) {
				return "résultat fictif", nil
			})
			tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: []string{plainStream, plainStream}}
			a := readAgent(t, "ollama", tr)
			m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test", Tools: selectTestTools(t, &option, fake)}, false)
			submitModelTest(m, "/tools")
			if !strings.Contains(m.inspection, "echo_test: disabled") {
				t.Fatal(m.inspection)
			}
			submitModelTest(m, "/context")
			if strings.Contains(m.inspection, "echo_test: Répète") || len(tr.requests) != 0 {
				t.Fatal(m.inspection)
			}
			finishModelTurn(t, m, "Avant activation")
			want := 0
			if option != "" {
				want = len(selectReadTool(t).Definitions(a))
			}
			if len(tr.requests) != 1 || len(tr.requests[0].Tools) != want || hasEcho(tr.requests[0]) {
				t.Fatalf("catalogue initial inattendu : %+v", tr.requests)
			}
			submitModelTest(m, "/tools enable echo_test")
			if !strings.Contains(m.inspection, "echo_test: enabled") {
				t.Fatal(m.inspection)
			}
			submitModelTest(m, "/context")
			if strings.Count(m.inspection, "echo_test: Répète") != 1 || len(tr.requests) != 1 {
				t.Fatal(m.inspection)
			}
			finishModelTurn(t, m, "Après activation")
			if len(tr.requests) != 2 || len(tr.requests[1].Tools) != want+1 || !hasEcho(tr.requests[1]) {
				t.Fatalf("catalogue après activation inattendu : %+v", tr.requests)
			}
		})
	}
}

func TestToolsTextMode(t *testing.T) {
	tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: []string{plainStream}}
	a := readAgent(t, "ollama", tr)
	var text strings.Builder
	empty := ""
	out := &terminalText{file: &text, session: SessionInfo{Tools: selectTestTools(t, &empty)}, conversation: initialContext(true)}
	input := "/tools\n/tools enable read\n/context\nBonjour\n/quit\n"
	if err := out.runText(t.Context(), a, strings.NewReader(input), true); err != nil {
		t.Fatal(err)
	}
	got := text.String()
	if !strings.Contains(got, "read: enabled · unavailable (text mode)") || !strings.Contains(got, "read: disabled") ||
		strings.Contains(got, "Tool available") || len(tr.requests) != 1 || len(tr.requests[0].Tools) != 0 {
		t.Fatalf("commande non locale en mode texte : %q, %+v", got, tr.requests)
	}
}
