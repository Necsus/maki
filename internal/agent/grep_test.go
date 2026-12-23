package agent

import (
	"strings"
	"testing"
)

func TestGrepRequestRejectsInvalidInput(t *testing.T) {
	for _, pattern := range []string{"", "a\x00b", "a\nb", "a\rb", "\xff", strings.Repeat("é", 128)} {
		if err := checkGrepRequest(".", pattern); err == nil {
			t.Errorf("motif accepté : %q", pattern)
		}
	}
	for _, path := range []string{"", "..", "./docs", "/docs", "docs/../autre", "docs/.cache", "docs/secret"} {
		if err := checkGrepRequest(path, "a.b"); err == nil {
			t.Errorf("départ accepté : %q", path)
		}
	}
	if err := checkGrepRequest("docs/notes", strings.Repeat("a", maxGrepPattern)); err != nil {
		t.Fatal(err)
	}
}

func TestGrepResultBounds(t *testing.T) {
	var result grepResult
	long := "a.b" + strings.Repeat("x", maxGrepLine)
	stop, err := result.match(t.Context(), "a.txt", "a.b", "voisin\n"+long+"\na.b final")
	want := grepHeader + "\"a.txt\":3: \"a.b final\"\n" + grepIncomplete
	if stop || err != nil || result.output() != want {
		t.Fatalf("ligne longue : %q, %v", result.output(), err)
	}

	for _, line := range []string{"a.b\n", "a.b" + strings.Repeat("\x1b", maxGrepLine-3) + "\n"} {
		var result grepResult
		stop, err := result.match(t.Context(), "a.txt", "a.b", strings.Repeat(line, maxGrepResults+1))
		result.incomplete = stop
		got := result.output()
		if !stop || err != nil || len(got) > maxGrepOutput || result.count < 1 || result.count > maxGrepResults ||
			strings.ContainsRune(got, '\x1b') || !strings.HasSuffix(got, grepIncomplete) {
			t.Fatalf("plafond non respecté : %d lignes, %d octets, %v", result.count, len(got), err)
		}
		if line == "a.b\n" && result.count != maxGrepResults {
			t.Fatalf("limite de lignes : %d", result.count)
		}
	}
}
