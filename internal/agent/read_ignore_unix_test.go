//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func runIgnoredRead(t *testing.T, path string) (string, error) {
	t.Helper()
	tool := readDefinition()
	return tool.Run(t.Context(), tool.parseArguments(`{"path":"`+path+`"}`), nil)
}

func TestReadUsesScopedAgentIgnore(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".agentignore", "cache.txt\n/ferme/\n!/ferme/visible.txt\n")
	writeReadFile(t, "docs/.agentignore", "!/cache.txt\n/cache.md\n")
	writeReadFile(t, "docs/.gitignore", "cache.txt\n!cache.md\n")
	if err := os.Mkdir("ferme", 0700); err != nil {
		t.Fatal(err)
	}
	writeReadFile(t, "ferme/.agentignore", "!visible.txt\n")
	for path, ignored := range map[string]bool{
		"cache.txt": true, "docs/cache.txt": false, "docs/cache.md": true,
		"docs/guide/cache.txt": true, "docs/guide/cache.md": false, "ferme/visible.txt": true,
	} {
		writeReadFile(t, path, "contenu fictif")
		got, err := runIgnoredRead(t, path)
		if ignored && (got != "" || !errors.Is(err, errReadIgnored)) || !ignored && (got != readHeader+"contenu fictif" || err != nil) {
			t.Errorf("%q : résultat %q, erreur %v (ignoré = %v)", path, got, err, ignored)
		}
	}
}

func TestReadIgnoreRejectsNameAlias(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".agentignore", "cache.txt\n!Cache.txt\n")
	writeReadFile(t, "cache.txt", "contenu fictif")
	got, err := runIgnoredRead(t, "Cache.txt")
	if got != "" || !errors.Is(err, errReadIgnoreRules) {
		t.Fatalf("nom non vérifié : %q, %v", got, err)
	}
}

func TestReadIgnoreRejectsUnavailableRules(t *testing.T) {
	for _, kind := range []string{"lien symbolique", "lien physique", "tube", "illisible", "hors limite", "binaire"} {
		t.Run(kind, func(t *testing.T) {
			makeReadRoot(t)
			writeReadFile(t, "visible.txt", "contenu fictif")
			var err error
			switch kind {
			case "lien symbolique":
				err = os.Symlink("visible.txt", ".agentignore")
			case "lien physique":
				err = os.Link("visible.txt", ".agentignore")
			case "tube":
				err = unix.Mkfifo(".agentignore", 0600)
			case "illisible":
				if os.Geteuid() == 0 {
					t.Skip("le superutilisateur peut lire un fichier sans permissions")
				}
				err = os.WriteFile(".agentignore", []byte("# commentaire"), 0)
			case "hors limite":
				writeReadFile(t, ".agentignore", strings.Repeat("#", maxIgnoreFile+1))
			case "binaire":
				writeReadFile(t, ".agentignore", "# commentaire\x00\n")
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, err := runIgnoredRead(t, "visible.txt"); got != "" || !errors.Is(err, errReadIgnoreRules) {
				t.Fatalf("règles non vérifiables : %q, %v", got, err)
			}
		})
	}
}

func TestReadIgnoreTotalBytes(t *testing.T) {
	makeReadRoot(t)
	if err := os.MkdirAll("docs/guide/a/b", 0700); err != nil {
		t.Fatal(err)
	}
	data := strings.Repeat("#", maxIgnoreFile)
	for _, dir := range []string{".", "docs", "docs/guide", "docs/guide/a"} {
		writeReadFile(t, dir+"/.agentignore", data)
	}
	const path = "docs/guide/a/b/visible.txt"
	writeReadFile(t, path, "contenu fictif")
	if got, err := runIgnoredRead(t, path); got != readHeader+"contenu fictif" || err != nil {
		t.Fatalf("plafond exact refusé : %q, %v", got, err)
	}
	writeReadFile(t, "docs/guide/a/b/.agentignore", "\n")
	if got, err := runIgnoredRead(t, path); got != "" || !errors.Is(err, errReadIgnoreRules) {
		t.Fatalf("plafond cumulé ignoré : %q, %v", got, err)
	}
}

func TestReadRechecksIgnoreRules(t *testing.T) {
	for _, action := range []string{"création", "modification", "remplacement", "suppression"} {
		t.Run(action, func(t *testing.T) {
			makeReadRoot(t)
			const path = "docs/guide/visible.txt"
			writeReadFile(t, path, "contenu fictif")
			if action != "création" {
				writeReadFile(t, "docs/.agentignore", "#isible.txt")
			}
			root, err := captureReadRoot()
			if err != nil {
				t.Fatal(err)
			}
			policy := readIgnorePolicy{
				path: path, stamps: make(map[int]readIgnoreStamp),
				scan: maxIgnoreRead, work: maxIgnoreWork, names: maxIgnoreNameLookups,
			}
			dir, name, err := readParent(t.Context(), root, path, policy.collect)
			if err != nil {
				t.Fatal(err)
			}
			defer unix.Close(dir)
			var original unix.Stat_t
			if err := unix.Fstatat(dir, name, &original, unix.AT_SYMLINK_NOFOLLOW); err != nil {
				t.Fatal(err)
			}
			if err := verifyReadTarget(t.Context(), root, path, original, policy.recheck); err != nil {
				t.Fatal(err)
			}
			switch action {
			case "création", "modification":
				writeReadFile(t, "docs/.agentignore", "visible.txt")
			case "remplacement":
				writeReadFile(t, "docs/autre", "visible.txt")
				err = os.Rename("docs/autre", "docs/.agentignore")
			case "suppression":
				err = os.Remove("docs/.agentignore")
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := verifyReadTarget(t.Context(), root, path, original, policy.recheck); !errors.Is(err, errReadChanged) {
				t.Fatalf("changement des règles non détecté : %v", err)
			}
		})
	}
}
