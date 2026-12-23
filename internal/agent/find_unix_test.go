//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func findTestRoot(t *testing.T) unix.Stat_t {
	t.Helper()
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestFindMatchesOrdinaryNamesWithoutReadingTheirContents(t *testing.T) {
	makeReadRoot(t)
	root := findTestRoot(t)
	writeReadFile(t, ".gitignore", "docs/guide/rapport1.txt\n")
	writeReadFile(t, "docs/rapport1.txt", "contenu privé fictif")
	writeReadFile(t, "docs/guide/rapport1.txt", "autre contenu privé fictif")
	writeReadFile(t, "docs/guide/rapport2.txt", "")
	if err := os.Chmod("docs/guide/rapport2.txt", 0000); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rapport0.txt", "docs/guide/Rapport3.txt", "docs/guide/.masqué\n.txt"} {
		writeReadFile(t, name, "")
	}
	for _, tc := range []struct{ start, pattern, want string }{
		{"docs", "rapport[0-9].txt", "\"docs/guide/rapport1.txt\"\n\"docs/guide/rapport2.txt\"\n\"docs/rapport1.txt\"\n"},
		{".", "rapport1.txt", "\"docs/guide/rapport1.txt\"\n\"docs/rapport1.txt\"\n"},
		{"docs", ".masqué?.txt", "\"docs/guide/.masqu\\u00e9\\n.txt\"\n"},
		{"docs", "présent-nulle-part", findEmpty},
	} {
		got, err := findFiles(t.Context(), root, tc.start, tc.pattern)
		if err != nil || got != tc.want {
			t.Errorf("find %q %q : %q, %v", tc.start, tc.pattern, got, err)
		}
	}
}

func TestFindPrunesNestedLinksAndNonRegularEntries(t *testing.T) {
	makeReadRoot(t)
	root := findTestRoot(t)
	outside := t.TempDir()
	writeReadFile(t, filepath.Join(outside, "hors-racine.txt"), "")
	for name, target := range map[string]string{
		"docs/guide/cycle.txt": "../..", "docs/guide/sortie.txt": outside,
		"docs/guide/alias.txt": filepath.Join(outside, "hors-racine.txt"),
	} {
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Mkfifo("docs/guide/tube.txt", 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := findFiles(t.Context(), root, ".", "*.txt"); got != findEmpty || err != nil {
		t.Fatalf("périmètre des fichiers ordinaires : %q, %v", got, err)
	}
	for _, start := range []string{"..", outside, "docs/guide/sortie.txt", "docs/guide/cycle.txt/docs", "inexistant"} {
		if got, err := findFiles(t.Context(), root, start, "*.txt"); got != "" || !errors.Is(err, errFindDenied) {
			t.Errorf("départ hors périmètre : %q, %v", got, err)
		}
	}
}

func TestFindEntryBudgetIsGlobalWithoutMatches(t *testing.T) {
	makeReadRoot(t)
	root := findTestRoot(t)
	for i := range maxFindExamined - 2 { // docs et docs/guide consomment une entrée chacun.
		dir := "docs"
		if i%2 == 0 {
			dir = readDir
		}
		writeReadFile(t, fmt.Sprintf("%s/entree-%04d", dir, i), "")
	}
	if got, err := findFiles(t.Context(), root, ".", "absent"); got != findEmpty || err != nil {
		t.Fatalf("arbre complet à la limite : %q, %v", got, err)
	}
	writeReadFile(t, "docs/temoin", "")
	if got, err := findFiles(t.Context(), root, ".", "absent"); got != findIncomplete || err != nil {
		t.Fatalf("arbre incomplet sans résultat : %q, %v", got, err)
	}
}

func TestFindDepthLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	root := findTestRoot(t)
	deep := strings.Repeat("d/", maxFindDepth)
	if err := os.MkdirAll(deep+"exclu", 0700); err != nil {
		t.Fatal(err)
	}
	writeReadFile(t, deep+"visible.txt", "")
	writeReadFile(t, deep+"exclu/inconnu.txt", "")
	writeReadFile(t, "voisin.txt", "")
	want := fmt.Sprintf("%q\n\"voisin.txt\"\n%s", deep+"visible.txt", findIncomplete)
	if got, err := findFiles(t.Context(), root, ".", "*.txt"); got != want || err != nil {
		t.Fatalf("limite de profondeur : %q, %v", got, err)
	}
}

func TestFindResultLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	root := findTestRoot(t)
	for i := range maxFindResults + 1 {
		writeReadFile(t, fmt.Sprintf("%03d.txt", i), "")
	}
	got, err := findFiles(t.Context(), root, ".", "*.txt")
	if err != nil || strings.Count(got, "\n") != maxFindResults || !strings.HasSuffix(got, findIncomplete) {
		t.Fatalf("limite de résultats : %d chemins, %v", strings.Count(got, "\n"), err)
	}
}

func TestFindFailsClosedOnCancellationAndRootChange(t *testing.T) {
	makeReadRoot(t)
	root := findTestRoot(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := findFiles(ctx, root, ".", "*.txt"); got != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("annulation : %q, %v", got, err)
	}
	t.Chdir(t.TempDir())
	if got, err := findFiles(t.Context(), root, ".", "["); got != "" || err == nil || !strings.Contains(err.Error(), "motif") {
		t.Fatalf("racine examinée avant le motif : %q, %v", got, err)
	}
	if got, err := findFiles(t.Context(), root, ".", "*.txt"); got != "" || !errors.Is(err, errFindChanged) {
		t.Fatalf("changement de racine : %q, %v", got, err)
	}
}

func TestFindScanDetectsDirectoryErrors(t *testing.T) {
	dir, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := dir.Close(); err != nil {
		t.Fatal(err)
	}
	walk := findWalk{pattern: "*"}
	if stop, err := walk.scan(t.Context(), dir, "", 0); stop || !errors.Is(err, errFindInterrupted) {
		t.Fatalf("erreur de parcours ignorée : %v, %v", stop, err)
	}
}

func TestFindRejectsReplacedSubdirectory(t *testing.T) {
	makeReadRoot(t)
	root := findTestRoot(t)
	dir, err := os.Open("docs")
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var original unix.Stat_t
	fd := int(dir.Fd())
	if err := unix.Fstatat(fd, "guide", &original, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(readDir, "docs/archive"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(readDir, 0700); err != nil {
		t.Fatal(err)
	}
	walk := findWalk{root: root, pattern: "*"}
	if stop, err := walk.descend(t.Context(), fd, "guide", readDir+"/", 2, original); stop || !errors.Is(err, errFindChanged) || walk.examined != 0 {
		t.Fatalf("répertoire remplacé parcouru : %v, %v", stop, err)
	}
}
