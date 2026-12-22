package ui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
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

func selectNativeTools(t *testing.T) *agent.ToolSelection {
	t.Helper()
	selection, err := agent.SelectTools(agent.NativeTools(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return selection
}

func TestReadToolTUI(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("read indisponible sur cette plateforme")
	}
	const lead = `data: {"type":"response.output_text.delta","delta":"Je propose une lecture."}` + "\n\n"
	tr := &localTransport{show: `{"capabilities":["completion","tools"]}`, streams: []string{plainStream, lead + readStream, plainStream, plainStream}}
	a := readAgent(t, "ollama", tr)
	tools := selectNativeTools(t)
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test", Tools: tools}, false)
	submitModelTest(m, "/context")
	defs := tools.Definitions(a)
	if len(defs) != 1 || !strings.Contains(m.inspection, agent.SystemInstructions+"\n\nOutil proposé au prochain envoi :\n"+defs[0]+"\n\nAucun échange en mémoire.") || len(tr.requests) != 0 {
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
	if x := m.current(); x.answer.String() != "Je propose une lecture." || !strings.Contains(x.notice, "fichier hors périmètre") {
		t.Fatalf("demande non affichée à part : %q, %q", x.answer.String(), x.notice)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "fictif") || !strings.Contains(m.inspection, "assistant :\nBonjour") {
		t.Fatal(m.inspection)
	}
	finishModelTurn(t, m, "Suite ?")
	want := []agent.Message{{Role: "user", Content: "Bonjour ?"}, {Role: "assistant", Content: "Bonjour"}, {Role: "user", Content: "Suite ?"}}
	if len(tr.requests) != 3 || !slices.Equal(tr.requests[2].Input, want) || tr.checks != 1 {
		t.Fatalf("tour suivant : %+v, /api/show : %d", tr.requests, tr.checks)
	}
	checkReadSchema(t, defs[0], tr.requests[1].Tools)
	submitModelTest(m, "/tools disable read")
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, defs[0]) {
		t.Fatal(m.inspection)
	}
	submitModelTest(m, "/tools enable read")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, defs[0]) || len(tr.requests) != 3 {
		t.Fatal(m.inspection)
	}
	if _, err := a.Ask(t.Context(), nil, "mode indépendant", io.Discard); err != nil || len(tr.requests) != 4 || len(tr.requests[3].Tools) != 0 {
		t.Fatalf("outil envoyé en mode indépendant : %+v (%v)", tr.requests, err)
	}
}

func checkReadSchema(t *testing.T, inspected string, tools []json.RawMessage) {
	t.Helper()
	var compact bytes.Buffer
	if len(tools) != 1 || json.Compact(&compact, []byte(inspected)) != nil || compact.String() != string(tools[0]) {
		t.Fatalf("schéma envoyé différent de l’inspection : %s", tools)
	}
	for _, part := range []string{`"type":"function","name":"read"`, `"path":{"type":"string"`, `"start_line":{"type":"integer","minimum":1`,
		`"line_count":{"type":"integer","minimum":1,"maximum":200}`, `"required":["line_count","path","start_line"]`, `"additionalProperties":false`} {
		if !strings.Contains(compact.String(), part) {
			t.Errorf("champ absent : %s", part)
		}
	}
}

func TestReadToolNotAdvertised(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "")
	for _, tc := range []struct{ provider, show string }{
		{"ollama", `{"capabilities":["completion"]}`},
		{"ollama", `{"capabilities":"tools"}`},
		{"ollama", `{}`},
		{"ollama", `{"capabilities":["tools"],"remote_host":"https://ollama.example"}`},
		{"ollama", `{"capabilities":["tools"],"remote_model":"test"}`},

		{"omlx", `{"capabilities":["tools"]}`},
	} {
		tr := &localTransport{show: tc.show, streams: []string{plainStream}}
		a := readAgent(t, tc.provider, tr)
		tools := selectNativeTools(t)
		if _, err := a.AskWithTools(t.Context(), initialContext(true), "bonjour", io.Discard, tools, func(agent.ReadRequest) bool {
			t.Fatal("confirmation inattendue")
			return false
		}); err != nil || len(tools.Definitions(a)) != 0 || len(tr.requests) != 1 || len(tr.requests[0].Tools) != 0 {
			t.Errorf("%s %s : outil proposé ou réponse texte impossible (%v)", tc.provider, tc.show, err)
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
		if strings.ContainsAny(got, "\x1b\u009b\u202e") || strings.Contains(got, "Agent :") {
			t.Fatalf("signal non isolé : %q", got)
		}
		for _, want := range []string{"non exécuté", "Appels multiples", "outil inconnu", `\x1b`, `\u202e`, `\u009b`} {
			if !strings.Contains(got, want) {
				t.Errorf("%q absent de %q", want, got)
			}
		}
	}
}
