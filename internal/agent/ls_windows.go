//go:build windows

package agent

import (
	"context"
	"errors"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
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
	defer windows.CloseHandle(dir)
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

func openListPath(ctx context.Context, root readRoot, path string) (windows.Handle, []winFileID, error) {
	if !validWindowsRelative(path) {
		return 0, nil, errListDenied
	}
	h, current, err := root.open(ctx)
	if err != nil {
		switch err {
		case errReadChanged:
			err = errListChanged
		case errReadDenied:
			err = errListDenied
		}
		return 0, nil, err
	}
	chain := []winFileID{current}
	if path != "." {
		for part := range strings.SplitSeq(path, "/") {
			if err := ctx.Err(); err != nil {
				windows.CloseHandle(h)
				return 0, nil, err
			}
			next, nextInfo, err := openDirNoFollow(h, part)
			windows.CloseHandle(h)
			if err != nil || nextInfo.volume != root.volume {
				if next != 0 {
					windows.CloseHandle(next)
				}
				return 0, nil, errListDenied
			}
			h = next
			chain = append(chain, nextInfo)
		}
	}
	return h, chain, nil
}

func verifyListPath(ctx context.Context, root readRoot, path string, original []winFileID) error {
	dir, chain, err := openListPath(ctx, root, path)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errListChanged
	}
	defer windows.CloseHandle(dir)
	if !slices.EqualFunc(chain, original, sameReadFile) {
		return errListChanged
	}
	return ctx.Err()
}

func listEntries(ctx context.Context, dir windows.Handle) ([]listEntry, bool, error) {
	var entries []listEntry
	buf := allocDirBuf()
	restart := true
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		names, eof, err := readDirBatch(dir, restart, buf)
		restart = false
		if err != nil {
			return nil, false, errListInterrupted
		}
		for _, name := range names {
			if len(entries) == maxListEntries {
				return entries, true, nil
			}
			info, err := statNoFollow(dir, name)
			if err != nil {
				return nil, false, errListInterrupted
			}
			entries = append(entries, listEntry{name: name, kind: listKind(info.attrs)})
		}
		if eof {
			return entries, false, nil
		}
	}
}

func listKind(attrs uint32) string {
	switch {
	case attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0:
		return "symbolic link"
	case attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0:
		return "directory"
	case attrs&windows.FILE_ATTRIBUTE_DEVICE != 0:
		return "device"
	default:
		return "file"
	}
}
