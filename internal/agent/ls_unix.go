//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

var (
	errListChanged     = errors.New("listing denied: target changed, no results sent")
	errListInterrupted = errors.New("listing interrupted: no results sent")
)

func listDirectory(ctx context.Context, root readRoot, path string) (string, error) {
	dir, original, err := openListPath(ctx, root, path)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	if err := verifyListPath(ctx, root, path, original); err != nil {
		return "", err
	}
	entries, truncated, err := listEntries(ctx, dir)
	if err != nil {
		return "", err
	}
	if err := verifyListPath(ctx, root, path, original); err != nil {
		return "", err
	}
	text, truncated := listOutput(entries, truncated)
	if truncated {
		markToolResultTruncated(ctx)
	}
	return text, nil
}

// O_NOFOLLOW ne protège que le dernier composant : ouvrir chaque dossier
// depuis son parent et conserver sa signature pour revalider le parcours.
func openListPath(ctx context.Context, root readRoot, path string) (*os.File, []unix.Stat_t, error) {
	if !validListPath(path) {
		return nil, nil, errListDenied
	}
	fd, current, err := root.open(ctx)
	if err != nil {
		switch err {
		case errReadChanged:
			err = errListChanged
		case errReadDenied:
			err = errListDenied
		}
		return nil, nil, err
	}
	chain := []unix.Stat_t{current}
	if path != "." {
		for part := range strings.SplitSeq(path, "/") {
			if err := ctx.Err(); err != nil {
				unix.Close(fd)
				return nil, nil, err
			}
			next, err := unix.Openat(fd, part, readDirectoryFlags, 0)
			unix.Close(fd)
			if err != nil {
				return nil, nil, errListDenied
			}
			fd = next
			if unix.Fstat(fd, &current) != nil || current.Dev != root.Dev {
				unix.Close(fd)
				return nil, nil, errListDenied
			}
			chain = append(chain, current)
		}
	}
	return os.NewFile(uintptr(fd), path), chain, nil
}

func verifyListPath(ctx context.Context, root readRoot, path string, original []unix.Stat_t) error {
	dir, chain, err := openListPath(ctx, root, path)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errListChanged
	}
	defer dir.Close()
	if !slices.EqualFunc(chain, original, sameReadFile) {
		return errListChanged
	}
	return ctx.Err()
}

func listEntries(ctx context.Context, dir *os.File) ([]listEntry, bool, error) {
	var entries []listEntry
	fd := int(dir.Fd())
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		names, err := dir.Readdirnames(min(32, maxListEntries+1-len(entries)))
		if err != nil && err != io.EOF {
			return nil, false, errListInterrupted
		}
		for _, name := range names {
			if len(entries) == maxListEntries {
				return entries, true, nil // Une seule entrée témoin, jamais examinée au-delà du nom.
			}
			var entry unix.Stat_t
			if unix.Fstatat(fd, name, &entry, unix.AT_SYMLINK_NOFOLLOW) != nil {
				return nil, false, errListInterrupted
			}
			entries = append(entries, listEntry{name: name, kind: listKind(uint32(entry.Mode & unix.S_IFMT))})
		}
		if err == io.EOF {
			return entries, false, nil
		}
		if len(names) == 0 {
			return nil, false, errListInterrupted
		}
	}
}

func listKind(mode uint32) string {
	switch mode {
	case unix.S_IFREG:
		return "file"
	case unix.S_IFDIR:
		return "directory"
	case unix.S_IFLNK:
		return "symbolic link"
	case unix.S_IFIFO:
		return "pipe"
	case unix.S_IFSOCK:
		return "socket"
	case unix.S_IFBLK, unix.S_IFCHR:
		return "device"
	default:
		return "other"
	}
}
