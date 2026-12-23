//go:build darwin && !ios

package agent

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

func TestDarwinMutationAttributes(t *testing.T) {
	for _, tc := range []struct {
		names string
		allow bool
	}{
		{"", true},
		{"com.apple.provenance\x00", true},
		{"com.apple.provenance", false},
		{"com.apple.quarantine\x00", false},
		{"com.apple.provenance\x00com.apple.quarantine\x00", false},
		{"dev.maki.fixture\x00com.apple.provenance\x00", false},
	} {
		if allowedDarwinAttributes(tc.names) != tc.allow {
			t.Errorf("liste %q : autorisation attendue = %v", tc.names, tc.allow)
		}
	}
}

func TestEditDarwinRefusesACLAndExtendedAttributes(t *testing.T) {
	makeReadRoot(t)
	const path = "main.go"
	writeReadFile(t, path, "ancien")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if !editDarwinNoACL(int(file.Fd())) {
		t.Fatal("le contrôle ACL refuse un fichier de test sans ACL")
	}
	if out, err := exec.CommandContext(t.Context(), "/bin/chmod", "+a", "everyone allow read", path).CombinedOutput(); err != nil {
		t.Fatalf("ACL de test : %v, %s", err, out)
	}
	if editDarwinNoACL(int(file.Fd())) {
		t.Fatal("ACL non détectée")
	}
	assertMetadataRefusal(t, path)

	const other = "Makefile"
	writeReadFile(t, other, "ancien")
	if err := unix.Setxattr(other, "dev.maki.fixture", []byte("attribut synthétique"), 0); err != nil {
		t.Fatal(err)
	}
	assertMetadataRefusal(t, other)
}

func assertMetadataRefusal(t *testing.T, path string) {
	t.Helper()
	if _, err := editDefinition().mutate(t.Context(), editArgs(path, "ancien", "nouveau"), nil); !errors.Is(err, errEditMetadata) {
		t.Fatalf("métadonnées non refusées : %v", err)
	}
	checkEditFile(t, path, "ancien")
	if _, err := writeDefinition().mutate(t.Context(), writeArgs(path, writeReplace, "nouveau"), nil); !errors.Is(err, errEditMetadata) {
		t.Fatalf("write n’a pas refusé les métadonnées : %v", err)
	}
	checkEditFile(t, path, "ancien")
	checkNoEditTemp(t, ".")
}
