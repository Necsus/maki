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

func makeReadRoot(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir(readDir, 0700); err != nil {
		t.Fatal(err)
	}
}

func writeReadFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestReadRejectsUnexpectedFileTypes(t *testing.T) {
	const name = "essai.txt"
	const path = readDir + "/" + name
	for _, tc := range []struct {
		name  string
		setup func() error
	}{
		{"lien symbolique interne", func() error { return os.Symlink("autre.txt", path) }},
		{"lien symbolique externe", func() error { return os.Symlink("../exterieur.txt", path) }},
		{"lien physique", func() error { return os.Link("exterieur.txt", path) }},
		{"répertoire", func() error { return os.Mkdir(path, 0700) }},
		{"tube", func() error { return unix.Mkfifo(path, 0600) }},
		{"fichier absent", func() error { return nil }},
		{"racine symbolique", func() error {
			if err := os.Rename(readDir, "ailleurs"); err != nil {
				return err
			}
			return os.Symlink("ailleurs", readDir)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			makeReadRoot(t)
			writeReadFile(t, "exterieur.txt", "marqueur extérieur")
			writeReadFile(t, readDir+"/autre.txt", "marqueur intérieur")
			if err := tc.setup(); err != nil {
				t.Fatal(err)
			}
			got, err := readAfterConsent(t.Context(), name, ReadRequest{Path: path, Start: 1, End: 1}, func(ReadRequest) bool {
				t.Fatal("demande de confirmation pour une cible invalide")
				return false
			})
			if got != "" || err == nil || strings.Contains(err.Error(), "marqueur") {
				t.Fatalf("cible non refusée ou fuite : %q, %v", got, err)
			}
		})
	}
}

func TestReadRechecksTargetAfterConsent(t *testing.T) {
	const name = "essai.txt"
	const path = readDir + "/" + name
	for _, action := range []string{"accord", "refus", "annulation", "fichier remplacé", "fichier modifié", "lien ajouté", "racine remplacée"} {
		t.Run(action, func(t *testing.T) {
			makeReadRoot(t)
			writeReadFile(t, path, "extrait synthétique")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			request := ReadRequest{Path: path, Start: 1, End: 1}
			got, err := readAfterConsent(ctx, name, request, func(shown ReadRequest) bool {
				if shown != request {
					t.Fatalf("plage présentée : %+v", shown)
				}
				var err error
				switch action {
				case "refus":
					return false
				case "annulation":
					cancel()
				case "fichier remplacé":
					writeReadFile(t, readDir+"/neuf.txt", "autre cible")
					err = os.Rename(readDir+"/neuf.txt", path)
				case "fichier modifié":
					writeReadFile(t, path, "autre contenu")
				case "lien ajouté":
					err = os.Link(path, "nouveau-lien.txt")
				case "racine remplacée":
					if err := os.Rename(readDir, "ancienne"); err != nil {
						t.Fatal(err)
					}
					err = os.Mkdir(readDir, 0700)
				}
				if err != nil {
					t.Fatal(err)
				}
				return true
			})
			if action == "accord" {
				if err != nil || got != readHeader+"extrait synthétique" {
					t.Fatalf("lecture autorisée : %q, %v", got, err)
				}
				return
			}
			want := errReadChanged
			switch action {
			case "refus":
				want = errReadRefused
			case "annulation":
				want = context.Canceled
			}
			if got != "" || !errors.Is(err, want) {
				t.Fatalf("extrait : %q, erreur : %v, attendu : %v", got, err, want)
			}
		})
	}
}
