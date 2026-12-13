//go:build !windows

package ui

import "os"

func enableANSI(file *os.File) (bool, func() error) {
	return interactiveDevice(file), nil
}
