package update

import (
	"fmt"
	"os"
	"syscall"
)

func lockFile(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

// Windows cannot overwrite a mapped executable. Rename it before promotion;
// do not remove the fallback if another process prevents recovery.
func activate(path, candidate, previous string) (backupChanged bool, err error) {
	if err := os.Rename(path, previous); err != nil {
		return false, fmt.Errorf("fermez les autres sessions Maki puis réessayez : %w", err)
	}
	if err := os.Rename(candidate, path); err != nil {
		if recovery := os.Rename(previous, path); recovery != nil {
			return true, fmt.Errorf("installation impossible (%v) ; restaurez %s sous %s : %w", err, previous, path, recovery)
		}
		return true, err
	}
	return true, nil
}

func restore(path, previous string) error {
	_, err := activate(path, previous, path+".replaced")
	return err
}
