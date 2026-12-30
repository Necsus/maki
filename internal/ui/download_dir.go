package ui

import (
	"errors"
	"fmt"
	"path/filepath"
)

func homeDownloadsDir(userHomeDir func() (string, error)) (string, error) {
	home, err := userHomeDir()
	if err != nil {
		return "", fmt.Errorf("home folder unavailable: %w", err)
	}
	if home == "" {
		return "", errors.New("home folder unavailable")
	}
	return filepath.Join(home, "Downloads"), nil
}

// linuxDownloadDir suit XDG_DOWNLOAD_DIR lorsqu’il est défini, sans repli
// silencieux vers ~/Downloads si ce dossier n’existe pas.
func linuxDownloadDir(getenv func(string) string, userHomeDir func() (string, error)) (string, error) {
	if dir := getenv("XDG_DOWNLOAD_DIR"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", errors.New("download folder unavailable")
		}
		return dir, nil
	}
	return homeDownloadsDir(userHomeDir)
}
