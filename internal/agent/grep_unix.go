//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"io"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	maxGrepFile = maxReadScan
	maxGrepRead = 8 << 20
)

var errGrepFileLimit = errors.New("fichier au-delà de la limite de lecture")

func grepFiles(ctx context.Context, root readRoot, start, pattern, exception string) (string, error) {
	if err := checkGrepRequest(start, pattern); err != nil {
		return "", err
	}
	walk := grepWalk{root: root, pattern: pattern, exception: exception, remaining: maxGrepRead}
	if start != "." {
		if err := walk.checkDirectory(ctx, start); err != nil {
			return "", err
		}
	}
	incomplete, err := searchTree(ctx, root, start, walk.visit)
	if err != nil {
		return "", err
	}
	walk.result.incomplete = walk.result.incomplete || incomplete
	return walk.result.output(), nil
}

type grepWalk struct {
	root      readRoot
	pattern   string
	exception string
	remaining int
	result    grepResult
}

func (w *grepWalk) policy(path string) readIgnorePolicy {
	policy := newReadIgnorePolicy(path)
	policy.total = &w.remaining
	policy.exception = w.exception
	return policy
}

func (w *grepWalk) checkDirectory(ctx context.Context, path string) error {
	policy := w.policy(path)
	policy.directory = true
	dir, _, err := readParent(ctx, w.root, path, policy.collect)
	if err == nil {
		unix.Close(dir)
	}
	return err
}

func (w *grepWalk) visit(ctx context.Context, path string, entry unix.Stat_t) (treeAction, error) {
	if entry.Mode&unix.S_IFMT == unix.S_IFDIR {
		if !validExceptionName(path, w.exception) {
			return treeSkip, nil
		}
		if err := w.checkDirectory(ctx, path); err != nil {
			return w.omit(err)
		}
		return treeDescend, nil
	}
	if entry.Nlink != 1 || !grepTextFileName(path) || !validExceptionName(path, w.exception) {
		return treeSkip, nil
	}
	stop := false
	err := inspectReadFile(ctx, w.root, w.policy(path), &entry, func(r io.Reader, size int64) error {
		text, err := w.read(ctx, r, size)
		if err == nil {
			stop, err = w.result.match(ctx, w.root.resultPath(path), w.pattern, text)
		}
		return err
	})
	if err != nil {
		return w.omit(err)
	}
	if stop {
		return treeStop, nil
	}
	return treeSkip, nil
}

func grepTextFileName(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".md")
}

func (w *grepWalk) omit(err error) (treeAction, error) {
	switch err {
	case errReadIgnored:
		return treeSkip, nil
	case errReadBudget:
		return treeStop, nil
	case errGrepFileLimit, errReadIgnoreRules, errReadDenied:
		w.result.incomplete = true
		return treeSkip, nil
	default:
		return treeStop, err
	}
}

func (w *grepWalk) read(ctx context.Context, r io.Reader, size int64) (string, error) {
	if size < 0 || size > maxGrepFile {
		return "", errGrepFileLimit
	}
	if size > int64(w.remaining) {
		return "", errReadBudget
	}
	// Réserver avant de lire, même si une erreur interrompt ensuite la lecture.
	w.remaining -= int(size)
	data := make([]byte, int(size))
	for offset := 0; offset < len(data); {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		end := min(offset+(32<<10), len(data))
		if _, err := io.ReadFull(r, data[offset:end]); err != nil {
			return "", errReadChanged
		}
		offset = end
	}
	return string(data), ctx.Err()
}
