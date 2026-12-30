//go:build windows

package agent

import (
	"context"
	"errors"
	"path"

	"golang.org/x/sys/windows"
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
	incomplete, err := searchTree(ctx, root, start, func(_ context.Context, relative string, entry winFileID) (treeAction, error) {
		if entry.attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
			return treeDescend, nil
		}
		matched, _ := path.Match(pattern, path.Base(relative))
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
	defer windows.CloseHandle(dir)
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

type treeVisit func(context.Context, string, winFileID) (treeAction, error)

type treeWalk struct {
	root       readRoot
	visit      treeVisit
	examined   int
	incomplete bool
}

func (w *treeWalk) scan(ctx context.Context, dir windows.Handle, prefix string, depth int) (bool, error) {
	buf := allocDirBuf()
	restart := true
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		names, eof, err := readDirBatch(dir, restart, buf)
		restart = false
		if err != nil {
			return false, errFindInterrupted
		}
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			if w.examined == maxFindExamined {
				return true, nil
			}
			w.examined++
			entry, err := statNoFollow(dir, name)
			if err != nil {
				return false, errFindInterrupted
			}
			if entry.volume != w.root.volume || entry.attrs&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DEVICE) != 0 {
				continue
			}
			isDir := entry.attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0
			action, err := w.visit(ctx, prefix+name, entry)
			if action == treeStop || err != nil {
				return action == treeStop, err
			}
			if action != treeDescend || !isDir {
				continue
			}
			if depth == maxFindDepth {
				w.incomplete = true
				continue
			}
			if stop, err := w.descend(ctx, dir, name, prefix+name+"/", depth+1, entry); stop || err != nil {
				return stop, err
			}
		}
		if eof {
			return false, nil
		}
	}
}

func (w *treeWalk) descend(ctx context.Context, parent windows.Handle, name, prefix string, depth int, original winFileID) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	dir, current, err := openDirNoFollow(parent, name)
	if err != nil {
		return false, errFindInterrupted
	}
	defer windows.CloseHandle(dir)
	if !sameReadFile(original, current) {
		return false, errFindChanged
	}
	stop, err := w.scan(ctx, dir, prefix, depth)
	if err != nil {
		return false, err
	}
	current, err = statNoFollow(parent, name)
	if err != nil || !sameReadFile(original, current) {
		return false, errFindChanged
	}
	return stop, ctx.Err()
}
