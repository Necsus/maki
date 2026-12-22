//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

const readSupported = true

var (
	errReadDenied  = errors.New("lecture refusée : fichier indisponible ou non autorisé")
	errReadChanged = errors.New("lecture refusée : la cible a changé, aucun extrait envoyé")
)

func captureReadRoot() (unix.Stat_t, error) {
	var root unix.Stat_t
	err := unix.Stat(".", &root)
	return root, err
}

// O_NOFOLLOW ne protège que le dernier composant. Ouvrir chaque dossier
// relativement au précédent, sans traverser de lien ni changer de périphérique.
func readParent(root unix.Stat_t, path string) (int, string, error) {
	if !validReadPath(path) {
		return -1, "", errReadDenied
	}
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	dir, err := unix.Open(".", flags, 0)
	if err != nil {
		return -1, "", errReadDenied
	}
	var current unix.Stat_t
	if unix.Fstat(dir, &current) != nil || current.Dev != root.Dev || current.Ino != root.Ino {
		unix.Close(dir)
		return -1, "", errReadChanged
	}
	for {
		name, rest, more := strings.Cut(path, "/")
		if !more {
			return dir, name, nil
		}
		next, err := unix.Openat(dir, name, flags, 0)
		unix.Close(dir)
		if err != nil {
			return -1, "", errReadDenied
		}
		if unix.Fstat(next, &current) != nil || current.Dev != root.Dev {
			unix.Close(next)
			return -1, "", errReadDenied
		}
		dir, path = next, rest
	}
}

func readFile(ctx context.Context, root unix.Stat_t, request ReadRequest) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dir, name, err := readParent(root, request.Path)
	if err != nil {
		return "", err
	}
	defer unix.Close(dir)
	var original, opened unix.Stat_t
	if unix.Fstatat(dir, name, &original, unix.AT_SYMLINK_NOFOLLOW) != nil ||
		original.Mode&unix.S_IFMT != unix.S_IFREG || original.Nlink != 1 || original.Dev != root.Dev {
		return "", errReadDenied
	}
	// O_NONBLOCK évite de rester bloqué si un tube remplace la cible.
	fd, err := unix.Openat(dir, name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", errReadDenied
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	if unix.Fstat(fd, &opened) != nil || !sameReadFile(original, opened) || !stillReadTarget(root, request.Path, opened) {
		return "", errReadChanged
	}
	text, err := readExcerpt(ctx, file, opened.Size, request)
	if err != nil {
		return "", err
	}
	if !stillReadTarget(root, request.Path, opened) {
		return "", errReadChanged
	}
	return text, nil
}

func stillReadTarget(root unix.Stat_t, path string, file unix.Stat_t) bool {
	dir, name, err := readParent(root, path)
	if err != nil {
		return false
	}
	defer unix.Close(dir)
	var current unix.Stat_t
	return unix.Fstatat(dir, name, &current, unix.AT_SYMLINK_NOFOLLOW) == nil && sameReadFile(file, current)
}

func sameReadFile(a, b unix.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Nlink == b.Nlink &&
		a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
}
