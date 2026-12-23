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
		numberedToolCall(5, "edit", call),
	)
	// Une cible extérieure absente suffit pour tester la frontière : aucune
	// ouverture ni connaissance de son absence avant l’accord.
	for _, keyType := range []tea.KeyType{tea.KeyEsc, tea.KeyCtrlG} {
		submitModelTest(m, "Applique le plan")
		awaitToolConsent(t, m, "edit")
		view := strings.Join(strings.Fields(m.View()), " ")
		for _, want := range []string{`old_text="ancien"`, `new_text="nouveau"`, "écriture", "sans seconde confirmation", "Ctrl+G"} {
			if !strings.Contains(view, want) {
				t.Fatalf("dialogue d’édition incomplet : %q absent de %q", want, view)
			}
		}
		key(m, keyType)
		finishToolTurnWithoutPrompt(t, m)
	}
	submitModelTest(m, "Même appel")
	finishToolTurnWithoutPrompt(t, m)
	if !strings.Contains(m.response(m.current()), "Accord de session réutilisé.") || len(tr.requests) != 3 {
		t.Fatal(transcript(m))
	}
	submitModelTest(m, "Autre texte")
	awaitToolConsent(t, m, "edit")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	submitModelTest(m, "/permissions revoke 1")
	submitModelTest(m, "Même appel après révocation")
	awaitToolConsent(t, m, "edit")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 5 {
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
	if result := input[len(input)-1].Output; result == nil || *result != "Modification appliquée." {
		t.Fatalf("résultat d’édition : %+v", input)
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
