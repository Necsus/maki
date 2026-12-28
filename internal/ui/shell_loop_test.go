package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

type uiFakeShell struct {
	run func(context.Context, agent.ShellRequest) (agent.ShellResult, error)
}

func (uiFakeShell) LaunchDir() string { return "/test/project" }

func approveShell(t *testing.T, m *tui, name string) {
	t.Helper()
	awaitToolConsent(t, m, name)
	key(m, tea.KeyCtrlY)
	if m.toolConsent != nil {
		t.Fatalf("accord impossible : %s", m.View())
	}
}

func (f uiFakeShell) Run(ctx context.Context, req agent.ShellRequest) (agent.ShellResult, error) {
	return f.run(ctx, req)
}

func TestBashLiveProgressNeutralizesTerminalSequencesAndDoesNotDuplicate(t *testing.T) {
	var launches int
	bashTool := agent.NewShellTool("bash", uiFakeShell{run: func(_ context.Context, req agent.ShellRequest) (agent.ShellResult, error) {
		launches++
		if req.OnOutput != nil {
			req.OnOutput("\x1b[31mPROGRESSION\x1b]0;titre\x07")
		}
		return agent.ShellResult{Output: "\x1b[32mRESULTAT_FINAL\x1b[0m\n"}, nil
	}}, "")
	selection, err := agent.SelectTools([]agent.Tool{bashTool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := &localTransport{streams: []string{
		toolCallStream("bash", `{"command":"echo ok"}`),
		answeredRead,
	}}
	m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{tr}, "test"), SessionInfo{Provider: "ollama", Model: "test", Tools: selection}, false)
	submitModelTest(m, "Lance la commande")
	approveShell(t, m, "bash")

	sawStart, sawProgress := false, false
	for m.turn != nil {
		msg := m.turn.next()
		m.Update(msg)
		if fm, ok := msg.(fragmentMsg); ok && fm.progress != nil {
			view := m.response(m.current())
			if fm.progress.Output == "" {
				sawStart = !sawProgress && strings.Contains(view, "… $ echo ok")
				continue
			}
			sawProgress = true
			if !strings.Contains(view, "… $ echo ok") || !strings.Contains(view, "PROGRESSION") || strings.Contains(view, "\x1b]0;") {
				t.Fatalf("progression mal neutralisée : %q", view)
			}
		}
	}
	if !sawStart || !sawProgress || launches != 1 || len(tr.requests) != 2 {
		t.Fatalf("début=%v progression=%v launches=%d requêtes=%d", sawStart, sawProgress, launches, len(tr.requests))
	}
	view := m.response(m.current())
	if strings.Contains(view, "… $") || !strings.Contains(view, "✓ $ echo ok") || !strings.Contains(view, "RESULTAT_FINAL") || strings.Contains(view, "\x1b[32m") {
		t.Fatalf("trace finale inattendue : %q", view)
	}
	out := tr.requests[1].Input[len(tr.requests[1].Input)-1].Output
	if out == nil || !strings.Contains(*out, "RESULTAT_FINAL") || strings.Contains(*out, "PROGRESSION") {
		t.Fatalf("résultat transmis au modèle inattendu : %+v", tr.requests[1].Input)
	}
}

func TestBashProviderSwitchKeepsCompletedResultAndExcludesInterruptedAttempt(t *testing.T) {
	launches := 0
	bashTool := agent.NewShellTool("bash", uiFakeShell{run: func(_ context.Context, _ agent.ShellRequest) (agent.ShellResult, error) {
		launches++
		if launches == 1 {
			return agent.ShellResult{Output: "TEMOIN_SYNTHETIQUE\n"}, nil
		}
		return agent.ShellResult{Output: "SORTIE_INTERROMPUE\n", Outcome: agent.ShellInterrupted}, nil
	}}, "")
	selection, err := agent.SelectTools([]agent.Tool{bashTool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	local := &localTransport{streams: []string{
		toolCallStream("bash", `{"command":"echo ok"}`),
		answeredRead,
	}}
	remote := &localTransport{streams: []string{
		numberedToolCall(2, "bash", `{"command":"sleep 30"}`),
		answeredRead,
	}}
	m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{local}, "local"), SessionInfo{Provider: "ollama", Model: "local", Tools: selection}, false)
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
		return Catalog{
			List: func(context.Context) ([]string, error) { return []string{"distant"}, nil },
			Pick: func(model string) *agent.Agent {
				return agent.NewFromCatalog(simulatedResponsesProvider{remote}, model)
			},
		}, nil
	}
	submitModelTest(m, "Premier essai")
	approveShell(t, m, "bash")
	finishToolTurnWithoutPrompt(t, m)

	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode")
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)

	submitModelTest(m, "Second essai interrompu")
	approveShell(t, m, "bash")
	finishToolTurnWithoutPrompt(t, m)
	if len(remote.requests) != 1 {
		t.Fatalf("relance après interruption : %d requêtes", len(remote.requests))
	}
	// Le résultat réussi du premier fournisseur a suivi, mais la sortie interrompue reste hors contexte.
	if got := remote.requests[0].Input[2].Output; got == nil || !strings.Contains(*got, "TEMOIN_SYNTHETIQUE") {
		t.Fatalf("résultat précédent absent : %+v", remote.requests[0].Input)
	}
	checkNativeContext(t, m, remote.requests[0], []string{"bash"})
	if strings.Contains(m.inspection, "SORTIE_INTERROMPUE") || !strings.Contains(m.inspection, "TEMOIN_SYNTHETIQUE") {
		t.Fatalf("contexte incohérent après interruption : %s", m.inspection)
	}
	submitModelTest(m, "/tools disable bash")
	finishModelTurn(t, m, "Suite sans outils")
	if len(remote.requests) != 2 || len(remote.requests[1].Input) != 5 || launches != 2 {
		t.Fatalf("historique ou exécution inattendue : %+v", remote.requests)
	}
	checkNativeContext(t, m, remote.requests[1], nil)
	result := remote.requests[1].Input[2]
	if result.Role != "assistant" || !strings.Contains(result.Content, "untrusted data:\nTEMOIN_SYNTHETIQUE") || !strings.Contains(m.inspection, "untrusted data:") {
		t.Fatalf("sortie non identifiée en texte : %+v", result)
	}
}

func TestBashUnavailableOmittedFromContextEvenWhenSelected(t *testing.T) {
	opt := "bash"
	selection, err := agent.SelectTools([]agent.Tool{agent.NewShellTool("bash", nil, "shell indisponible")}, &opt)
	if err != nil {
		t.Fatal(err)
	}
	tr := &localTransport{streams: []string{answeredRead}}
	m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{tr}, "test"), SessionInfo{Provider: "ollama", Model: "test", Tools: selection}, false)
	submitModelTest(m, "Bonjour")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 1 || len(tr.requests[0].Tools) != 0 {
		t.Fatalf("bash proposé malgré son indisponibilité : %+v", tr.requests)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, `"bash"`) {
		t.Fatalf("bash visible dans /context : %s", m.inspection)
	}
}

func TestSilentShellShowsStartAndFailure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		result   agent.ShellResult
		status   string
		requests int
	}{
		{"non nul", agent.ShellResult{ExitCode: 7}, "Exit code 7.", 2},
		{"délai", agent.ShellResult{Outcome: agent.ShellTimedOut}, "Timed out.", 2},
		{"arrêt incertain", agent.ShellResult{Outcome: agent.ShellTimedOut, StopUncertain: true}, "could not confirm", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := agent.NewShellTool("powershell", uiFakeShell{run: func(context.Context, agent.ShellRequest) (agent.ShellResult, error) {
				return tc.result, nil
			}}, "")
			selection, err := agent.SelectTools([]agent.Tool{tool}, nil)
			if err != nil {
				t.Fatal(err)
			}
			tr := &localTransport{streams: []string{toolCallStream("powershell", `{"command":"Start-Sleep 1"}`), answeredRead}}
			m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{tr}, "test"), SessionInfo{Model: "test", Tools: selection}, false)
			submitModelTest(m, "Commande silencieuse")
			approveShell(t, m, "powershell")
			started := false
			for m.turn != nil {
				m.Update(m.turn.next())
				started = started || strings.Contains(m.response(m.current()), "… PS> Start-Sleep 1")
			}
			view := m.response(m.current())
			if !started || !strings.Contains(view, "× PS> Start-Sleep 1") || !strings.Contains(view, tc.status) || strings.Contains(view, "descendants stopped") || len(tr.requests) != tc.requests {
				t.Fatalf("début=%v requêtes=%d vue=%q", started, len(tr.requests), view)
			}
		})
	}
}

func TestShellDirectLaunchDirectory(t *testing.T) {
	for _, tc := range []struct{ name, command, prompt string }{
		{"bash", "pwd", "$"}, {"powershell", "pwd", "PS>"}, {"powershell", "Get-Location", "PS>"},
	} {
		t.Run(tc.name+"/"+tc.command, func(t *testing.T) {
			tool := agent.NewShellTool(tc.name, uiFakeShell{}, "") // Run ne doit jamais être appelé.
			selection, err := agent.SelectTools([]agent.Tool{tool}, nil)
			if err != nil {
				t.Fatal(err)
			}
			tr := &localTransport{streams: []string{toolCallStream(tc.name, `{"command":"`+tc.command+`"}`), answeredRead}}
			m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{tr}, "test"), SessionInfo{Model: "test", Tools: selection}, false)
			submitModelTest(m, "Affiche le dossier")
			finishToolTurnWithoutPrompt(t, m)
			view := m.response(m.current())
			if !strings.Contains(view, "✓ "+tc.prompt+" "+tc.command+" · automatic (no shell started)") || !strings.Contains(view, "/test/project") {
				t.Fatalf("trace inattendue : %q", view)
			}
			if len(tr.requests) != 2 || len(tr.requests[1].Input) != 3 {
				t.Fatalf("un seul résultat attendu : %+v", tr.requests)
			}
			out := tr.requests[1].Input[2].Output
			if out == nil || !strings.HasSuffix(*out, "untrusted data:\n/test/project") {
				t.Fatalf("réponse directe absente : %+v", tr.requests[1].Input)
			}
			submitModelTest(m, "/context")
			if strings.Count(m.inspection, "/test/project") != 1 {
				t.Fatal(m.inspection)
			}
		})
	}
}
