//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestEditPermissionOnlyOutsideAutomaticScope(t *testing.T) {
	outside := filepath.Join(externalToolFixture(t), "Makefile")
	call := editCallArgs(t, outside, "ancien", "nouveau")
	other := editCallArgs(t, outside, "ancien", "autre")
	m, tr := newNativeToolLoop(t,
		numberedToolCall(1, "edit", call),
		numberedToolCall(2, "edit", call),
		numberedToolCall(3, "edit", call),
		numberedToolCall(4, "edit", other),
	)
	// Une cible extérieure absente suffit pour tester la frontière : aucune
	// ouverture ni connaissance de son absence avant l’accord.
	for _, keyType := range []tea.KeyType{tea.KeyEsc, tea.KeyCtrlY} {
		submitModelTest(m, "Applique le plan")
		awaitToolConsent(t, m, "edit")
		view := strings.Join(strings.Fields(m.View()), " ")
		for _, want := range []string{`old_text="ancien"`, `new_text="nouveau"`, "edit shown above", "without a second confirmation", "Ctrl+Y", "This approval applies to this call only."} {
			if !strings.Contains(view, want) {
				t.Fatalf("dialogue d’édition incomplet : %q absent de %q", want, view)
			}
		}
		if strings.Contains(view, "Ctrl+G") {
			t.Fatalf("accord de session inattendu : %q", view)
		}
		key(m, keyType)
		finishToolTurnWithoutPrompt(t, m)
	}
	// Même appel : redemande un accord ponctuel, jamais réutilisé.
	submitModelTest(m, "Même appel")
	awaitToolConsent(t, m, "edit")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	submitModelTest(m, "Autre texte")
	awaitToolConsent(t, m, "edit")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 4 {
		t.Fatalf("relance malgré un refus ou une cible absente : %d requêtes", len(tr.requests))
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("fichier inattendu : %v", err)
	}
}

func TestAutomaticEditInUI(t *testing.T) {
	const path = "main.go"
	m, tr := newNativeToolLoop(t, toolCallStream("edit", editCallArgs(t, path, "ancien", "nouveau")), answeredRead)
	writeToolFixture(t, path, "contexte inédit\r\nancien\n")
	submitModelTest(m, "Applique le plan")
	finishToolTurnWithoutPrompt(t, m)
	text := transcript(m)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.requests) != 2 || string(data) != "contexte inédit\r\nnouveau\n" ||
		!strings.Contains(text, "✓ edit  "+path) || !strings.Contains(text, `- "ancien"`) || !strings.Contains(text, `+ "nouveau"`) {
		t.Fatalf("édition : %q, %d requêtes, fil %s", data, len(tr.requests), text)
	}
	input := tr.requests[1].Input
	if result := input[len(input)-1].Output; result == nil || *result != "Edit applied." {
		t.Fatalf("résultat d’édition : %+v", input)
	}
}

func TestEditAgentIgnoreRequiresOneShotApprovalInUI(t *testing.T) {
	m, tr := newNativeToolLoop(t,
		numberedToolCall(1, "edit", editCallArgs(t, ".agentignore", "secret.txt", "")),
		numberedToolCall(2, "edit", editCallArgs(t, ".agentignore", "secret.txt", "")),
	)
	writeToolFixture(t, ".agentignore", "secret.txt\n")
	submitModelTest(m, "Retire secret.txt de .agentignore")
	awaitToolConsent(t, m, "edit")
	view := strings.Join(strings.Fields(m.View()), " ")
	if !strings.Contains(view, "Modifies .agentignore exclusion rules.") || strings.Contains(view, "Ctrl+G") {
		t.Fatal(view)
	}
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	data, err := os.ReadFile(".agentignore")
	if err != nil || string(data) != "secret.txt\n" || len(tr.requests) != 1 {
		t.Fatalf(".agentignore modifié ou relance après refus : %q, %v, %d requêtes", data, err, len(tr.requests))
	}
}

func editCallArgs(t *testing.T, path, oldText, newText string) string {
	t.Helper()
	data, err := json.Marshal(map[string]string{"path": path, "old_text": oldText, "new_text": newText})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
