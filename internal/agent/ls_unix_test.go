//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestListIncludesHiddenIgnoredAndLinkNamesOnly(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".agentignore", "cache.txt\n")
	writeReadFile(t, "cache.txt", "contenu interne fictif")
	writeReadFile(t, ".cache.txt", "contenu masqué fictif")
	writeReadFile(t, "docs/guide/b.txt", "contenu imbriqué fictif")
	outside := t.TempDir()
	writeReadFile(t, filepath.Join(outside, "autre.txt"), "contenu extérieur fictif")
	if err := os.Symlink(outside, "sortie"); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo("tube", 0600); err != nil {
		t.Fatal(err)
	}
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	got, err := listDirectory(t.Context(), root, ".")
	want := "file\t\".agentignore\"\nfile\t\".cache.txt\"\nfile\t\"cache.txt\"\ndirectory\t\"docs\"\nsymbolic link\t\"sortie\"\npipe\t\"tube\"\n"
	if err != nil || got != want {
		t.Fatalf("liste : %q, %v", got, err)
	}
	if text, err := runIgnoredRead(t, "cache.txt"); err == nil || text != "" {
		t.Fatalf("read a accepté %q après ls : %q, %v", "cache.txt", text, err)
	}
	if text, err := runIgnoredRead(t, ".cache.txt"); err != nil || !strings.Contains(text, "contenu masqué fictif") {
		t.Fatalf("read n’a pas lu %q hors .agentignore : %q, %v", ".cache.txt", text, err)
	}
	for _, path := range []string{"sortie", "sortie/ailleurs", "cache.txt", "absent"} {
		if got, err := listDirectory(t.Context(), root, path); got != "" || !errors.Is(err, errListDenied) {
			t.Fatalf("%q : liste inattendue %q, %v", path, got, err)
		}
	}
}

func TestListEmptyAndEntryLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := listDirectory(t.Context(), root, "."); err != nil || got != listEmpty {
		t.Fatalf("liste vide : %q, %v", got, err)
	}
	for i := range maxListEntries {
		writeReadFile(t, fmt.Sprintf("entree-%03d", i), "")
	}
	got, err := listDirectory(t.Context(), root, ".")
	if err != nil || strings.Contains(got, listTruncated) || strings.Count(got, "\n") != maxListEntries {
		t.Fatalf("liste complète : %d entrées, %v", strings.Count(got, "\n"), err)
	}
	writeReadFile(t, "entree-temoin", "")
	got, err = listDirectory(t.Context(), root, ".")
	if err != nil || !strings.HasSuffix(got, listTruncated) || strings.Count(got, "\n") != maxListEntries {
		t.Fatalf("liste tronquée : %d entrées, %v", strings.Count(got, "\n"), err)
	}
}

func TestListRechecksDirectoryFromRoot(t *testing.T) {
	for _, tc := range []struct{ path, replace string }{
		{readDir, readDir}, {readDir, "docs"},
	} {
		t.Run(tc.replace, func(t *testing.T) {
			makeReadRoot(t)
			root, err := captureReadRoot()
			if err != nil {
				t.Fatal(err)
			}
			dir, original, err := openListPath(t.Context(), root, tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()
			if err := verifyListPath(t.Context(), root, tc.path, original); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(tc.replace, "archive"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), tc.replace); err != nil {
				t.Fatal(err)
			}
			if err := verifyListPath(t.Context(), root, tc.path, original); !errors.Is(err, errListChanged) {
				t.Fatalf("substitution non détectée : %v", err)
			}
		})
	}
}

func TestListInterruptedReturnsNoEntries(t *testing.T) {
	dir, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := dir.Close(); err != nil {
		t.Fatal(err)
	}
	entries, truncated, err := listEntries(t.Context(), dir)
	if len(entries) != 0 || truncated || !errors.Is(err, errListInterrupted) {
		t.Fatalf("parcours non signalé comme interrompu : %+v, %v, %v", entries, truncated, err)
	}
}
