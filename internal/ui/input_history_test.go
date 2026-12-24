package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

func checkRecall(t *testing.T, m *tui, arrow tea.KeyType, want string) {
	t.Helper()
	key(m, arrow)
	if got := m.editor.Value(); got != want || m.turn != nil {
		t.Fatalf("%s : saisie %q, attendu %q, tour actif : %t", arrow, got, want, m.turn != nil)
	}
}

func TestInputHistory(t *testing.T) {
	a, p := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{}, false)
	checkRecall(t, m, tea.KeyUp, "")
	finishModelTurn(t, m, "une")
	finishModelTurn(t, m, "deux")
	before := slices.Clone(m.conversation.Messages)
	typeKeys(m, "  brouillon ")
	checkRecall(t, m, tea.KeyUp, "deux")
	checkRecall(t, m, tea.KeyUp, "une")
	typeKeys(m, " !")
	checkRecall(t, m, tea.KeyUp, "une !")
	checkRecall(t, m, tea.KeyDown, "deux")
	checkRecall(t, m, tea.KeyDown, "  brouillon ")
	checkRecall(t, m, tea.KeyDown, "  brouillon ")
	checkRecall(t, m, tea.KeyUp, "deux")
	typeKeys(m, " bis")
	if len(p.inputs) != 2 || !slices.Equal(m.conversation.Messages, before) {
		t.Fatal("le rappel ou la modification a changé le contexte ou envoyé une requête")
	}
	key(m, tea.KeyEnter)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	want := append(before, agent.Message{Role: "user", Content: "deux bis"})
	if len(p.inputs) != 3 || !slices.Equal(p.inputs[2], want) {
		t.Fatalf("requêtes après modification : %#v", p.inputs)
	}
	checkRecall(t, m, tea.KeyUp, "deux bis")
	checkRecall(t, m, tea.KeyUp, "deux")
	checkRecall(t, m, tea.KeyUp, "une")
}

func TestInputHistoryAfterInterruptAndClear(t *testing.T) {
	a, p := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{}, false)
	finishModelTurn(t, m, "première")
	submitModelTest(m, "après")
	m.Update(m.turn.next())
	key(m, tea.KeyEsc)
	m.Update(nextTranscriptFragment(m))
	checkRecall(t, m, tea.KeyUp, "après")
	submitModelTest(m, "/clear")
	checkRecall(t, m, tea.KeyUp, "après")
	checkRecall(t, m, tea.KeyUp, "première")
	checkRecall(t, m, tea.KeyDown, "après")
	checkRecall(t, m, tea.KeyDown, "")
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "No messages in memory.") || len(p.inputs) != 2 {
		t.Fatal("le rappel a réintroduit un échange après /clear")
	}
	checkRecall(t, m, tea.KeyUp, "après")
	checkRecall(t, newTUI(t.Context(), a, SessionInfo{}, false), tea.KeyUp, "")
}

func TestInputHistoryEditorAndMenuPriority(t *testing.T) {
	a, _ := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{}, false)
	m.resize(20, 12)
	const question = "premier deuxième troisième"
	const draft = "autre brouillon sur deux lignes\nfin"
	finishModelTurn(t, m, question)
	typeKeys(m, "/")
	checkRecall(t, m, tea.KeyDown, "/")
	if m.commands.cursor != 1 {
		t.Fatal("la commande suivante n’est pas sélectionnée")
	}
	checkRecall(t, m, tea.KeyUp, "/")
	key(m, tea.KeyEsc)
	key(m, tea.KeyBackspace)
	typeKeys(m, draft)
	checkRecall(t, m, tea.KeyUp, draft)
	if m.editor.Line() != 0 || m.editor.LineInfo().RowOffset != 1 {
		t.Fatal("le curseur doit remonter sur la ligne repliée")
	}
	checkRecall(t, m, tea.KeyUp, draft)
	if m.editor.LineInfo().RowOffset != 0 {
		t.Fatal("le curseur doit atteindre la première ligne affichée")
	}
	checkRecall(t, m, tea.KeyUp, question)
	key(m, tea.KeyCtrlHome)
	checkRecall(t, m, tea.KeyDown, question)
	if m.editor.LineInfo().RowOffset != 1 {
		t.Fatal("la ligne repliée a été sautée")
	}
	checkRecall(t, m, tea.KeyDown, draft)
	checkLayout(t, m, 3)
}
