//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	readSupported      = true
	readDirectoryFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	// O_NONBLOCK évite de rester bloqué si un tube remplace la cible.
	readRegularFlags = unix.O_RDONLY | unix.O_NONBLOCK | unix.O_NOFOLLOW | unix.O_CLOEXEC
)

var (
	errReadDenied  = errors.New("lecture refusée : fichier indisponible ou non autorisé")
	errReadChanged = errors.New("lecture refusée : la cible ou ses règles ont changé, aucun extrait envoyé")
	errReadBudget  = errors.New("budget global de lecture atteint")
)

type readParentCheck func(ctx context.Context, dir, base int, rest string) error

func captureReadRoot() (unix.Stat_t, error) {
	var root unix.Stat_t
	err := unix.Stat(".", &root)
	return root, err
}

// O_NOFOLLOW ne protège que le dernier composant. Ouvrir chaque dossier
// relativement au précédent, sans traverser de lien ni changer de périphérique.
func readParent(ctx context.Context, root unix.Stat_t, path string, check readParentCheck) (int, string, error) {
	if !validReadName(path) {
		return -1, "", errReadDenied
	}
	dir, err := unix.Open(".", readDirectoryFlags, 0)
	if err != nil {
		return -1, "", errReadDenied
	}
	var current unix.Stat_t
	if unix.Fstat(dir, &current) != nil || current.Dev != root.Dev || current.Ino != root.Ino {
		unix.Close(dir)
		return -1, "", errReadChanged
	}
	for base := 0; ; {
		if err := ctx.Err(); err != nil {
			unix.Close(dir)
			return -1, "", err
		}
		if check != nil {
			if err := check(ctx, dir, base, path); err != nil {
				unix.Close(dir)
				return -1, "", err
			}
		}
		name, rest, more := strings.Cut(path, "/")
		if !more {
			return dir, name, nil
		}
		next, err := unix.Openat(dir, name, readDirectoryFlags, 0)
		unix.Close(dir)
		if err != nil {
			return -1, "", errReadDenied
		}
		if unix.Fstat(next, &current) != nil || current.Dev != root.Dev {
			unix.Close(next)
			return -1, "", errReadDenied
		}
		dir, path = next, rest
		base += len(name) + 1
	}
}

func readFile(ctx context.Context, root unix.Stat_t, request ReadRequest) (string, error) {
	var text string
	err := inspectReadFile(ctx, root, newReadIgnorePolicy(request.Path), nil, func(r io.Reader, size int64) error {
		var err error
		text, err = readExcerpt(ctx, r, size, request)
		return err
	})
	if err != nil {
		return "", err
	}
	return text, nil
}

// Le consommateur garde son résultat local jusqu’à la seconde vérification.
func inspectReadFile(ctx context.Context, root unix.Stat_t, policy readIgnorePolicy, expected *unix.Stat_t, consume func(io.Reader, int64) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validReadPath(policy.path) {
		return errReadDenied
	}
	dir, name, err := readParent(ctx, root, policy.path, policy.collect)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	var original, opened unix.Stat_t
	if unix.Fstatat(dir, name, &original, unix.AT_SYMLINK_NOFOLLOW) != nil {
		return errReadDenied
	}
	if expected != nil && !sameReadFile(*expected, original) {
		return errReadChanged
	}
	if original.Mode&unix.S_IFMT != unix.S_IFREG || original.Nlink != 1 || original.Dev != root.Dev {
		return errReadDenied
	}
	fd, err := unix.Openat(dir, name, readRegularFlags, 0)
	if err != nil {
		return errReadDenied
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	if unix.Fstat(fd, &opened) != nil || !sameReadFile(original, opened) {
		return errReadChanged
	}
	if err := verifyReadTarget(ctx, root, policy.path, opened, policy.recheck); err != nil {
		return err
	}
	if err := consume(file, opened.Size); err != nil {
		return err
	}
	return verifyReadTarget(ctx, root, policy.path, opened, policy.recheck)
}

func verifyReadTarget(ctx context.Context, root unix.Stat_t, path string, file unix.Stat_t, check readParentCheck) error {
	dir, name, err := readParent(ctx, root, path, check)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errReadChanged
	}
	defer unix.Close(dir)
	var current unix.Stat_t
	if unix.Fstatat(dir, name, &current, unix.AT_SYMLINK_NOFOLLOW) != nil || !sameReadFile(file, current) {
		return errReadChanged
	}
	return ctx.Err()
}

func sameReadFile(a, b unix.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Nlink == b.Nlink &&
		a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
}
