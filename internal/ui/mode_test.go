package ui

import (
	"context"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

func TestModePickerIndicatorPersistenceAndSafeguards(t *testing.T) {
	path := temporaryChoicePath(t)
	b := &modelBackend{models: []string{"first", "second"}}
	bash := agent.NewShellTool("bash", uiFakeShell{}, "")
	selection, err := agent.SelectTools([]agent.Tool{bash}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), agent.NewFromCatalog(b, "first"), SessionInfo{Provider: "ollama", Model: "first", Tools: selection}, false)
	m.actions.Connect = func(context.Context, string) (Catalog, error) { return b.catalog(), nil }
	m.actions.WithoutLogin = m.actions.Connect
	m.useChoiceFile()

	if m.mode != agent.ToolModeNormal || strings.Contains(m.header(), "YOLO") {
		t.Fatalf("mode initial inattendu : %v / %q", m.mode, m.header())
	}

	// Ouvrir le sélecteur /mode : Normal est présélectionné ; collage et fenêtre trop petite ne peuvent activer YOLO.
	submitModelTest(m, "/mode")
	if m.modePicker == nil || m.modePicker.cursor != 0 {
		t.Fatal("sélecteur /mode non ouvert sur Normal")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown, Paste: true})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter, Paste: true})
	if m.mode != agent.ToolModeNormal || m.modePicker == nil || m.modePicker.cursor != 0 {
		t.Fatal("un collage a agi sur /mode")
	}
	m.resize(40, 6)
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	if m.mode != agent.ToolModeNormal || m.modePicker == nil || !strings.Contains(m.View(), "Enlarge") {
		t.Fatalf("YOLO activé malgré un avertissement masqué : %v / %s", m.mode, m.View())
	}
	key(m, tea.KeyEsc)
	if m.modePicker != nil || m.mode != agent.ToolModeNormal {
		t.Fatal("Échap doit fermer /mode sans changer de mode")
	}

	// Sélection explicite de YOLO dans une fenêtre suffisante.
	m.resize(80, 24)
	submitModelTest(m, "/mode")
	key(m, tea.KeyDown)
	view := m.View()
	if lipgloss.Height(view) != m.height || lipgloss.Width(view) != m.width || !strings.Contains(view, "YOLO") || !strings.Contains(view, ".agentignore") {
		t.Fatalf("panneau /mode incomplet : %q", view)
	}
	key(m, tea.KeyEnter)
	if m.mode != agent.ToolModeYOLO || m.modePicker != nil {
		t.Fatal("YOLO non activé")
	}

	// Indicateur permanent avec et sans couleur, y compris en fenêtre très basse.
	m.styles = palette{}
	if !strings.Contains(m.header(), "YOLO") || strings.Contains(m.header(), "\x1b") || !strings.Contains(m.View(), "YOLO") {
		t.Fatalf("indicateur YOLO sans couleur absent : %q", m.header())
	}
	m.styles = newPalette(true)
	if !strings.Contains(ansi.Strip(m.header()), "YOLO") {
		t.Fatalf("indicateur YOLO avec couleur absent : %q", m.header())
	}
	m.resize(30, 3)
	if !strings.Contains(ansi.Strip(m.footer()), "YOLO") {
		t.Fatalf("indicateur YOLO absent en fenêtre basse : %q", m.footer())
	}
	m.resize(80, 24)

	// /permissions reflète YOLO et les règles .agentignore.
	submitModelTest(m, "/permissions")
	for _, want := range []string{"Mode: YOLO", "without confirmation", ".agentignore"} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent de /permissions : %s", want, m.inspection)
		}
	}

	// /clear et changement de modèle / fournisseur conservent YOLO ; /tools disable reste respecté.
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/compact")
	if m.compactConsent != consentManualCompact || m.turn != nil {
		t.Fatal("YOLO ne doit pas lever la confirmation de /compact")
	}
	key(m, tea.KeyEsc)

	submitModelTest(m, "/clear")
	if m.mode != agent.ToolModeYOLO || !strings.Contains(m.welcome(), "YOLO") || !strings.Contains(ansi.Strip(m.header()), "YOLO") {
		t.Fatal("YOLO perdu après /clear")
	}
	finishSelection(t, m, submitModelTest(m, "/model"))
	key(m, tea.KeyDown)
	pickModel(t, m)
	if m.mode != agent.ToolModeYOLO || !strings.Contains(ansi.Strip(m.header()), "YOLO") {
		t.Fatal("YOLO perdu après changement de modèle")
	}
	submitModelTest(m, "/tools disable bash")
	if !strings.Contains(m.inspection, "bash: disabled") {
		t.Fatalf("bash non désactivé en YOLO : %s", m.inspection)
	}

	// Argument invalide sur /mode : aide sans changer le mode ; /mode normal revient au mode normal.
	submitModelTest(m, "/mode inconnu")
	if m.mode != agent.ToolModeYOLO || !strings.Contains(m.inspection, "Usage: /mode") {
		t.Fatalf("commande /mode invalide : %v / %s", m.mode, m.inspection)
	}
	submitModelTest(m, "/mode normal")
	if m.mode != agent.ToolModeNormal || strings.Contains(ansi.Strip(m.header()), "YOLO") {
		t.Fatalf("retour au mode normal incomplet : %v / %q", m.mode, m.header())
	}

	// La relance repart toujours en mode Normal et state.json ne mémorise pas YOLO.
	submitModelTest(m, "/mode yolo")
	assertChoice(t, path, "ollama", "second")
	fresh := newTUI(t.Context(), agent.NewFromCatalog(b, "second"), SessionInfo{Provider: "ollama", Model: "second"}, false)
	fresh.useChoiceFile()
	if fresh.mode != agent.ToolModeNormal || strings.Contains(fresh.header(), "YOLO") {
		t.Fatal("YOLO ne doit jamais persister au lancement suivant")
	}
}

func TestShellNormalVsYOLOInTUI(t *testing.T) {
	launches := 0
	tool := agent.NewShellTool("bash", uiFakeShell{run: func(_ context.Context, req agent.ShellRequest) (agent.ShellResult, error) {
		launches++
		return agent.ShellResult{Output: "OUT:" + req.Command + "\n"}, nil
	}}, "")
	selection, err := agent.SelectTools([]agent.Tool{tool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := &localTransport{streams: []string{
		numberedToolCall(1, "bash", `{"command":"echo maki"}`),
		numberedToolCall(2, "bash", `{"command":"echo maki"}`),
		answeredRead,
	}}
	m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{tr}, "test"), SessionInfo{Provider: "ollama", Model: "test", Tools: selection}, false)

	// En mode Normal : accord requis ; refus empêche le lancement.
	submitModelTest(m, "Normal")
	awaitToolConsent(t, m, "bash")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if launches != 0 || len(tr.requests) != 1 {
		t.Fatalf("mode normal : launches=%d requests=%d", launches, len(tr.requests))
	}

	// En mode YOLO : exécution sans confirmation.
	submitModelTest(m, "/mode yolo")
	submitModelTest(m, "YOLO")
	finishToolTurnWithoutPrompt(t, m)
	if launches != 1 || len(tr.requests) != 3 || !strings.Contains(transcript(m), "OUT:echo maki") {
		t.Fatalf("mode YOLO : launches=%d requests=%d fil=%s", launches, len(tr.requests), transcript(m))
	}
}

func TestModeCommandInTextModeAndRedirectedInput(t *testing.T) {
	a, p := contextAgent(t)
	var outBuf strings.Builder
	out := &terminalText{file: &outBuf, conversation: initialContext(true)}
	if err := out.runText(t.Context(), a, strings.NewReader("/mode\n/mode yolo\n"), false); err != nil {
		t.Fatal(err)
	}
	if len(p.inputs) != 0 || strings.Count(outBuf.String(), "Approval modes are available in full-screen mode.") != 2 {
		t.Fatalf("mode texte : inputs=%v out=%q", p.inputs, outBuf.String())
	}

	script := &terminalText{file: io.Discard, conversation: initialContext(false)}
	if err := script.runText(t.Context(), a, strings.NewReader("/mode yolo\n"), false); err != nil {
		t.Fatal(err)
	}
	if len(p.inputs) != 1 || p.inputs[0][0].Content != "/mode yolo" {
		t.Fatalf("script redirigé : %+v", p.inputs)
	}
}
