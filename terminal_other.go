//go:build !windows

package main

import "os"

func enableANSI(file *os.File) (bool, func() error) {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0, nil
}
