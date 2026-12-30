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
	errFindChanged     = errors.New("search denied: scope changed, no results sent")
	errFindInterrupted = errors.New("search interrupted: no results sent")
)

func findFiles(ctx context.Context, root readRoot, start, pattern string) (string, error) {
	if err := checkFindRequest(start, pattern); err != nil {
		return "", err
	}
	var result findResult
	incomplete, err := searchTree(ctx, root, start, func(_ context.Context, relative string, entry unix.Stat_t) (treeAction, error) {
		if entry.Mode&unix.S_IFMT == unix.S_IFDIR {
			return treeDescend, nil
		}
		matched, _ := path.Match(pattern, path.Base(relative)) // Motif validé avant le parcours.
		if matched && !result.add(root.resultPath(relative)) {
			return treeStop, nil
		}
		return treeSkip, nil
	})
	if err != nil {
		return "", err
	}
	result.incomplete = incomplete
	if result.incomplete {
		markToolResultTruncated(ctx)
	}
	return result.output(), nil
}

type treeAction uint8

const (
	treeSkip treeAction = iota
	treeDescend
	treeStop
)

func searchTree(ctx context.Context, root readRoot, start string, visit treeVisit) (bool, error) {
	dir, original, err := openListPath(ctx, root, start)
	if err != nil {
		return false, findPathError(err)
	}
	defer dir.Close()
	if err := verifyListPath(ctx, root, start, original); err != nil {
		return false, findPathError(err)
	}
	prefix := ""
	if start != "." {
		prefix = start + "/"
	}
	walk := treeWalk{root: root, visit: visit}
	stopped, err := walk.scan(ctx, dir, prefix, 0)
	if err != nil {
		return false, err
	}
	if err := verifyListPath(ctx, root, start, original); err != nil {
		return false, findPathError(err)
	}
	return walk.incomplete || stopped, nil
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

type treeVisit func(context.Context, string, unix.Stat_t) (treeAction, error)

type treeWalk struct {
	root       readRoot
	visit      treeVisit
	examined   int
	incomplete bool
}

// Le booléen arrête tout le parcours si un plafond global est atteint.
// La profondeur ne coupe que la branche concernée.
func (w *treeWalk) scan(ctx context.Context, dir *os.File, prefix string, depth int) (bool, error) {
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
		kind := entry.Mode & unix.S_IFMT
		if kind != unix.S_IFREG && kind != unix.S_IFDIR {
			continue
		}
		action, err := w.visit(ctx, prefix+name, entry)
		if action == treeStop || err != nil {
			return action == treeStop, err
		}
		if action != treeDescend || kind != unix.S_IFDIR {
			continue
		}
		if depth == maxFindDepth {
			w.incomplete = true
			continue
		}
		if stop, err := w.descend(ctx, fd, name, prefix+name+"/", depth+1, entry); stop || err != nil {
			return stop, err
		}
	}
}

func (w *treeWalk) descend(ctx context.Context, parent int, name, prefix string, depth int, original unix.Stat_t) (bool, error) {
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
