//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

const readSupported = true

func readAfterConsent(ctx context.Context, name string, request ReadRequest, confirm func(ReadRequest) bool) (string, error) {
	dir, err := unix.Open(readDir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", errors.New("lecture refusée : dossier maki-read indisponible ou non autorisé")
	}
	defer unix.Close(dir)
	var root, original, opened unix.Stat_t
	if unix.Fstat(dir, &root) != nil || unix.Fstatat(dir, name, &original, unix.AT_SYMLINK_NOFOLLOW) != nil ||
		original.Mode&unix.S_IFMT != unix.S_IFREG || original.Nlink != 1 || original.Dev != root.Dev {
		return "", errors.New("lecture refusée : fichier indisponible ou non autorisé")
	}
	// O_NOFOLLOW ferme la course avec un lien symbolique et O_NONBLOCK
	// évite de rester bloqué si un tube remplace la cible avant l’ouverture.
	fd, err := unix.Openat(dir, name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", errors.New("lecture refusée : ouverture du fichier impossible")
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	if unix.Fstat(fd, &opened) != nil || !sameReadFile(original, opened) || !stillReadTarget(dir, name, root, opened) {
		return "", errReadChanged
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !confirm(request) {
		return "", errReadRefused
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !stillReadTarget(dir, name, root, opened) {
		return "", errReadChanged
	}
	text, err := readExcerpt(ctx, file, opened.Size, request)
	if err != nil {
		return "", err
	}
	if !stillReadTarget(dir, name, root, opened) {
		return "", errReadChanged
	}
	return text, nil
}

var errReadChanged = errors.New("lecture refusée : la cible a changé, aucun extrait envoyé")

func stillReadTarget(dir int, name string, root, file unix.Stat_t) bool {
	var currentRoot, currentFile unix.Stat_t
	return unix.Fstatat(unix.AT_FDCWD, readDir, &currentRoot, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		currentRoot.Dev == root.Dev && currentRoot.Ino == root.Ino && currentRoot.Mode&unix.S_IFMT == unix.S_IFDIR &&
		unix.Fstatat(dir, name, &currentFile, unix.AT_SYMLINK_NOFOLLOW) == nil && sameReadFile(file, currentFile)
}

func sameReadFile(a, b unix.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Nlink == b.Nlink &&
		a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
}
