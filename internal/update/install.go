package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/necsus/maki/internal/version"
)

func (c *Client) lock() (*os.File, error) {
	if !version.Stable(c.Current) || c.path == "" || c.initial == nil {
		return nil, errors.New("updates are only available for binaries distributed by Maki")
	}
	lock, err := lockFile(c.path + ".lock")
	if err != nil {
		return nil, fmt.Errorf("installation locked or directory inaccessible: %w", err)
	}
	current, err := os.Lstat(c.path)
	if err != nil || !os.SameFile(current, c.initial) || !current.Mode().IsRegular() {
		lock.Close()
		return nil, errors.New("the binary has changed since startup; restart Maki")
	}
	return lock, nil
}

func (c *Client) Install(ctx context.Context, tag string, progress func(string)) error {
	if !version.Newer(tag, c.Current) {
		return errors.New("no applicable stable update")
	}
	lock, err := c.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	data, err := c.download(ctx, tag, progress)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(c.path), ".maki-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	candidate := filepath.Join(dir, filepath.Base(c.path))
	if err := stage(ctx, candidate, data, tag); err != nil {
		return err
	}
	progress("Installing " + tag + "…")
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.replace(candidate)
}

func stage(ctx context.Context, path string, data []byte, tag string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	err = unpack(f, data, runtime.GOOS)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil || !strings.HasPrefix(string(out), "Maki "+tag+" ") ||
		!strings.HasSuffix(strings.TrimSpace(string(out)), " "+runtime.GOOS+"/"+runtime.GOARCH) {
		return errors.New("the new binary failed to start or has the wrong version or platform")
	}
	return nil
}

// Keep the previous executable alongside the installation for offline recovery.
func (c *Client) replace(candidate string) error {
	previous := c.path + ".previous"
	sum, err := fileDigest(c.path)
	if err != nil {
		return err
	}
	digestPath := previous + ".sha256"
	oldDigest, err := readBackupDigest(digestPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	marker := filepath.Join(filepath.Dir(candidate), "previous.sha256")
	if err := writeBackupDigest(marker, digestPath, []byte(sum)); err != nil {
		return err
	}
	backupChanged, err := activate(c.path, candidate, previous)
	if err == nil || backupChanged {
		return err
	}
	// Activation did not touch the previous binary; keep its original marker.
	if oldDigest == nil {
		return errors.Join(err, os.Remove(digestPath))
	}
	return errors.Join(err, writeBackupDigest(marker, digestPath, oldDigest))
}

func readBackupDigest(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const size = sha256.Size * 2
	digest, err := io.ReadAll(io.LimitReader(f, size+1))
	if err != nil || len(digest) > size {
		return nil, errors.New("backup checksum unreadable or too large")
	}
	return digest, nil
}

func writeBackupDigest(marker, path string, digest []byte) error {
	if err := os.WriteFile(marker, digest, 0600); err != nil {
		return err
	}
	return os.Rename(marker, path)
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if err := copyBinary(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (c *Client) Rollback() error {
	lock, err := c.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	previous := c.path + ".previous"
	info, err := os.Lstat(previous)
	if err != nil || !info.Mode().IsRegular() || os.SameFile(info, c.initial) {
		return errors.New("no previous version to restore")
	}
	want, err := readBackupDigest(previous + ".sha256")
	if err != nil {
		return err
	}
	got, err := fileDigest(previous)
	if err != nil || string(want) != got {
		return errors.New("backup unreadable or modified")
	}
	return restore(c.path, previous)
}
