//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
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

func externalToolFixture(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeToolFixture(t, filepath.Join(dir, "temoin.txt"), "témoin fictif\n")
	return dir
}

func externalToolArgs(t *testing.T, tool, dir string) string {
	t.Helper()
	args := map[string]any{"path": dir}
	switch tool {
	case "read":
		args["path"] = filepath.Join(dir, "temoin.txt")
	case "find":
		args["pattern"] = "*.txt"
	case "grep":
		args["pattern"] = "témoin"
	}
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestExternalToolApprovalIsAlwaysOneShot(t *testing.T) {
	for _, tool := range []string{"ls", "read", "find", "grep"} {
		t.Run(tool, func(t *testing.T) {
			dir := externalToolFixture(t)
			if tool == "grep" {
				writeToolFixture(t, filepath.Join(dir, ".gitignore"), "ignore.txt\n")
				writeToolFixture(t, filepath.Join(dir, "ignore.txt"), "témoin ignoré\n")
			}
			args := externalToolArgs(t, tool, dir)
			m, tr := newNativeToolLoop(t,
				numberedToolCall(1, tool, args), answeredRead,
				numberedToolCall(2, tool, args),
				numberedToolCall(3, tool, args),
			)
			submitModelTest(m, "Accède à la cible fictive")
			awaitToolConsent(t, m, tool)
			if len(tr.requests) != 1 {
				t.Fatal("envoi implicite avant décision")
			}
			checkPendingToolConsent(t, m, tool)
			key(m, tea.KeyCtrlY)
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 2 || !strings.Contains(m.response(m.current()), "✓ "+tool) {
				t.Fatal(transcript(m))
			}
			if tool == "grep" {
				input := tr.requests[1].Input
				if len(input) == 0 {
					t.Fatal("relance sans résultat")
				}
				out := input[len(input)-1].Output
				if out == nil || !strings.Contains(*out, "témoin fictif") ||
					strings.Contains(*out, "ignore.txt") || strings.Contains(*out, "témoin ignoré") {
					t.Fatalf("résultat grep extérieur incorrect : %+v", input)
				}
			}

			// Même cible, même outil, mêmes arguments : nouvel accord obligatoire.
			before := m.conversation
			submitModelTest(m, "Même accès")
			awaitToolConsent(t, m, tool)
			key(m, tea.KeyEsc)
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 3 || m.conversation != before || !strings.Contains(m.response(m.current()), "Approval denied") {
				t.Fatalf("accord réutilisé ou résultat transmis après refus : %d requêtes, %s", len(tr.requests), transcript(m))
			}

			checkPermissionsNotice(t, m)

			submitModelTest(m, "Troisième appel interrompu")
			awaitToolConsent(t, m, tool)
			key(m, tea.KeyCtrlC)
			for m.turn != nil {
				m.Update(m.turn.next())
			}
			if len(tr.requests) != 4 || !strings.Contains(m.current().notice, "Generation interrupted.") {
				t.Fatal("envoi après annulation")
			}
		})
	}
}

func checkPendingToolConsent(t *testing.T, m *tui, tool string) {
	t.Helper()
	view := strings.Join(strings.Fields(m.View()), " ")
	for _, want := range []string{"Tool: " + tool, `path="/`, "Target outside the launch directory",
		`Ollama / "test"`, "Ctrl+Y", "Esc", "This approval applies to this call only.", "/clear"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q absent du dialogue : %s", want, view)
		}
	}
	if strings.Contains(view, "Ctrl+G") || strings.Contains(view, "Allow for this session") {
		t.Fatalf("accord de session proposé : %s", view)
	}
	key(m, tea.KeyEnter)
	key(m, tea.KeyCtrlG)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlY, Paste: true})
	m.resize(20, 3)
	key(m, tea.KeyCtrlY)
	m.resize(100, 25)
	if m.toolConsent == nil {
		t.Fatal("une interaction implicite ou invisible a autorisé l’appel")
	}
}

func checkPermissionsNotice(t *testing.T, m *tui) {
	t.Helper()
	before := m.conversation
	if cmd := submitModelTest(m, "/permissions"); cmd != nil || m.turn != nil ||
		!strings.Contains(m.inspection, "No session approvals") || m.conversation != before {
		t.Fatalf("consultation /permissions incorrecte : %s", m.inspection)
	}
}

func TestToolApprovalDoesNotCoverNewPatternOrReadRange(t *testing.T) {
	for _, tc := range []struct{ tool, original, changed string }{
		{"find", `"pattern":"*.txt"`, `"pattern":"temoin.txt"`},
		{"read", `"path":`, `"line_count":1,"path":`},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			args := externalToolArgs(t, tc.tool, externalToolFixture(t))
			m, tr := newNativeToolLoop(t, toolCallStream(tc.tool, args), answeredRead,
				numberedToolCall(2, tc.tool, strings.Replace(args, tc.original, tc.changed, 1)))
			submitModelTest(m, "Accède à la cible fictive")
			awaitToolConsent(t, m, tc.tool)
			key(m, tea.KeyCtrlY)
			finishToolTurnWithoutPrompt(t, m)
			submitModelTest(m, "Même cible, autre argument")
			awaitToolConsent(t, m, tc.tool)
			key(m, tea.KeyEsc)
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 3 {
				t.Fatal("résultat envoyé malgré le refus")
			}
		})
	}
}

func TestToolApprovalRechecksExternalTarget(t *testing.T) {
	dir := externalToolFixture(t)
	args := externalToolArgs(t, "find", dir)
	m, tr := newNativeToolLoop(t, toolCallStream("find", args))
	before := m.conversation
	submitModelTest(m, "Cherche les textes fictifs")
	awaitToolConsent(t, m, "find")
	other := externalToolFixture(t)
	if err := os.Rename(dir, filepath.Join(other, "ancienne")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, dir); err != nil {
		t.Fatal(err)
	}
	key(m, tea.KeyCtrlY)
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 1 || m.conversation != before || !strings.Contains(transcript(m), "× find") {
		t.Fatal(transcript(m))
	}
}

func TestOutOfScopeToolInBatch(t *testing.T) {
	args := externalToolArgs(t, "find", externalToolFixture(t))
	m, tr := newNativeToolLoop(t, toolBatchStream(
		agent.ToolCall{CallID: "c1", Name: "ls", Arguments: `{"path":"."}`},
		agent.ToolCall{CallID: "c2", Name: "find", Arguments: args},
		agent.ToolCall{CallID: "c3", Name: "ls", Arguments: `{"path":"."}`},
	))
	submitModelTest(m, "Vérifie le lot")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	text := transcript(m)
	if len(tr.requests) != 1 || strings.Count(text, "✓ ls") != 1 || !strings.Contains(text, "Batch results not sent: 1.") {
		t.Fatal(text)
	}
}

func TestToolApprovalIsUniformAcrossProviders(t *testing.T) {
	for _, provider := range []string{"openai", "fournisseur-fictif"} {
		t.Run(provider, func(t *testing.T) {
			args := externalToolArgs(t, "ls", externalToolFixture(t))
			m, tr := newNativeToolLoop(t, toolCallStream("ls", args), answeredRead,
				numberedToolCall(2, "ls", args))
			m.session.Provider, m.session.Profile = provider, "profil-fictif"
			submitModelTest(m, "Liste la cible fictive")
			awaitToolConsent(t, m, "ls")
			view := strings.Join(strings.Fields(m.View()), " ")
			if strings.Contains(view, "Ctrl+G") || provider == "openai" && !strings.Contains(view, `profile "profil-fictif"`) {
				t.Fatal(view)
			}
			key(m, tea.KeyCtrlY)
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 2 {
				t.Fatal("premier appel non exécuté")
			}
			submitModelTest(m, "Même accès")
			awaitToolConsent(t, m, "ls")
			key(m, tea.KeyEsc)
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 3 {
				t.Fatal("accord réutilisé sur le deuxième appel")
			}
		})
	}
}

func TestToolApprovalHistoryAcrossCompactClearAndProviderSwitch(t *testing.T) {
	dir := externalToolFixture(t)
	args := externalToolArgs(t, "find", dir)
	m, tr := newNativeToolLoop(t, toolCallStream("find", args), answeredRead, compactStream)
	submitModelTest(m, "Cherche les textes fictifs")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyCtrlY)
	finishToolTurnWithoutPrompt(t, m)
	remote := &localTransport{streams: []string{answeredRead, numberedToolCall(2, "find", args)}}
	m.actions.Connect = func(context.Context, string) (Catalog, error) {
		return Catalog{
			List: func(context.Context) ([]string, error) { return []string{"distant"}, nil },
			Pick: func(model string) *agent.Agent {
				return agent.NewFromCatalog(simulatedResponsesProvider{remote}, model)
			},
		}, nil
	}
	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode")
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)
	checkReadInspection(t, m, `Call "find"`, filepath.Join(dir, "temoin.txt"))
	submitModelTest(m, "Question ordinaire pour le nouveau fournisseur")
	finishToolTurnWithoutPrompt(t, m)
	if got := remote.requests[0].Input[2].Output; got == nil || !strings.Contains(*got, filepath.Join(dir, "temoin.txt")) {
		t.Fatalf("résultat absent de l’envoi : %+v", remote.requests)
	}
	submitModelTest(m, "Nouvel accès chez ce fournisseur")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if len(remote.requests) != 2 || len(tr.requests) != 2 {
		t.Fatal("résultat refusé transmis chez le nouveau fournisseur")
	}
	submitModelTest(m, "/clear")
	if len(m.conversation.Messages) != 0 {
		t.Fatal("/clear a conservé le contexte")
	}
}
