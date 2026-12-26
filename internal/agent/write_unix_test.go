//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestWriteCreateAndReplace(t *testing.T) {
	for _, tc := range []struct{ operation, content, status, preview string }{
		{writeCreate, "avant\r\nfin", writeCreated, `+ "avant\r\nfin"`},
		{writeCreate, "", writeCreated, `+ ""`},
		{writeReplace, "tout neuf\n", writeApplied, `- "ancien\r\nfin"` + "\n" + `+ "tout neuf\n"`},
		{writeReplace, "", writeApplied, `- "ancien\r\nfin"` + "\n" + `+ ""`},
	} {
		t.Run(tc.operation+" "+tc.preview, func(t *testing.T) {
			makeReadRoot(t)
			const path = readDir + "/Makefile"
			const original = "ancien\r\nfin"
			var before unix.Stat_t
			if tc.operation == writeReplace {
				if err := os.WriteFile(path, []byte(original), 0640); err != nil {
					t.Fatal(err)
				}
				before = editStat(t, path)
			}
			result, err := writeDefinition().mutate(t.Context(), writeArgs(path, tc.operation, tc.content), nil)
			checkNoEditTemp(t, readDir)
			if err != nil || result != (MutationResult{Preview: tc.preview, status: tc.status}) {
				t.Fatalf("résultat : %+v, %v", result, err)
			}
			checkEditFile(t, path, tc.content)
			after := editStat(t, path)
			if tc.operation == writeCreate && after.Mode&0777 != 0600 ||
				tc.operation == writeReplace && (before.Mode != after.Mode || !sameEditOwner(before, after)) {
				t.Fatalf("métadonnées inattendues : %o → %o", before.Mode, after.Mode)
			}
		})
	}
}

func TestWriteNeverSwitchesOperation(t *testing.T) {
	makeReadRoot(t)
	const path = readDir + "/main.go"
	tool := writeDefinition()
	for _, tc := range []struct {
		operation, content string
		wantErr            error
	}{
		{writeReplace, "nouveau", errReadIgnoreRules},
		{"append", "nouveau", errWriteArguments},
		{"", "nouveau", errWriteArguments},
		{writeCreate, "\x00", errWriteArguments},
		{writeCreate, strings.Repeat("a", maxMutationFile+1), errMutationLimit},
		{writeCreate, strings.Repeat("\n", maxMutationPreview/2), errMutationLimit},
	} {
		_, err := tool.mutate(t.Context(), writeArgs(path, tc.operation, tc.content), nil)
		if !errors.Is(err, tc.wantErr) {
			t.Fatalf("%q, %d octets : %v, attendu %v", tc.operation, len(tc.content), err, tc.wantErr)
		}
		checkWriteAbsent(t, path)
	}
	if _, err := tool.mutate(t.Context(), writeArgs("absent/main.go", writeCreate, "x"), nil); err == nil {
		t.Fatal("le dossier parent absent aurait dû être refusé")
	}
	checkWriteAbsent(t, "absent")
	writeReadFile(t, path, "original")
	if _, err := tool.mutate(t.Context(), writeArgs(path, writeCreate, "réécriture interdite"), nil); !errors.Is(err, errWriteExists) {
		t.Fatalf("création sur une cible existante : %v", err)
	}
	checkEditFile(t, path, "original")
	checkNoEditTemp(t, readDir)
}

func TestWriteCreationPublicationDoesNotClobber(t *testing.T) {
	for _, scenario := range []string{"absent", "fichier concurrent", "lien concurrent", "parent substitué", "temporaire disparu"} {
		t.Run(scenario, func(t *testing.T) {
			makeReadRoot(t)
			ctx := t.Context()
			const path = readDir + "/main.go"
			const temp = ".maki-edit-fixture"
			// Intercaler le changement concurrent entre la préparation et la publication.
			writeReadFile(t, readDir+"/"+temp, "nouveau")
			staged := editStat(t, readDir+"/"+temp)
			root, err := captureReadRoot()
			if err != nil {
				t.Fatal(err)
			}
			policy := mutationPolicy(path, false, true)
			dir, name, err := readParent(ctx, root, path, policy.collect)
			if err != nil {
				t.Fatal(err)
			}
			defer unix.Close(dir)
			var wantErr error
			switch scenario {
			case "fichier concurrent":
				writeReadFile(t, path, "concurrent")
				wantErr = errWriteExists
			case "lien concurrent":
				writeReadFile(t, readDir+"/cible", "concurrent")
				if err := os.Symlink("cible", path); err != nil {
					t.Fatal(err)
				}
				wantErr = errWriteExists
			case "parent substitué":
				if err := os.Rename(readDir, "ancien-parent"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(readDir, 0700); err != nil {
					t.Fatal(err)
				}
				wantErr = errEditChanged
			case "temporaire disparu":
				if err := os.Rename(readDir+"/"+temp, readDir+"/ailleurs"); err != nil {
					t.Fatal(err)
				}
				wantErr = errEditWrite
			}
			if err := publishCreation(ctx, root, policy, dir, name, temp, staged); !errors.Is(err, wantErr) {
				t.Fatalf("publication : %v, attendu %v", err, wantErr)
			}
			switch wantErr {
			case nil:
				checkEditFile(t, path, "nouveau")
				checkNoEditTemp(t, readDir)
			case errWriteExists:
				checkEditFile(t, path, "concurrent")
				if scenario == "lien concurrent" && editStat(t, path).Mode&unix.S_IFMT != unix.S_IFLNK {
					t.Fatal("le lien concurrent a été remplacé")
				}
			default:
				checkWriteAbsent(t, path)
			}
		})
	}
}

func writeArgs(path, operation, content string) map[string]any {
	return map[string]any{"path": path, "operation": operation, "content": content}
}

func checkWriteAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%q doit être absent : %v", path, err)
	}
}
