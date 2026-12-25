//go:build !windows

package agent

import (
	"os"
	"syscall"
)

func openInstructionFile(path string) (*os.File, error) {
	// Ne pas suivre un lien ni attendre sur un tube substitué après Lstat.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		f.Close()
		return nil, os.ErrInvalid
	}
	return f, nil
}
