//go:build !windows

package update

import (
	"os"
	"path/filepath"
	"testing"
)

func blockReplacement(t *testing.T, _, candidate string) {
	t.Helper()
	// Prevent the temporary hard link without touching the previous backup.
	if err := os.Mkdir(filepath.Join(filepath.Dir(candidate), "previous"), 0700); err != nil {
		t.Fatal(err)
	}
}
