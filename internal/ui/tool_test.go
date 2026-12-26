package ui

import (
	"context"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/responses"
)

const (
	plainStream = `data: {"type":"response.output_text.delta","delta":"Bon"}` + "\n\n" +
		`data: {"type":"response.output_text.delta","delta":"jour"}` + "\n\n" +
		`data: {"type":"response.completed"}` + "\n\n"
	readStream = `data: {"type":"response.output_item.added","item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"read","arguments":""}}` + "\n\n" +
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"path\":\"fictif.txt\","}` + "\n\n" +
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"\"start_line\":2,\"line_count\":5}"}` + "\n\n" +
		`data: {"type":"response.output_item.done","item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"read","status":"completed","arguments":"{\"path\":\"fictif.txt\",\"start_line\":2,\"line_count\":5}"}}` + "\n\n" +
		`data: {"type":"response.completed"}` + "\n\n"
)

func readAgent(t *testing.T, name string, tr *localTransport) *agent.Agent {
	t.Helper()
	p, err := provider.New(name, "", &http.Client{Transport: tr}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func selectReadTool(t *testing.T) *agent.ToolSelection {
	t.Helper()
	read := "read"
	return selectTestTools(t, &read)
}

func TestReadToolTUI(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("read indisponible sur cette plateforme")
	}
	const lead = `data: {"type":"response.output_text.delta","delta":"Je propose une lecture."}` + "\n\n"
	tr := &localTransport{show: `{"capabilities":["completion","tools"]}`, streams: []string{plainStream, lead + strings.ReplaceAll(readStream, "fictif.txt", "../fictif.txt"), plainStream, plainStream}}
	a := readAgent(t, "ollama", tr)
	tools := selectReadTool(t)
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test", Tools: tools}, false)
	submitModelTest(m, "/context")
	defs := tools.Definitions(a)
	if len(defs) != 1 || !strings.Contains(m.inspection, agent.SystemInstructions+"\n\nTool available on the next request:\n"+toolDefinitionText(defs[0])+"\n\nNo messages in memory.") || len(tr.requests) != 0 {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "Bonjour ?")
	m.Update(m.turn.next())
	if m.current().answer.String() != "Bon" || len(m.conversation.Messages) != 0 {
		t.Fatal("le texte ordinaire n’est pas progressif")
	}
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	previous := m.conversation
	finishModelTurn(t, m, "Lis le fichier fictif")
	if m.conversation != previous || len(tr.requests) != 2 || !slices.Equal(tr.lookups, []int{1}) {
		t.Fatalf("tour réutilisé ou relancé : %d requêtes d’inférence, sondes après %v", len(tr.requests), tr.lookups)
	}
	if text := transcript(m); !strings.Contains(text, "Je propose une lecture.\n\n  × read") || !strings.Contains(text, "└─ read denied: path or line range out of scope") {
		t.Fatalf("demande non affichée à part : %q", text)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "fictif") || !strings.Contains(m.inspection, "assistant:\nBonjour") {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "Suite ?")
	want := []responses.InputItem{{Role: "user", Content: "Bonjour ?"}, {Role: "assistant", Content: "Bonjour"}, {Role: "user", Content: "Suite ?"}}
	if len(tr.requests) != 3 || !slices.Equal(tr.requests[2].Input, want) || tr.checks != 1 {
		t.Fatalf("tour suivant : %+v, /api/show : %d", tr.requests, tr.checks)
	}
	checkReadSchema(t, tr.requests[1])
	submitModelTest(m, "/tools disable read")
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, toolDefinitionText(defs[0])) {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/tools enable read")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, toolDefinitionText(defs[0])) || len(tr.requests) != 3 {
		t.Fatal(m.inspection)
	}
	if _, err := a.Ask(t.Context(), nil, "mode indépendant", io.Discard); err != nil || len(tr.requests) != 4 || len(tr.requests[3].Tools) != 0 {
		t.Fatalf("outil envoyé en mode indépendant : %+v (%v)", tr.requests, err)
	}
}

func checkReadSchema(t *testing.T, request responses.Request) {
	t.Helper()
	if len(request.Tools) != 1 {
		t.Fatalf("définitions envoyées : %+v", request.Tools)
	}
	tool := request.Tools[0]
	params := tool.Parameters
	path, start, count := params.Properties["path"], params.Properties["start_line"], params.Properties["line_count"]
	if tool.Type != "function" || tool.Name != "read" || params.Type != "object" || params.AdditionalProperties || len(params.Properties) != 3 ||
		!slices.Equal(params.Required, []string{"path"}) || path.Type != "string" ||
		start.DefaultInt == nil || *start.DefaultInt != 1 || count.DefaultInt == nil || *count.DefaultInt != 200 ||
		start.Type != "integer" || start.Minimum == nil || *start.Minimum != 1 || count.Type != "integer" ||
		count.Minimum == nil || *count.Minimum != 1 || count.Maximum == nil || *count.Maximum != 200 {
		t.Errorf("contrat read incorrect : %+v", tool)
	}
}

func TestReadToolNotAdvertised(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "")
	const unknown = "tool support unknown"
	const unsupported = "provider or model does not support tools"
	for _, tc := range []struct{ provider, show, reason string }{
		{"ollama", `{"capabilities":["completion"]}`, unsupported},
		{"ollama", `{"capabilities":"tools"}`, unknown},
		{"ollama", `{}`, unknown},
	} {
		tr := &localTransport{show: tc.show, streams: []string{plainStream}}
		a := readAgent(t, tc.provider, tr)
		fake := syntheticTool(func(context.Context, map[string]any) (string, error) {
			t.Fatal("exécution inattendue")
			return "", nil
		})
		option := "echo_test"
		tools := selectTestTools(t, &option, fake)
		session := SessionInfo{Tools: tools}
		if status := session.toolsCommand(a, "/tools", true); !strings.Contains(status, "echo_test: enabled · unavailable ("+tc.reason+")") {
			t.Errorf("%s %s : %s", tc.provider, tc.show, status)
		}
		if _, err := a.AskWithTools(t.Context(), initialContext(true), "bonjour", io.Discard, tools, agent.ToolHooks{}); err != nil || len(tools.Definitions(a)) != 0 || len(tr.requests) != 1 || len(tr.requests[0].Tools) != 0 {
			t.Errorf("%s %s : outil proposé ou réponse texte impossible (%v)", tc.provider, tc.show, err)
		}
	}
}

func TestToolTraceQuotesUntrustedValues(t *testing.T) {
	event := agent.ToolExecution{Name: "read", Arguments: map[string]any{"path": "essai\n\x1b[2J\u202e.md", "start_line": 1, "line_count": 5}}
	lines := (palette{}).executionTrace(event)
	if got := lines[0].detail; got != `  "essai\n\x1b[2J\u202e.md" · start 1 · limit 5 lines` {
		t.Fatalf("trace mal échappée : %q", got)
	}
}

func TestMutationTraceHighlightsFullRows(t *testing.T) {
	event := agent.ToolExecution{
		Name:     "edit",
		Mutation: &agent.MutationResult{Preview: `- "ancien texte"` + "\n" + `+ "nouveau"`},
	}
	const width = 17
	const prefix = "\n  "
	for _, p := range []palette{{removed: "41", added: "42"}, {}} {
		lines := p.executionTrace(event)
		for i, bg := range []tint{p.removed, p.added} {
			var got strings.Builder
			lines[i+1].write(&got, prefix, width)
			for row := range strings.SplitSeq(strings.TrimPrefix(got.String(), prefix), prefix) {
				text := ansi.Strip(row)
				if row != bg.paint(text) || bg != "" && ansi.StringWidth(text) != width {
					t.Fatalf("ligne %d : fond %q attendu sur toute la largeur, reçu %q", i, bg, row)
				}
			}
			if i == 0 && strings.Count(got.String(), prefix) != 2 {
				t.Fatalf("ligne supprimée non repliée : %q", got.String())
			}
		}
	}
}

func TestSkippedTraceEscapesAndWraps(t *testing.T) {
	requests := &agent.ToolRequests{
		Calls:    []agent.ToolCall{{Name: "\x1b[0m\u202e", Arguments: "{\"path\":\"a  b\"}\x00", Problem: "invalid arguments"}},
		Overflow: true,
		Cause:    io.ErrUnexpectedEOF,
	}
	lines := (palette{gray: tint("90")}).skippedTrace(requests, "")
	want := []string{
		`– "\x1b[0m\u202e"  "{\"path\":\"a  b\"}\x00"`,
		"  └─ invalid arguments", "  └─ Batch not executed.", "  └─ Limit: 8 calls per inference. Additional requests are not shown.", "  └─ Stream not confirmed.",
	}
	if len(lines) != len(want) {
		t.Fatalf("détails manquants : %+v", lines)
	}
	for i, line := range lines {
		var narrow strings.Builder
		line.write(&narrow, "\n", 5)
		got := ansi.Strip(narrow.String())
		if strings.ReplaceAll(got, "\n", "") != want[i] {
			t.Fatalf("ligne %d : %q, attendu %q", i, got, want[i])
		}
		for part := range strings.SplitSeq(got, "\n") {
			if ansi.StringWidth(part) > 5 {
				t.Fatalf("ligne trop large : %q", part)
			}
		}
	}
}

func TestToolNoticeText(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		var text strings.Builder
		previous := initialContext(true)
		out := &terminalText{file: &text, conversation: previous}
		const end = `data: {"type":"response.completed"}` + "\n\n"
		const unsafeItem = `data: {"type":"response.output_item.done","item":{"id":"fc_2","type":"function_call","call_id":"call_2","name":"\u001b[0m\u202e","arguments":"\u009b"}}` + "\n\n"
		stream := strings.TrimSuffix(readStream, end) + unsafeItem + end
		tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: []string{stream}}
		a := readAgent(t, "ollama", tr)
		if err := out.answer(t.Context(), a, "lis", buffered); err != nil || out.conversation != previous || len(tr.requests) != 1 || len(tr.lookups) != 0 {
			t.Fatalf("tour texte invalide (%v) : %q", err, text.String())
		}
		got := text.String()
		if strings.ContainsAny(got, "\x1b\u009b\u202e") || strings.Contains(got, "Agent:") {
			t.Fatalf("signal non isolé : %q", got)
		}
		for _, want := range []string{"Tool not executed.", "Multiple calls.", "unknown tool", `\x1b`, `\u202e`, `\u009b`} {
			if !strings.Contains(got, want) {
				t.Errorf("%q absent de %q", want, got)
			}
		}
	}
}
