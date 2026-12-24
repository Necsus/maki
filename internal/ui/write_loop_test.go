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

func TestWriteSessionDoesNotAuthorizeOverwrite(t *testing.T) {
	path := filepath.Join(externalToolFixture(t), "Makefile")
	create := writeCallArgs(t, path, "create", "nouveau")
	replace := writeCallArgs(t, path, "replace", "nouveau")
	other := writeCallArgs(t, path, "create", "autre")
	m, tr := newNativeToolLoop(t,
		numberedToolCall(1, "write", create),
		numberedToolCall(2, "write", replace),
		numberedToolCall(3, "write", other),
		numberedToolCall(4, "write", create),
		numberedToolCall(5, "write", create),
	)
	submitModelTest(m, "Crée le fichier d’essai")
	awaitToolConsent(t, m, "write")
	view := strings.Join(strings.Fields(m.View()), " ")
	for _, want := range []string{`operation "create"`, "7 bytes", `content="nouveau"`, "without overwriting", "Ctrl+G"} {
		if !strings.Contains(view, want) {
			t.Fatalf("dialogue incomplet : %q absent de %q", want, view)
		}
	}
	writeToolFixture(t, path, "version concurrente")
	key(m, tea.KeyCtrlG)
	finishToolTurnWithoutPrompt(t, m)
	if !strings.Contains(m.response(m.current()), "an entry already exists") {
		t.Fatal(transcript(m))
	}
	for _, question := range []string{"Réécris le même fichier", "Crée avec un autre contenu"} {
		submitModelTest(m, question)
		awaitToolConsent(t, m, "write")
		key(m, tea.KeyEsc)
		finishToolTurnWithoutPrompt(t, m)
	}
	submitModelTest(m, "Même création")
	finishToolTurnWithoutPrompt(t, m)
	if !strings.Contains(m.response(m.current()), "Session approval reused.") {
		t.Fatal(transcript(m))
	}
	submitModelTest(m, "/permissions revoke 1")
	submitModelTest(m, "Même création après révocation")
	awaitToolConsent(t, m, "write")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "version concurrente" || len(tr.requests) != 5 {
		t.Fatalf("fichier concurrent ou relance : %q, %v, %d envois", data, err, len(tr.requests))
	}
}

func TestWriteAutomaticScopeAndIgnoredCreation(t *testing.T) {
	const path = "main.go"
	args := writeCallArgs(t, path, "create", "octets\r\n")
	m, tr := newNativeToolLoop(t, numberedToolCall(1, "write", args), answeredRead)
	submitModelTest(m, "Crée le fichier dans le périmètre")
	finishToolTurnWithoutPrompt(t, m)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "octets\r\n" || len(tr.requests) != 2 || !strings.Contains(transcript(m), `✓ write  main.go · "create"`) {
		t.Fatalf("création : %q, %d envois, %s", data, len(tr.requests), transcript(m))
	}
	input := tr.requests[1].Input
	if result := input[len(input)-1].Output; result == nil || *result != "File created." {
		t.Fatalf("résultat transmis : %+v", input)
	}

	const ignored = "exclu.go"
	m, tr = newNativeToolLoop(t, numberedToolCall(1, "write", writeCallArgs(t, ignored, "create", "")))
	writeToolFixture(t, ".gitignore", ignored+"\n")
	submitModelTest(m, "Crée un fichier vide ignoré")
	awaitToolConsent(t, m, "write")
	if !strings.Contains(m.View(), "empty content (0 bytes)") {
		t.Fatal(m.View())
	}
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if _, err := os.Lstat(ignored); !os.IsNotExist(err) || len(tr.requests) != 1 {
		t.Fatalf("création après refus : %v, %d envois", err, len(tr.requests))
	}
}

func writeCallArgs(t *testing.T, path, operation, content string) string {
	t.Helper()
	data, err := json.Marshal(map[string]string{"path": path, "operation": operation, "content": content})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
