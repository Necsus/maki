package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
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
		return nil, errors.New("mise à jour réservée aux binaires distribués par Maki")
	}
	lock, err := lockFile(c.path + ".lock")
	if err != nil {
		return nil, fmt.Errorf("installation verrouillée ou dossier non accessible : %w", err)
	}
	current, err := os.Lstat(c.path)
	if err != nil || !os.SameFile(current, c.initial) || !current.Mode().IsRegular() {
		lock.Close()
		return nil, errors.New("le binaire a changé depuis le lancement ; relancez Maki")
	}
	return lock, nil
}

func (c *Client) Install(ctx context.Context, tag string, progress func(string)) error {
	if !version.Newer(tag, c.Current) {
		return errors.New("aucune mise à jour stable applicable")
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
	progress("Installation de " + tag + "…")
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
		return errors.New("le nouveau binaire ne démarre pas ou sa version ou sa plateforme est incorrecte")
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
	marker := filepath.Join(filepath.Dir(candidate), "previous.sha256")
	if err := os.WriteFile(marker, []byte(sum), 0600); err != nil {
		return err
	}
	if err := os.Rename(marker, previous+".sha256"); err != nil {
		return err
	}
	return activate(c.path, candidate, previous)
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
		return errors.New("aucune version précédente à restaurer")
	}
	want, err := os.ReadFile(previous + ".sha256")
	if err != nil {
		return err
	}
	got, err := fileDigest(previous)
	if err != nil || string(want) != got {
		return errors.New("sauvegarde illisible ou altérée")
	}
	return restore(c.path, previous)
}
