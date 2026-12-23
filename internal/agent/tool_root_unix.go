//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

type readRoot struct {
	unix.Stat_t
	path     string
	external bool
}

func captureReadRoot() (readRoot, error) {
	var root readRoot
	dir, err := os.Getwd()
	if err != nil {
		return root, err
	}
	root.path, err = filepath.EvalSymlinks(dir)
	if err == nil {
		err = unix.Stat(".", &root.Stat_t)
	}
	return root, err
}

func captureExternalRoot(ctx context.Context, path string) (readRoot, error) {
	root := readRoot{path: path, external: true}
	fd, err := openAbsoluteDirectory(ctx, path)
	if err != nil {
		return root, err
	}
	defer unix.Close(fd)
	return root, unix.Fstat(fd, &root.Stat_t)
}

// Le chemin a été validé syntaxiquement ; ne suivre aucun de ses composants.
func openAbsoluteDirectory(ctx context.Context, path string) (int, error) {
	if err := ctx.Err(); err != nil {
		return -1, err
	}
	fd, err := unix.Open("/", readDirectoryFlags, 0)
	if err != nil {
		return -1, errReadDenied
	}
	if path != "/" {
		for part := range strings.SplitSeq(path[1:], "/") {
			if err := ctx.Err(); err != nil {
				unix.Close(fd)
				return -1, err
			}
			next, err := unix.Openat(fd, part, readDirectoryFlags, 0)
			unix.Close(fd)
			if err != nil {
				return -1, errReadDenied
			}
			fd = next
		}
	}
	return fd, nil
}

func (root readRoot) resultPath(relative string) string {
	if root.external {
		return strings.TrimSuffix(root.path, "/") + "/" + relative
	}
	return relative
}

func (root readRoot) open(ctx context.Context) (int, unix.Stat_t, error) {
	var current unix.Stat_t
	if err := ctx.Err(); err != nil {
		return -1, current, err
	}
	var fd int
	var err error
	if root.external {
		fd, err = openAbsoluteDirectory(ctx, root.path)
	} else {
		fd, err = unix.Open(".", readDirectoryFlags, 0)
	}
	if err != nil {
		if ctx.Err() != nil {
			return -1, current, ctx.Err()
		}
		return -1, current, errReadDenied
	}
	if unix.Fstat(fd, &current) != nil || current.Dev != root.Dev || current.Ino != root.Ino {
		unix.Close(fd)
		return -1, current, errReadChanged
	}
	return fd, current, nil
}
