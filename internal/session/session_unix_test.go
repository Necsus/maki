//go:build !windows

package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivatePermissions(t *testing.T) {
	store, _ := testStore(t)
	writer, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := WriteProject(store.Dir, id, "/projet"); err != nil {
		t.Fatal(err)
	}
	dirInfo, err := os.Stat(store.Dir)
	if err != nil || dirInfo.Mode().Perm() != 0700 {
		t.Fatalf("permissions du répertoire : %v, %v", dirInfo.Mode().Perm(), err)
	}
	for _, name := range []string{id + ".jsonl", id + ".project"} {
		info, err := os.Stat(filepath.Join(store.Dir, name))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("%s : permissions %v, %v", name, info.Mode().Perm(), err)
		}
	}
}
