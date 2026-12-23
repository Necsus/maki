//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"path"

	"golang.org/x/sys/unix"
)

var (
	errFindChanged     = errors.New("recherche refusée : le périmètre a changé, aucun résultat transmis")
	errFindInterrupted = errors.New("recherche interrompue : aucun résultat transmis")
)

func findFiles(ctx context.Context, root unix.Stat_t, start, pattern string) (string, error) {
	if err := checkFindRequest(start, pattern); err != nil {
		return "", err
	}
	dir, original, err := openListPath(ctx, root, start)
	if err != nil {
		return "", findPathError(err)
	}
	defer dir.Close()
	if err := verifyListPath(ctx, root, start, original); err != nil {
		return "", findPathError(err)
	}
	prefix := ""
	if start != "." {
		prefix = start + "/"
	}
	walk := findWalk{root: root, pattern: pattern}
	stopped, err := walk.scan(ctx, dir, prefix, 0)
	if err != nil {
		return "", err
	}
	if err := verifyListPath(ctx, root, start, original); err != nil {
		return "", findPathError(err)
	}
	walk.result.incomplete = walk.result.incomplete || stopped
	return walk.result.output(), nil
}

func findPathError(err error) error {
	switch err {
	case errListDenied:
		return errFindDenied
	case errListChanged:
		return errFindChanged
	default:
		return err
	}
}

type findWalk struct {
	root     unix.Stat_t
	pattern  string
	examined int
	result   findResult
}

// Le booléen arrête tout le parcours si un plafond global est atteint.
// La profondeur ne coupe que la branche concernée.
func (w *findWalk) scan(ctx context.Context, dir *os.File, prefix string, depth int) (bool, error) {
	fd := int(dir.Fd())
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		// Ne pas prélever des noms dans chaque dossier ouvert au-delà du budget global.
		names, err := dir.Readdirnames(1)
		if err == io.EOF {
			return false, nil
		}
		if err != nil || len(names) != 1 {
			return false, errFindInterrupted
		}
		if w.examined == maxFindExamined {
			return true, nil // Un seul nom témoin, jamais examiné ni transmis.
		}
		w.examined++
		name := names[0]
		var entry unix.Stat_t
		if unix.Fstatat(fd, name, &entry, unix.AT_SYMLINK_NOFOLLOW) != nil {
			return false, errFindInterrupted
		}
		if entry.Dev != w.root.Dev {
			continue
		}
		switch entry.Mode & unix.S_IFMT {
		case unix.S_IFREG:
			matched, _ := path.Match(w.pattern, name) // Motif validé avant le parcours.
			if matched && !w.result.add(prefix+name) {
				return true, nil
			}
		case unix.S_IFDIR:
			if depth == maxFindDepth {
				w.result.incomplete = true
				continue
			}
			if stop, err := w.descend(ctx, fd, name, prefix+name+"/", depth+1, entry); stop || err != nil {
				return stop, err
			}
		}
	}
}

func (w *findWalk) descend(ctx context.Context, parent int, name, prefix string, depth int, original unix.Stat_t) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	fd, err := unix.Openat(parent, name, readDirectoryFlags, 0)
	if err != nil {
		return false, errFindInterrupted
	}
	dir := os.NewFile(uintptr(fd), name)
	defer dir.Close()
	var current unix.Stat_t
	if unix.Fstat(fd, &current) != nil || !sameReadFile(original, current) {
		return false, errFindChanged
	}
	stop, err := w.scan(ctx, dir, prefix, depth)
	if err != nil {
		return false, err
	}
	if unix.Fstatat(parent, name, &current, unix.AT_SYMLINK_NOFOLLOW) != nil || !sameReadFile(original, current) {
		return false, errFindChanged
	}
	return stop, ctx.Err()
}
