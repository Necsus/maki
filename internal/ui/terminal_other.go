//go:build !windows

package ui

import "os"

func interactiveDevice(file *os.File) bool {
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	// Le périphérique nul est aussi un périphérique caractère.
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

func enableANSI(file *os.File) (bool, func() error) {
	return interactiveDevice(file), nil
}
