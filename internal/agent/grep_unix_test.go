//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestGrepUsesReadPerimeter(t *testing.T) {
	makeReadRoot(t)
	root := findTestRoot(t)
	if err := os.Mkdir("docs/guide/cache", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(".git/info", 0700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"docs/guide/exemple.MD":      "axb\r\npréfixe a.b a.b\r\nA.B\na.b final",
		"docs/guide/binaire.txt":     "a.b contenu binaire\n\x00",
		"docs/guide/invalide.txt":    "a.b UTF-8 invalide\n\xff",
		"docs/guide/code.go":         "a.b code go",
		"docs/guide/.masque.txt":     "a.b masqué",
		"docs/guide/café.toml":       "a.b unicode",
		"docs/guide/password.txt":    "a.b nom libre",
		"docs/guide/ignore.txt":      "a.b fichier ignoré",
		"docs/guide/réinclus.go":     "a.b fichier réinclus",
		"ailleurs.txt":               "a.b hors départ",
		"original.txt":               "a.b à plusieurs liens",
		"docs/guide/cache/local.txt": "a.b dossier ignoré",
		".git/info/exclude":          "docs/guide/code.go\n",
		".agentignore":               "docs/guide/ignore.txt\ndocs/guide/cache/\ndocs/guide/*.go\n",
		"docs/guide/.agentignore":    "!code.go\n!réinclus.go\n",
	} {
		writeReadFile(t, name, text)
	}
	if err := os.Symlink("../../ailleurs.txt", "docs/guide/lien.txt"); err != nil {
		t.Fatal(err)
	}
	if err := os.Link("original.txt", "docs/guide/lien-dur.txt"); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo("docs/guide/tube.txt", 0600); err != nil {
		t.Fatal(err)
	}
	// Une règle non vérifiable ne doit pas être ouverte dans une branche ignorée.
	if err := os.Symlink("../../../.agentignore", "docs/guide/cache/.agentignore"); err != nil {
		t.Fatal(err)
	}
	got, err := grepFiles(t.Context(), root, "docs/guide", "a.b", "")
	if err != nil {
		t.Fatalf("erreur inattendue : %v", err)
	}
	for _, want := range []string{
		"\"docs/guide/exemple.MD\":2: \"préfixe a.b a.b\"\n",
		"\"docs/guide/exemple.MD\":4: \"a.b final\"\n",
		"\"docs/guide/code.go\":1: \"a.b code go\"\n",
		"\"docs/guide/.masque.txt\":1: \"a.b masqué\"\n",
		"\"docs/guide/café.toml\":1: \"a.b unicode\"\n",
		"\"docs/guide/password.txt\":1: \"a.b nom libre\"\n",
		"\"docs/guide/réinclus.go\":1: \"a.b fichier réinclus\"\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q absent de %q", want, got)
		}
	}
	for _, absent := range []string{"ignore.txt", "cache/local.txt", "binaire.txt", "invalide.txt", "lien.txt", "lien-dur.txt", "tube.txt", "ailleurs.txt"} {
		if strings.Contains(got, absent) {
			t.Fatalf("%q ne doit pas figurer dans %q", absent, got)
		}
	}
	if got, err := grepFiles(t.Context(), root, "docs/guide/cache", "a.b", ""); got != "" || !errors.Is(err, errReadIgnored) {
		t.Fatalf("départ ignoré : %q, %v", got, err)
	}
}

func TestGrepBudgetCountsRulesAndFileReads(t *testing.T) {
	t.Chdir(t.TempDir())
	root := findTestRoot(t)
	text := strings.Repeat(strings.Repeat("x", maxGrepLine-1)+"\n", maxGrepFile/maxGrepLine)
	for i := range maxGrepRead / maxGrepFile {
		writeReadFile(t, fmt.Sprintf("%d.txt", i), text)
	}
	if got, err := grepFiles(t.Context(), root, ".", "absent", ""); err != nil || got != grepEmpty {
		t.Fatalf("lecture complète à la limite : %q, %v", got, err)
	}
	writeReadFile(t, ".agentignore", "# règle sans exclusion\n")
	if got, err := grepFiles(t.Context(), root, ".", "absent", ""); err != nil || got != grepIncomplete {
		t.Fatalf("les règles n’ont pas consommé le budget : %q, %v", got, err)
	}
}

func TestGrepOversizeAndUnverifiableReadAreIncomplete(t *testing.T) {
	for _, tc := range []struct{ path, text string }{
		{"grand.txt", "a.b\n" + strings.Repeat("x", maxGrepFile)},
		{".agentignore", "#" + strings.Repeat("x", maxIgnoreFile)},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Chdir(t.TempDir())
			writeReadFile(t, "visible.txt", "absent\na.b visible\n")
			writeReadFile(t, tc.path, tc.text)
			got, err := grepFiles(t.Context(), findTestRoot(t), ".", "a.b", "")
			if err != nil || !strings.HasSuffix(got, grepIncomplete) || strings.Contains(got, tc.path) {
				t.Fatalf("omission non signalée ou contenu exclu : %q, %v", got, err)
			}
		})
	}
}

type grepReaderFunc func([]byte) (int, error)

func (f grepReaderFunc) Read(p []byte) (int, error) { return f(p) }

func TestGrepReadStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	walk := grepWalk{remaining: maxGrepRead}
	var reads int
	reader := grepReaderFunc(func(p []byte) (int, error) {
		reads++
		cancel()
		return len(p), nil
	})
	if got, err := walk.read(ctx, reader, maxGrepFile); got != "" || !errors.Is(err, context.Canceled) || reads != 1 {
		t.Fatalf("annulation après %d lectures : %q, %v", reads, got, err)
	}
}
