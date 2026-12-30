//go:build windows

package ui

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func systemDownloadDir() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", fmt.Errorf("download folder unavailable: %w", err)
	}
	return dir, nil
}
