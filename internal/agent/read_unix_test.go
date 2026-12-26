//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const readDir = "docs/guide"

func makeReadRoot(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(readDir, 0700); err != nil {
		t.Fatal(err)
	}
}

func writeReadFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestReadFromLaunchDirectory(t *testing.T) {
	makeReadRoot(t)
	tool := readDefinition()
	for _, path := range []string{"essai.txt", readDir + "/source.go", "Makefile"} {
		writeReadFile(t, path, "ligne 1\nligne 2")
		args := tool.parseArguments(`{"path":"` + path + `"}`)
		got, err := tool.Run(t.Context(), args, nil)
		if err != nil || got != readHeader+"ligne 1\nligne 2" {
			t.Fatalf("%s : %q, %v", path, got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	args := tool.parseArguments(`{"path":"essai.txt"}`)
	if got, err := tool.Run(ctx, args, nil); got != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("lecture annulée : %q, %v", got, err)
	}
	t.Chdir(t.TempDir())
	writeReadFile(t, "essai.txt", "autre dossier")
	if got, err := tool.Run(t.Context(), args, nil); got != "" || !errors.Is(err, errReadChanged) {
		t.Fatalf("changement de racine : %q, %v", got, err)
	}
}

func TestReadRejectsUnexpectedFileTypes(t *testing.T) {
	const path = readDir + "/essai.txt"
	for _, tc := range []struct {
		name  string
		setup func() error
	}{
		{"lien symbolique interne", func() error { return os.Symlink("autre.txt", path) }},
		{"lien symbolique externe", func() error { return os.Symlink("../../../exterieur.txt", path) }},
		{"lien physique", func() error { return os.Link("exterieur.txt", path) }},
		{"répertoire", func() error { return os.Mkdir(path, 0700) }},
		{"tube", func() error { return unix.Mkfifo(path, 0600) }},
		{"fichier absent", func() error { return nil }},
		{"dossier intermédiaire symbolique", func() error {
			writeReadFile(t, path, "marqueur intérieur")
			if err := os.Rename(readDir, "ailleurs"); err != nil {
				return err
			}
			return os.Symlink("../ailleurs", readDir)
		}},
		{"premier dossier symbolique", func() error {
			writeReadFile(t, path, "marqueur intérieur")
			if err := os.Rename("docs", "ailleurs"); err != nil {
				return err
			}
			return os.Symlink("ailleurs", "docs")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			makeReadRoot(t)
			writeReadFile(t, "exterieur.txt", "marqueur extérieur")
			writeReadFile(t, readDir+"/autre.txt", "marqueur intérieur")
			if err := tc.setup(); err != nil {
				t.Fatal(err)
			}
			tool := readDefinition()
			got, err := tool.Run(t.Context(), tool.parseArguments(`{"path":"`+path+`"}`), nil)
			if got != "" || err == nil || strings.Contains(err.Error(), "marqueur") {
				t.Fatalf("cible non refusée ou fuite : %q, %v", got, err)
			}
		})
	}
}

func TestReadRechecksTargetFromRoot(t *testing.T) {
	const path = readDir + "/essai.txt"
	for _, action := range []string{"fichier remplacé", "fichier modifié", "lien ajouté", "dossier remplacé"} {
		t.Run(action, func(t *testing.T) {
			makeReadRoot(t)
			writeReadFile(t, path, "extrait synthétique")
			root, err := captureReadRoot()
			if err != nil {
				t.Fatal(err)
			}
			var original unix.Stat_t
			if unix.Stat(path, &original) != nil || verifyReadTarget(t.Context(), root, path, original, nil) != nil {
				t.Fatal("cible initiale introuvable")
			}
			switch action {
			case "fichier remplacé":
				writeReadFile(t, "neuf.txt", "autre cible")
				err = os.Rename("neuf.txt", path)
			case "fichier modifié":
				writeReadFile(t, path, "autre contenu")
			case "lien ajouté":
				err = os.Link(path, "nouveau-lien.txt")
			case "dossier remplacé":
				if err := os.Rename("docs", "ancienne"); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink("ancienne", "docs")
			}
			if err != nil || !errors.Is(verifyReadTarget(t.Context(), root, path, original, nil), errReadChanged) {
				t.Fatalf("changement de cible non détecté : %v", err)
			}
		})
	}
}
