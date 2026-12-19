//go:build !windows

package update

import (
	"os"
	"path/filepath"
	"syscall"
)

func lockFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func activate(path, candidate, previous string) (backupChanged bool, err error) {
	// Keep the installed path valid even if the final atomic rename fails.
	backup := filepath.Join(filepath.Dir(candidate), "previous")
	if err := os.Link(path, backup); err != nil {
		return false, err
	}
	if err := os.Rename(backup, previous); err != nil {
		return false, err
	}
	return true, os.Rename(candidate, path)
}

func restore(path, previous string) error { return os.Rename(previous, path) }
