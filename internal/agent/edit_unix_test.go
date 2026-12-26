//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestEditReplacesOnlyUniqueLiteralBytes(t *testing.T) {
	for _, tc := range []struct {
		name, text, oldText, newText, want string
		wantErr                            error
	}{
		{"CRLF et EOF", "\ufeffavant\r\nancien\r\nfin", "ancien\r\n", "nouveau\n", "\ufeffavant\r\nnouveau\nfin", nil},
		{"suppression du passage", "xancieny", "ancien", "", "xy", nil},
		{"aucune occurrence", "initial", "absent", "nouveau", "initial", errEditNoMatch},
		{"deux occurrences", "ancien\nancien", "ancien", "nouveau", "ancien\nancien", errEditAmbiguous},
		{"occurrences chevauchantes", "aaa", "aa", "b", "aaa", errEditAmbiguous},
		{"sans effet", "avant ancien après", "ancien", "ancien", "avant ancien après", nil},
		{"octet NUL", "ancien\x00", "ancien", "nouveau", "ancien\x00", errMutationText},
		{"UTF-8 invalide", "ancien\xff", "ancien", "nouveau", "ancien\xff", errMutationText},
		{"fichier trop grand", "x" + strings.Repeat("a", maxMutationFile), "x", "y", "", errMutationLimit},
		{"résultat trop grand", "x" + strings.Repeat("a", maxMutationFile-1), "x", "yy", "", errMutationLimit},
		{"aperçu trop grand", "x", "x", strings.Repeat("\n", maxMutationPreview/2), "x", errMutationLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			makeReadRoot(t)
			const path = readDir + "/Makefile"
			writeReadFile(t, path, tc.text)
			before := editStat(t, path)
			tool := editDefinition()
			r := editRequest{path, tc.oldText, tc.newText}
			_, previewErr := r.preview()
			var replaced string
			validationErr := previewErr
			if validationErr == nil && len(tc.text) <= maxMutationFile {
				replaced, validationErr = r.replace(tc.text)
			} else if validationErr == nil {
				validationErr = errMutationLimit
			}
			if !errors.Is(validationErr, tc.wantErr) || validationErr == nil && replaced != tc.want {
				t.Fatalf("remplacement littéral : %v, attendu %v", validationErr, tc.wantErr)
			}
			result, err := tool.mutate(t.Context(), editArgs(path, tc.oldText, tc.newText), nil)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("résultat : %+v, %v, attendu %v", result, err, tc.wantErr)
			}
			want := tc.want
			if tc.wantErr != nil {
				want = tc.text
			}
			checkEditFile(t, path, want)
			after := editStat(t, path)
			changed := want != tc.text
			if (result.Preview != "") != changed || sameEditIdentity(before, after) == changed ||
				!sameEditOwner(before, after) || before.Mode != after.Mode {
				t.Fatal("identité, métadonnées ou statut incorrects")
			}
			checkNoEditTemp(t, readDir)
		})
	}
}

func TestEditChecksSnapshotBeforePublishing(t *testing.T) {
	for _, action := range []string{"contenu", "cible neuve", "cible disparue", "lien symbolique", "dossier", "règles", "panne d’écriture"} {
		t.Run(action, func(t *testing.T) {
			makeReadRoot(t)
			const path = readDir + "/main.go"
			const baseline = "ancien\navant\n"
			writeReadFile(t, path, baseline)
			const updated = "nouveau\navant\n"
			ctx := t.Context()
			root, err := captureReadRoot()
			if err != nil {
				t.Fatal(err)
			}
			policy := newReadIgnorePolicy(path)
			dir, name, err := readParent(ctx, root, path, policy.collect)
			if err != nil {
				t.Fatal(err)
			}
			defer unix.Close(dir)
			snapshot := editSnapshot{root, policy, editStat(t, path), baseline}
			changed, verifyDir, wantErr := baseline, readDir, errEditChanged
			switch action {
			case "contenu":
				changed = "ancien\nautre\n"
				writeReadFile(t, path, changed)
			case "cible neuve":
				writeReadFile(t, "nouveau.go", baseline)
				err = os.Rename("nouveau.go", path)
			case "cible disparue":
				err = os.Rename(path, "déplacé.go")
			case "lien symbolique":
				writeReadFile(t, readDir+"/autre.go", "cible du lien")
				err = os.Symlink("autre.go", "lien")
				if err == nil {
					err = os.Rename("lien", path)
				}
				changed = "cible du lien"
			case "dossier":
				verifyDir = "ancien"
				if err := os.Rename(readDir, verifyDir); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(readDir, 0700); err != nil {
					t.Fatal(err)
				}
				writeReadFile(t, path, baseline)
			case "règles":
				writeReadFile(t, ".agentignore", "*.go\n")
			case "panne d’écriture":
				// Utiliser un descripteur non répertoire fait échouer la création du temporaire.
				file, err := os.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				dir, wantErr = int(file.Fd()), errEditWrite
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := snapshot.commit(ctx, dir, name, updated); !errors.Is(err, wantErr) {
				t.Fatalf("commit : %v, attendu %v", err, wantErr)
			}
			if action == "cible disparue" {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("cible recréée : %v", err)
				}
				checkEditFile(t, "déplacé.go", baseline)
			} else {
				checkEditFile(t, path, changed)
			}
			checkNoEditTemp(t, verifyDir)
		})
	}
}

func editArgs(path, oldText, newText string) map[string]any {
	return map[string]any{"path": path, "old_text": oldText, "new_text": newText}
}

func editStat(t *testing.T, path string) unix.Stat_t {
	t.Helper()
	var stamp unix.Stat_t
	if err := unix.Lstat(path, &stamp); err != nil {
		t.Fatal(err)
	}
	return stamp
}

func checkEditFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("octets de %s : %d reçus, %d attendus, %v", path, len(data), len(want), err)
	}
}

func checkNoEditTemp(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".maki-edit-") {
			t.Fatalf("fichier temporaire laissé : %q", entry.Name())
		}
	}
}
