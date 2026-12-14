package ui

import (
	"os"
	"syscall"
)

const (
	enableProcessedOutput = 0x0001
	enableVirtualTerminal = 0x0004
)

var setConsoleMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

func interactiveDevice(file *os.File) bool {
	// os.SameFile peut confondre la console Windows avec NUL.
	var mode uint32
	return syscall.GetConsoleMode(syscall.Handle(file.Fd()), &mode) == nil
}

func enableANSI(file *os.File) (bool, func() error) {
	handle := syscall.Handle(file.Fd())
	var mode uint32
	if err := syscall.GetConsoleMode(handle, &mode); err != nil {
		return false, nil // Redirection ou sortie sans console Win32.
	}

	ansiMode := mode | enableProcessedOutput | enableVirtualTerminal
	if ansiMode == mode {
		return true, nil
	}
	if err := changeConsoleMode(handle, ansiMode); err != nil {
		return false, nil // La console ne prend pas en charge les couleurs ANSI.
	}
	return true, func() error { return changeConsoleMode(handle, mode) }
}

func changeConsoleMode(handle syscall.Handle, mode uint32) error {
	ok, _, err := setConsoleMode.Call(uintptr(handle), uintptr(mode))
	if ok == 0 {
		return err
	}
	return nil
}
