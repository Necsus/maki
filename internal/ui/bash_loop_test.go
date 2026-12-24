package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

type uiFakeBash struct {
	run func(context.Context, agent.BashRequest) (agent.BashResult, error)
}

func (f uiFakeBash) Run(ctx context.Context, req agent.BashRequest) (agent.BashResult, error) {
	return f.run(ctx, req)
}

func TestBashLiveProgressNeutralizesTerminalSequencesAndDoesNotDuplicate(t *testing.T) {
	var launches int
	bashTool := agent.NewBashTool(uiFakeBash{run: func(_ context.Context, req agent.BashRequest) (agent.BashResult, error) {
		launches++
		if req.OnOutput != nil {
			req.OnOutput("\x1b[31mPROGRESSION\x1b]0;titre\x07")
		}
		return agent.BashResult{Output: "\x1b[32mRESULTAT_FINAL\x1b[0m\n"}, nil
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

	sawProgress := false
	for m.turn != nil {
		msg := m.turn.next()
		m.Update(msg)
		if fm, ok := msg.(fragmentMsg); ok && fm.progress != nil {
			sawProgress = true
			view := m.response(m.current())
			if !strings.Contains(view, "… bash") || !strings.Contains(view, "PROGRESSION") || strings.Contains(view, "\x1b]0;") {
				t.Fatalf("progression mal neutralisée : %q", view)
			}
		}
	}
	if !sawProgress || launches != 1 || len(tr.requests) != 2 {
		t.Fatalf("progression=%v launches=%d requêtes=%d", sawProgress, launches, len(tr.requests))
	}
	view := m.response(m.current())
	if strings.Contains(view, "… bash") || !strings.Contains(view, "✓ bash  echo ok") || !strings.Contains(view, "RESULTAT_FINAL") || strings.Contains(view, "\x1b[32m") {
		t.Fatalf("trace finale inattendue : %q", view)
	}
	out := tr.requests[1].Input[len(tr.requests[1].Input)-1].Output
	if out == nil || !strings.Contains(*out, "RESULTAT_FINAL") || strings.Contains(*out, "PROGRESSION") {
		t.Fatalf("résultat transmis au modèle inattendu : %+v", tr.requests[1].Input)
	}
}

func TestBashProviderSwitchKeepsCompletedResultAndExcludesInterruptedAttempt(t *testing.T) {
	launches := 0
	bashTool := agent.NewBashTool(uiFakeBash{run: func(_ context.Context, _ agent.BashRequest) (agent.BashResult, error) {
		launches++
		if launches == 1 {
			return agent.BashResult{Output: "TEMOIN_SYNTHETIQUE\n"}, nil
		}
		return agent.BashResult{Output: "SORTIE_INTERROMPUE\n", Outcome: agent.BashInterrupted}, nil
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
	m.actions.Connect = func(context.Context, string) (Catalog, error) {
		return Catalog{
			List: func(context.Context) ([]string, error) { return []string{"distant"}, nil },
			Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(simulatedResponsesProvider{remote}, model) },
		}, nil
	}
	submitModelTest(m, "Premier essai")
	finishToolTurnWithoutPrompt(t, m)

	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode")
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)

	submitModelTest(m, "Second essai interrompu")
	finishToolTurnWithoutPrompt(t, m)
	if len(remote.requests) != 1 {
		t.Fatalf("relance après interruption : %d requêtes", len(remote.requests))
	}
	// Le résultat réussi du premier fournisseur a suivi, mais la sortie interrompue reste hors contexte.
	if got := remote.requests[0].Input[2].Output; got == nil || !strings.Contains(*got, "TEMOIN_SYNTHETIQUE") {
		t.Fatalf("résultat précédent absent : %+v", remote.requests[0].Input)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "SORTIE_INTERROMPUE") || !strings.Contains(m.inspection, "TEMOIN_SYNTHETIQUE") {
		t.Fatalf("contexte incohérent après interruption : %s", m.inspection)
	}
}

func TestBashUnavailableOmittedFromContextEvenWhenSelected(t *testing.T) {
	opt := "bash"
	selection, err := agent.SelectTools([]agent.Tool{agent.NewBashTool(nil, "confinement absent")}, &opt)
	if err != nil {
		t.Fatal(err)
	}
	tr := &localTransport{streams: []string{answeredRead}}
	m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{tr}, "test"), SessionInfo{Provider: "ollama", Model: "test", Tools: selection}, false)
	submitModelTest(m, "Bonjour")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 1 || len(tr.requests[0].Tools) != 0 {
		t.Fatalf("bash proposé sans confinement : %+v", tr.requests)
	}
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, `"bash"`) {
		t.Fatalf("bash visible dans /context : %s", m.inspection)
	}
}
