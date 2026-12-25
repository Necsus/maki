//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestYOLOExternalReadAndAgentIgnoreInTUI(t *testing.T) {
	outside := externalToolFixture(t)
	writeToolFixture(t, filepath.Join(outside, ".agentignore"), "secret.txt\n")
	writeToolFixture(t, filepath.Join(outside, "secret.txt"), "SECRET_EXTERNE\n")

	extVisible := externalToolArgs(t, "read", outside)
	extSecret := `{"path":"` + filepath.Join(outside, "secret.txt") + `"}`
	localSecret := `{"path":"local-secret.txt"}`
	editIgnore := editCallArgs(t, ".agentignore", "local-secret.txt", "")

	m, tr := newNativeToolLoop(t,
		numberedToolCall(1, "read", extVisible),
		numberedToolCall(2, "read", extVisible), answeredRead,
		numberedToolCall(3, "read", localSecret),
		numberedToolCall(4, "read", extSecret),
		numberedToolCall(5, "edit", editIgnore),
	)
	writeToolFixture(t, ".agentignore", "local-secret.txt\n")
	writeToolFixture(t, "local-secret.txt", "SECRET_INTERNE\n")

	// Mode normal : lecture hors projet demande un accord.
	submitModelTest(m, "Lis voisin en normal")
	awaitToolConsent(t, m, "read")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 1 {
		t.Fatalf("lecture refusée transmise : %d", len(tr.requests))
	}

	// Passage en mode YOLO via le sélecteur /mode.
	submitModelTest(m, "/mode")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)

	// Lecture hors projet autorisée sans confirmation.
	submitModelTest(m, "Lis voisin en YOLO")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 3 || tr.requests[2].Input[2].Output == nil || !strings.Contains(*tr.requests[2].Input[2].Output, "témoin fictif") {
		t.Fatalf("lecture externe en YOLO échouée : %+v", tr.requests)
	}

	// Fichier local exclu par .agentignore : exige toujours un accord en YOLO.
	submitModelTest(m, "Lis secret local")
	awaitToolConsent(t, m, "read")
	if !strings.Contains(m.View(), "Target ignored by .agentignore.") {
		t.Fatalf("motif .agentignore absent : %s", m.View())
	}
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)

	// Fichier externe exclu par le .agentignore du dossier voisin : exige toujours un accord en YOLO.
	submitModelTest(m, "Lis secret externe")
	awaitToolConsent(t, m, "read")
	if !strings.Contains(m.View(), "Target ignored by .agentignore.") {
		t.Fatalf("motif .agentignore externe absent : %s", m.View())
	}
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)

	// Modification de .agentignore : exige toujours un accord en YOLO.
	submitModelTest(m, "Modifie .agentignore")
	awaitToolConsent(t, m, "edit")
	if !strings.Contains(m.View(), "Modifies .agentignore exclusion rules.") {
		t.Fatalf("motif règle .agentignore absent : %s", m.View())
	}
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)

	data, err := os.ReadFile(".agentignore")
	if err != nil || string(data) != "local-secret.txt\n" {
		t.Fatalf(".agentignore modifié : %q / %v", data, err)
	}
	if len(tr.requests) != 6 {
		t.Fatalf("requêtes inattendues : %d", len(tr.requests))
	}
	for _, req := range tr.requests {
		for _, item := range req.Input {
			if item.Output != nil && (strings.Contains(*item.Output, "SECRET_INTERNE") || strings.Contains(*item.Output, "SECRET_EXTERNE")) {
				t.Fatalf("secret divulgué au modèle : %q", *item.Output)
			}
		}
	}
}
