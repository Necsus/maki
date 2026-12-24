//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"os"
	"strings"
	"testing"
)

func TestAutomaticFindAndHistoryAcrossProviders(t *testing.T) {
	const args = `{"path":"src","pattern":"rapport.txt"}`
	m, tr := newNativeToolLoop(t, toolCallStream("find", args), plainStream)
	for _, dir := range []string{"src/a", "src/b"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		writeToolFixture(t, dir+"/rapport.txt", "contenu privé fictif")
	}
	writeToolFixture(t, "rapport.txt", "hors départ")
	writeToolFixture(t, "src/voisin.txt", "non correspondant")
	submitModelTest(m, "Cherche rapport.txt dans src avec find.")
	finishToolTurnWithoutPrompt(t, m)
	const result = "\"src/a/rapport.txt\"\n\"src/b/rapport.txt\"\n"
	if len(tr.requests) != 2 || len(tr.requests[1].Input) != 3 {
		t.Fatalf("relance incorrecte : %+v", tr.requests)
	}
	call, output := tr.requests[1].Input[1], tr.requests[1].Input[2]
	if call.Name != "find" || call.Arguments != args || output.Output == nil || *output.Output != result {
		t.Fatalf("appel ou chemins transmis incorrects : %+v", tr.requests[1].Input)
	}
	if text := transcript(m); !strings.Contains(text, `✓ find  path="src" · pattern="rapport.txt"`) || strings.Contains(text, "src/a/") {
		t.Fatal(text)
	}
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, `Call "find"`) || !strings.Contains(m.inspection, "│ \"src/a/rapport.txt\"\n│ \"src/b/rapport.txt\"") ||
		strings.Contains(m.inspection, "voisin.txt") || strings.Contains(m.inspection, "contenu privé fictif") {
		t.Fatal(m.inspection)
	}
	if err := os.Rename("src/a/rapport.txt", "src/a/nouveau.txt"); err != nil {
		t.Fatal(err)
	}
	checkToolResultAcrossProviders(t, m, result)
}

func TestFindDisabledOrInvalidDoesNotSendResults(t *testing.T) {
	for _, tc := range []struct {
		name, pattern, reason string
		disabled              bool
	}{
		{"désactivé", "*.txt", "tool not offered", true},
		{"motif invalide", "[", "invalid filename pattern", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, tr := newNativeToolLoop(t, plainStream, toolCallStream("find", `{"path":".","pattern":"`+tc.pattern+`"}`))
			finishModelTurn(t, m, "Bonjour")
			before := m.conversation
			if tc.disabled {
				submitModelTest(m, "/tools disable find")
			}
			submitModelTest(m, "Cherche des fichiers avec find.")
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != 2 || m.conversation != before || !strings.Contains(transcript(m), tc.reason) {
				t.Fatalf("arrêt local incorrect : %d requêtes, %q", len(tr.requests), transcript(m))
			}
		})
	}
}
