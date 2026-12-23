//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

func newNativeToolLoop(t *testing.T, streams ...string) (*tui, *localTransport) {
	t.Helper()
	t.Chdir(t.TempDir())
	tr := &localTransport{show: `{"capabilities":["tools"]}`, streams: streams}
	m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test", Tools: selectTestTools(t, nil)}, false)
	m.resize(100, 25)
	return m, tr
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

func writeToolFixture(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestAutomaticListAndHistoryAcrossProviders(t *testing.T) {
	m, tr := newNativeToolLoop(t, toolCallStream("ls", `{"path":"."}`), plainStream)
	if err := os.Mkdir("src", 0700); err != nil {
		t.Fatal(err)
	}
	writeToolFixture(t, "a.txt", "contenu A inédit")
	writeToolFixture(t, "src/b.txt", "contenu B inédit")
	writeToolFixture(t, ".gitignore", "a.txt\n")
	submitModelTest(m, "Liste les entrées immédiates avec ls.")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 2 || len(tr.requests[1].Input) != 3 || !strings.Contains(transcript(m), `✓ ls  .`) {
		t.Fatalf("relance ou statut incorrect : %+v, %s", tr.requests, transcript(m))
	}
	const result = "fichier\t\".gitignore\"\nfichier\t\"a.txt\"\nrépertoire\t\"src\"\n"
	if got := tr.requests[1].Input[2].Output; got == nil || *got != result {
		t.Fatalf("résultat transmis : %v", got)
	}
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, `Appel "ls"`) || !strings.Contains(m.inspection, `"a.txt"`) || !strings.Contains(m.inspection, `"src"`) || strings.Contains(m.inspection, "b.txt") {
		t.Fatal(m.inspection)
	}
	if err := os.Rename("a.txt", "nouveau.txt"); err != nil {
		t.Fatal(err)
	}
	checkToolResultAcrossProviders(t, m, result)
}

func checkToolResultAcrossProviders(t *testing.T, m *tui, result string) {
	t.Helper()
	remote := &modelBackend{models: []string{"remote"}}
	m.actions.WithoutLogin = func(context.Context, string) (Catalog, error) { return remote.catalog(), nil }
	submitModelTest(m, "/provider")
	selectCopilot(t, m)
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)
	finishModelTurn(t, m, "Suite ?")
	if len(remote.requests) != 1 || !remote.requests[0].readData || len(remote.requests[0].input) != 5 {
		t.Fatalf("historique absent après changement de fournisseur : %+v", remote.requests)
	}
	for _, message := range remote.requests[0].input {
		if strings.Contains(message.Content, "nouveau.txt") {
			t.Fatal("répertoire inspecté à nouveau")
		}
	}
	if got := remote.requests[0].input[2].Content; !strings.HasSuffix(got, result) {
		t.Fatalf("résultat original absent : %q", got)
	}
	submitModelTest(m, "/clear")
	finishModelTurn(t, m, "Après clear ?")
	if len(remote.requests) != 2 || remote.requests[1].readData || len(remote.requests[1].input) != 1 {
		t.Fatal("résultat d’outil encore transmis après /clear")
	}
}

func TestToolRefusalKeepsPreviousContext(t *testing.T) {
	m, tr := newNativeToolLoop(t, answeredRead, toolCallStream("ls", `{"path":"."}`), numberedToolCall(2, "echo_test", `{"word":"test"}`), answeredRead)
	tool := syntheticTool(func(context.Context, map[string]any) (string, error) {
		t.Error("outil exécuté sans accord")
		return "", nil
	})
	run := tool.Run
	tool.Run = func(ctx context.Context, args map[string]any, authorize agent.ToolAuthorize) (string, error) {
		if err := authorize(agent.ToolConsent{Warning: "Action fictive"}); err != nil {
			return "", err
		}
		return run(ctx, args, authorize)
	}
	m.session.Tools = selectTestTools(t, nil, tool)
	finishModelTurn(t, m, "Tour précédent")
	before := m.conversation
	submitModelTest(m, "Utilise ls puis echo_test.")
	t.Cleanup(m.turn.cancel)
	if msg := nextTranscriptFragment(m); msg.tool == nil || msg.tool.Name != "ls" {
		t.Fatal("premier statut absent")
	} else {
		m.Update(msg)
	}
	m.Update(nextTranscriptFragment(m))
	view := strings.Join(strings.Fields(m.View()), " ")
	for _, want := range []string{"Action fictive", `Ollama / "test"`, "changement de fournisseur", "/clear", "Ctrl+Y"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q absent de : %s", want, m.View())
		}
	}
	key(m, tea.KeyEnter)
	if m.toolConsent == nil || len(tr.requests) != 3 {
		t.Fatal("une validation implicite a déclenché l’accès")
	}
	m.resize(15, 3)
	key(m, tea.KeyCtrlY)
	if m.toolConsent == nil {
		t.Fatal("accord accepté alors que l’avertissement ne tient pas à l’écran")
	}
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	m.resize(100, 25)
	checkAbortedToolTurn(t, m, tr, before, `– echo_test  {"word":"test"}`, "Accord refusé")
}

func TestListVisibilityDoesNotAuthorizeRead(t *testing.T) {
	m, tr := newNativeToolLoop(t,
		toolCallStream("ls", `{"path":"."}`), answeredRead,
		numberedToolCall(2, "read", `{"path":"visible.txt"}`), answeredRead,
		numberedToolCall(3, "read", `{"path":".cache.txt"}`), numberedToolCall(4, "read", `{"path":"ignore.txt"}`),
	)
	for _, name := range []string{"visible.txt", ".cache.txt", "ignore.txt"} {
		writeToolFixture(t, name, "Témoin "+name+"\n")
	}
	writeToolFixture(t, ".gitignore", "ignore.txt\n")
	submitModelTest(m, "Liste les entrées")
	finishToolTurnWithoutPrompt(t, m)
	checkReadInspection(t, m, `Appel "ls"`, `".cache.txt"`, `"ignore.txt"`, `"visible.txt"`)
	submitModelTest(m, "Lis visible.txt")
	finishToolTurnWithoutPrompt(t, m)
	checkReadInspection(t, m, "Témoin visible.txt")
	before := m.conversation
	for _, name := range []string{".cache.txt", "ignore.txt"} {
		submitModelTest(m, "Lis "+name)
		awaitToolConsent(t, m, "read")
		key(m, tea.KeyEsc)
		finishToolTurnWithoutPrompt(t, m)
		if m.conversation != before || !strings.Contains(m.response(m.current()), "Accord refusé") {
			t.Fatalf("lecture de %s non refusée : %s", name, transcript(m))
		}
	}
	if len(tr.requests) != 6 || len(m.toolApprovals.entries) != 0 {
		t.Fatal("lecture refusée transmise ou accord créé par ls/read")
	}
}

func TestAutomaticListRejectsLink(t *testing.T) {
	m, tr := newNativeToolLoop(t, toolCallStream("ls", `{"path":"docs"}`))
	if err := os.Symlink(t.TempDir(), "docs"); err != nil {
		t.Fatal(err)
	}
	submitModelTest(m, "Liste docs avec ls.")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 1 || len(m.conversation.Messages) != 0 || !strings.Contains(transcript(m), "× ls  docs") {
		t.Fatalf("lien accepté : %d requêtes, %s", len(tr.requests), transcript(m))
	}
}
