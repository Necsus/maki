package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

func syntheticTool(run func(context.Context, map[string]any, func(agent.ReadRequest) bool) (string, error)) agent.Tool {
	return agent.Tool{
		Name: "echo_test", Description: "Répète un mot synthétique.",
		Parameters: map[string]agent.ToolParameter{"word": {Type: "string"}},
		Run:        run,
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

func toolCallStream(name, args string) string {
	return fmt.Sprintf(`data: {"type":"response.completed","response":{"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":%q,"status":"completed","arguments":%q}]}}`, name, args) + "\n\n"
}

func TestToolCatalogInspectionAndDispatch(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("read indisponible sur cette plateforme")
	}
	called := 0
	fake := syntheticTool(func(_ context.Context, args map[string]any, _ func(agent.ReadRequest) bool) (string, error) {
		called++
		return "Résultat synthétique : " + args["word"].(string), nil
	})
	tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: []string{
		toolCallStream("echo_test", `{"word":"abricot"}`), plainStream, toolCallStream("echo_test", `{"word":"résumé"}`),
	}}
	a := readAgent(t, "ollama", tr)
	option := "echo_test, read, echo_test"
	selection := selectTestTools(t, &option, fake)
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test", Tools: selection}, false)
	submitModelTest(m, "/context")
	_, rendered, found := strings.Cut(m.inspection, "Outils proposés au prochain envoi :\n")
	inspected := strings.Split(strings.TrimSuffix(rendered, "\n\nAucun échange en mémoire."), "\n\n")
	if !found || len(inspected) != 2 || !strings.Contains(inspected[0], `"name": "read"`) || !strings.Contains(inspected[1], `"name": "echo_test"`) ||
		!slices.Equal(inspected, selectTestTools(t, nil, fake).Definitions(a)) || len(tr.requests) != 0 {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "Répète abricot")
	if called != 1 || len(tr.requests) != 2 || len(tr.requests[1].Input) != 3 || tr.requests[1].Input[2].Output != "Résultat synthétique : abricot" {
		t.Fatalf("traitement ou relance incorrecte : %d, %+v", called, tr.requests)
	}
	for _, request := range tr.requests {
		if len(request.Tools) != len(inspected) {
			t.Fatalf("définitions envoyées : %s", request.Tools)
		}
		for i, definition := range inspected {
			var compact bytes.Buffer
			if json.Compact(&compact, []byte(definition)) != nil || compact.String() != string(request.Tools[i]) {
				t.Fatalf("définition différente de /context : %s", request.Tools[i])
			}
		}
	}
	previous := m.conversation
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)
	if called != 1 || len(tr.requests) != 3 || m.conversation != previous || !strings.Contains(m.current().notice, "non exécuté") {
		t.Fatalf("outil exécuté ou résultat adopté pendant le compactage : %s", m.current().notice)
	}
}

func TestToolCatalogRejectsUnannouncedOrInvalidCalls(t *testing.T) {
	for _, tc := range []struct{ label, name, args, setup, reason string }{
		{"inconnu", "unregistered", `{}`, "", "outil inconnu"},
		{"inactif au démarrage", "echo_test", `{"word":"abricot"}`, "initial", "non proposé"},
		{"désactivé", "echo_test", `{"word":"abricot"}`, "désactivé", "non proposé"},
		{"modèle sans outils", "echo_test", `{"word":"abricot"}`, "incompatible", "non proposé"},
		{"doublon", "echo_test", `{"word":"abricot","word":"poire"}`, "", "arguments invalides"},
		{"paramètre supplémentaire", "echo_test", `{"word":"abricot","extra":0}`, "", "arguments invalides"},
		{"mauvais type", "echo_test", `{"word":0}`, "", "arguments invalides"},
		{"manquant", "echo_test", `{}`, "", "arguments invalides"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			calls := 0
			fake := syntheticTool(func(context.Context, map[string]any, func(agent.ReadRequest) bool) (string, error) {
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
			tr := &localTransport{show: show, streams: []string{toolCallStream(tc.name, tc.args)}}
			m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test", Tools: selectTestTools(t, &option, fake)}, false)
			if tc.setup == "désactivé" {
				submitModelTest(m, "/tools disable echo_test")
			}
			before := m.conversation
			finishModelTurn(t, m, "Question de test")
			if calls != 0 || len(tr.requests) != 1 || m.conversation != before || !strings.Contains(m.current().notice, tc.reason) {
				t.Fatalf("demande non bloquée : %d, %d, %q", calls, len(tr.requests), m.current().notice)
			}
		})
	}
}

func TestToolsKeepReadHistoryAndSelection(t *testing.T) {
	m, tr := newReadLoop(t, readOneLine(), answeredRead, plainStream)
	showReadConsent(t, m)
	key(m, tea.KeyCtrlY)
	drainReadTurn(m)
	submitModelTest(m, "/tools disable read")
	if !strings.Contains(m.inspection, "read : désactivé") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "Outil proposé") || !strings.Contains(m.inspection, "extrait autorisé") {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "Encore ?")
	if len(tr.requests) != 3 || len(tr.requests[2].Tools) != 0 || !strings.Contains(tr.requests[2].Input[2].Content, "extrait autorisé") {
		t.Fatalf("historique et catalogue après désactivation : %+v", tr.requests)
	}
	submitModelTest(m, "/clear")
	remote := &modelBackend{models: []string{"remote"}}
	m.actions.WithoutLogin = func(context.Context, string) (Catalog, error) { return remote.catalog(), nil }
	submitModelTest(m, "/provider")
	selectCopilot(t, m)
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)
	submitModelTest(m, "/tools")
	if !strings.Contains(m.inspection, "read : désactivé · indisponible") {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/tools enable read")
	finishModelTurn(t, m, "Question ordinaire")
	submitModelTest(m, "/tools")
	if !strings.Contains(m.inspection, "read : indisponible (fournisseur ou modèle sans outils)") || len(remote.requests) != 1 || len(m.conversation.Messages) != 2 {
		t.Fatalf("changement de destinataire ou /clear : %q, %+v", m.inspection, m.conversation)
	}
}

func TestToolsInitiallyDisabledCanBeEnabled(t *testing.T) {
	hasEcho := func(tools []json.RawMessage) bool {
		return slices.ContainsFunc(tools, func(tool json.RawMessage) bool {
			return bytes.Contains(tool, []byte(`"name":"echo_test"`))
		})
	}
	for _, option := range []string{"", "read"} {
		t.Run("-tools="+option, func(t *testing.T) {
			fake := syntheticTool(func(context.Context, map[string]any, func(agent.ReadRequest) bool) (string, error) {
				return "résultat fictif", nil
			})
			tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: []string{plainStream, plainStream}}
			a := readAgent(t, "ollama", tr)
			m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test", Tools: selectTestTools(t, &option, fake)}, false)
			submitModelTest(m, "/tools")
			if !strings.Contains(m.inspection, "echo_test : désactivé") {
				t.Fatal(m.inspection)
			}
			submitModelTest(m, "/context")
			if strings.Contains(m.inspection, `"name": "echo_test"`) || len(tr.requests) != 0 {
				t.Fatal(m.inspection)
			}
			finishModelTurn(t, m, "Avant activation")
			want := 0
			if option != "" {
				want = len(selectNativeTools(t).Definitions(a))
			}
			if len(tr.requests) != 1 || len(tr.requests[0].Tools) != want || hasEcho(tr.requests[0].Tools) {
				t.Fatalf("catalogue initial inattendu : %+v", tr.requests)
			}
			submitModelTest(m, "/tools enable echo_test")
			if !strings.Contains(m.inspection, "echo_test : activé") {
				t.Fatal(m.inspection)
			}
			submitModelTest(m, "/context")
			if strings.Count(m.inspection, `"name": "echo_test"`) != 1 || len(tr.requests) != 1 {
				t.Fatal(m.inspection)
			}
			finishModelTurn(t, m, "Après activation")
			if len(tr.requests) != 2 || len(tr.requests[1].Tools) != want+1 || !hasEcho(tr.requests[1].Tools) {
				t.Fatalf("catalogue après activation inattendu : %+v", tr.requests)
			}
		})
	}
}

func TestToolsTextDebug(t *testing.T) {
	tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: []string{plainStream}}
	a := readAgent(t, "ollama", tr)
	var text strings.Builder
	empty := ""
	out := &terminalText{file: &text, session: SessionInfo{Tools: selectTestTools(t, &empty), debug: true}, conversation: initialContext(true)}
	input := "/tools\n/tools enable read\n/context\nBonjour\n/quit\n"
	if err := out.runText(t.Context(), a, strings.NewReader(input), true); err != nil {
		t.Fatal(err)
	}
	got := text.String()
	if !strings.Contains(got, "read : indisponible (mode -debug)") || !strings.Contains(got, "read : désactivé") ||
		strings.Contains(got, "Outil proposé") || len(tr.requests) != 1 || len(tr.requests[0].Tools) != 0 {
		t.Fatalf("commande non locale en mode debug : %q, %+v", got, tr.requests)
	}
}
