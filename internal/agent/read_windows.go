//go:build windows

package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

const readSupported = true

var (
	errReadDenied  = errors.New("read denied: file unavailable or not permitted")
	errReadChanged = errors.New("read denied: target or rules changed, no excerpt sent")
	errReadBudget  = errors.New("total read budget reached")
)

type readParentCheck func(ctx context.Context, dir windows.Handle, base int, rest string) error

func readParent(ctx context.Context, root readRoot, path string, check readParentCheck) (windows.Handle, string, error) {
	if path == "." || !validWindowsRelative(path) {
		return 0, "", errReadDenied
	}
	dir, _, err := root.open(ctx)
	if err != nil {
		return 0, "", err
	}
	for base := 0; ; {
		if err := ctx.Err(); err != nil {
			windows.CloseHandle(dir)
			return 0, "", err
		}
		if check != nil {
			if err := check(ctx, dir, base, path); err != nil {
				windows.CloseHandle(dir)
				return 0, "", err
			}
		}
		name, rest, more := strings.Cut(path, "/")
		if !more {
			return dir, name, nil
		}
		next, nextInfo, err := openDirNoFollow(dir, name)
		windows.CloseHandle(dir)
		if err != nil {
			return 0, "", errReadDenied
		}
		if nextInfo.volume != root.volume {
			windows.CloseHandle(next)
			return 0, "", errReadDenied
		}
		dir, path = next, rest
		base += len(name) + 1
	}
}

func readFile(ctx context.Context, root readRoot, request ReadRequest, exception bool) (string, error) {
	policy := newReadIgnorePolicy(request.Path)
	if exception {
		policy.exception = request.Path
	}
	var text string
	err := inspectReadFile(ctx, root, policy, nil, func(r io.Reader, size int64) error {
		var err error
		text, err = readExcerpt(ctx, r, size, request)
		return err
	})
	if err != nil {
		return "", err
	}
	return text, nil
}

func inspectReadFile(ctx context.Context, root readRoot, policy readIgnorePolicy, expected *winFileID, consume func(io.Reader, int64) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, name, err := readParent(ctx, root, policy.path, policy.collect)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(dir)
	original, err := statNoFollow(dir, name)
	if err != nil {
		return errReadDenied
	}
	if expected != nil && !sameReadFile(*expected, original) {
		return errReadChanged
	}
	if !ordinaryReadFile(original, root) {
		return errReadDenied
	}
	h, err := openFileNoFollow(dir, name)
	if err != nil {
		return errReadDenied
	}
	file := os.NewFile(uintptr(h), name)
	defer file.Close()
	opened, err := winStat(windows.Handle(file.Fd()))
	if err != nil || !sameReadFile(original, opened) {
		return errReadChanged
	}
	if err := verifyReadTarget(ctx, root, policy.path, opened, policy.recheck); err != nil {
		return err
	}
	if err := consume(file, opened.size()); err != nil {
		return err
	}
	return verifyReadTarget(ctx, root, policy.path, opened, policy.recheck)
}

func verifyReadTarget(ctx context.Context, root readRoot, path string, file winFileID, check readParentCheck) error {
	dir, name, err := readParent(ctx, root, path, check)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errReadChanged
	}
	defer windows.CloseHandle(dir)
	current, err := statNoFollow(dir, name)
	if err != nil || !sameReadFile(file, current) {
		return errReadChanged
	}
	return ctx.Err()
}

func ordinaryReadFile(file winFileID, root readRoot) bool {
	return file.attrs&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DEVICE) == 0 &&
		file.nlink == 1 && file.volume == root.volume
}

func sameReadFile(a, b winFileID) bool {
	return a.volume == b.volume && a.indexHigh == b.indexHigh && a.indexLow == b.indexLow &&
		a.attrs == b.attrs && a.nlink == b.nlink && a.sizeHigh == b.sizeHigh && a.sizeLow == b.sizeLow &&
		a.writeTime == b.writeTime && a.changeTime == b.changeTime
}
