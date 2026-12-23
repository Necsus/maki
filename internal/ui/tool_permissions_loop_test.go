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

func TestExternalToolApprovalAndRevocation(t *testing.T) {
	for _, tool := range []string{"ls", "read", "find", "grep"} {
		t.Run(tool, func(t *testing.T) {
			dir := externalToolFixture(t)
			if tool == "grep" {
				writeToolFixture(t, filepath.Join(dir, ".gitignore"), "ignore.txt\n")
				writeToolFixture(t, filepath.Join(dir, "ignore.txt"), "témoin ignoré\n")
			}
			args := externalToolArgs(t, tool, dir)
			other := externalToolArgs(t, tool, externalToolFixture(t))
			m, tr := newNativeToolLoop(t,
				numberedToolCall(1, tool, args), answeredRead, numberedToolCall(2, tool, args), answeredRead,
				numberedToolCall(3, tool, args), answeredRead, numberedToolCall(4, tool, other), numberedToolCall(5, tool, args),
			)
			for i, decision := range []tea.KeyType{tea.KeyCtrlY, tea.KeyCtrlG} {
				submitModelTest(m, "Accède à la cible fictive")
				awaitToolConsent(t, m, tool)
				if len(tr.requests) != 2*i+1 || len(m.toolApprovals.entries) != 0 {
					t.Fatal("envoi ou accord implicite avant décision")
				}
				checkPendingToolConsent(t, m, tool)
				key(m, decision)
				finishToolTurnWithoutPrompt(t, m)
			}
			submitModelTest(m, "Même accès")
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 6 || !strings.Contains(m.response(m.current()), "Accord de session réutilisé.") ||
				!strings.Contains(m.response(m.current()), "✓ "+tool) {
				t.Fatal(transcript(m))
			}
			if tool == "grep" {
				for _, i := range []int{1, 3, 5} {
					input := tr.requests[i].Input
					if len(input) == 0 {
						t.Fatal("relance sans résultat")
					}
					out := input[len(input)-1].Output
					if out == nil || !strings.Contains(*out, "témoin fictif") ||
						strings.Contains(*out, "ignore.txt") || strings.Contains(*out, "témoin ignoré") {
						t.Fatalf("résultat grep extérieur incorrect : %+v", input)
					}
				}
			}
			submitModelTest(m, "Une autre cible")
			awaitToolConsent(t, m, tool)
			key(m, tea.KeyEsc)
			finishToolTurnWithoutPrompt(t, m)
			checkToolRevocation(t, m, tool)
			submitModelTest(m, "Même appel après révocation")
			awaitToolConsent(t, m, tool)
			key(m, tea.KeyCtrlC)
			for m.turn != nil {
				m.Update(m.turn.next())
			}
			if len(tr.requests) != 8 || len(m.toolApprovals.entries) != 0 || !strings.Contains(m.current().notice, "Génération interrompue.") {
				t.Fatal("envoi ou accord après refus/annulation")
			}
		})
	}
}

func checkPendingToolConsent(t *testing.T, m *tui, tool string) {
	t.Helper()
	view := strings.Join(strings.Fields(m.View()), " ")
	for _, want := range []string{"Outil : " + tool, `path="/`, "Cible hors du dossier de lancement",
		`Ollama / "test"`, "Ctrl+Y", "Ctrl+G", "Échap", "révocation", "/clear"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q absent du dialogue : %s", want, view)
		}
	}
	key(m, tea.KeyEnter)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlG, Paste: true})
	m.resize(20, 3)
	key(m, tea.KeyCtrlG)
	key(m, tea.KeyCtrlY)
	m.resize(100, 25)
	if m.toolConsent == nil {
		t.Fatal("une interaction implicite ou invisible a autorisé l’appel")
	}
}

func checkToolRevocation(t *testing.T, m *tui, tool string) {
	t.Helper()
	before := m.conversation
	if cmd := submitModelTest(m, "/permissions"); cmd != nil || m.turn != nil || !strings.Contains(m.inspection, `#1  `+tool+`  path="/`) {
		t.Fatalf("consultation non locale ou incomplète : %s", m.inspection)
	}
	if cmd := submitModelTest(m, "/permissions revoke 1"); cmd != nil || m.turn != nil ||
		len(m.toolApprovals.entries) != 0 || !strings.Contains(m.inspection, "Accord #1 révoqué") || m.conversation != before {
		t.Fatalf("révocation non locale ou contexte modifié : %s", m.inspection)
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
			key(m, tea.KeyCtrlG)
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
	m, tr := newNativeToolLoop(t, toolCallStream("find", args), answeredRead, numberedToolCall(2, "find", args))
	submitModelTest(m, "Cherche les textes fictifs")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyCtrlG)
	finishToolTurnWithoutPrompt(t, m)
	before := m.conversation
	other := externalToolFixture(t)
	if err := os.Rename(dir, filepath.Join(other, "ancienne")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, dir); err != nil {
		t.Fatal(err)
	}
	submitModelTest(m, "Même recherche, cible devenue interdite")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 3 || m.conversation != before || !strings.Contains(transcript(m), "× find") {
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
	if len(tr.requests) != 1 || strings.Count(text, "✓ ls") != 1 || !strings.Contains(text, "Résultats du lot non envoyés : 1.") {
		t.Fatal(text)
	}
}

func TestToolSessionApprovalDoesNotDependOnProviderName(t *testing.T) {
	for _, provider := range []string{"openai", "fournisseur-fictif"} {
		t.Run(provider, func(t *testing.T) {
			args := externalToolArgs(t, "ls", externalToolFixture(t))
			m, tr := newNativeToolLoop(t, toolCallStream("ls", args), answeredRead,
				numberedToolCall(2, "ls", args), answeredRead)
			m.session.Provider, m.session.Profile = provider, "profil-fictif"
			submitModelTest(m, "Liste la cible fictive")
			awaitToolConsent(t, m, "ls")
			view := strings.Join(strings.Fields(m.View()), " ")
			if !strings.Contains(view, "Ctrl+G") || provider == "openai" && !strings.Contains(view, `profil "profil-fictif"`) {
				t.Fatal(view)
			}
			key(m, tea.KeyCtrlG)
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 2 || len(m.toolApprovals.entries) != 1 {
				t.Fatal("accord de session non enregistré")
			}
			submitModelTest(m, "Même accès")
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 4 || !strings.Contains(m.response(m.current()), "Accord de session réutilisé.") {
				t.Fatal(transcript(m))
			}
		})
	}
}

func TestToolApprovalsSurviveCompactAndClearButNotNewSession(t *testing.T) {
	args := externalToolArgs(t, "find", externalToolFixture(t))
	m, tr := newNativeToolLoop(t, toolCallStream("find", args), answeredRead, compactStream,
		numberedToolCall(2, "find", args), answeredRead, numberedToolCall(3, "find", args), answeredRead, toolCallStream("find", args))
	submitModelTest(m, "Cherche les textes fictifs")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyCtrlG)
	finishToolTurnWithoutPrompt(t, m)
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)
	checkReadInspection(t, m, "Résumé de l’essai.")
	submitModelTest(m, "Recherche après compactage")
	finishToolTurnWithoutPrompt(t, m)
	if !strings.Contains(tr.requests[3].Input[0].Content, "Résumé de l’essai.") {
		t.Fatal("le résumé n’a pas été réutilisé")
	}
	tools := m.session.Tools
	submitModelTest(m, "/clear")
	if len(m.conversation.Messages) != 0 || m.session.Tools != tools {
		t.Fatal("/clear a conservé le contexte ou modifié la sélection d’outils")
	}
	submitModelTest(m, "Recherche après /clear")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 7 || len(tr.requests[5].Input) != 1 || !strings.Contains(transcript(m), "Accord de session réutilisé.") {
		t.Fatal("le contexte a suivi /clear ou l’accord a disparu")
	}
	fresh := newTUI(t.Context(), m.agent, m.session, false)
	submitModelTest(fresh, "Recherche dans une nouvelle session")
	awaitToolConsent(t, fresh, "find")
	key(fresh, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, fresh)
	if len(tr.requests) != 8 {
		t.Fatal("l’accord a suivi dans la nouvelle session")
	}
}

func TestToolApprovalDoesNotFollowHistoryToCompatibleProvider(t *testing.T) {
	dir := externalToolFixture(t)
	args := externalToolArgs(t, "find", dir)
	m, _ := newNativeToolLoop(t, toolCallStream("find", args), answeredRead)
	submitModelTest(m, "Cherche les textes fictifs")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyCtrlG)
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
	checkReadInspection(t, m, `Appel "find"`, filepath.Join(dir, "temoin.txt"))
	submitModelTest(m, "Question ordinaire pour le nouveau fournisseur")
	finishToolTurnWithoutPrompt(t, m)
	if got := remote.requests[0].Input[2].Output; got == nil || !strings.Contains(*got, filepath.Join(dir, "temoin.txt")) {
		t.Fatalf("résultat absent de l’envoi : %+v", remote.requests)
	}
	submitModelTest(m, "Nouvel accès chez ce fournisseur")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if len(remote.requests) != 2 || len(m.toolApprovals.entries) != 0 {
		t.Fatal("accord transféré au nouveau fournisseur")
	}
}
