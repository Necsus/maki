//go:build !windows

package ui

import (
	"os"
	"runtime"
)

func systemDownloadDir() (string, error) {
	if runtime.GOOS == "linux" || runtime.GOOS == "android" {
		return linuxDownloadDir(os.Getenv, os.UserHomeDir)
	}
	return homeDownloadsDir(os.UserHomeDir)
}
