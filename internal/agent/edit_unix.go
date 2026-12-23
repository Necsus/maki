//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

const editSupported = true

var (
	errEditDenied   = errors.New("écriture refusée : cible indisponible ou non autorisée")
	errEditChanged  = errors.New("écriture refusée : la cible, son contenu ou ses règles ont changé")
	errEditMetadata = errors.New("écriture refusée : métadonnées ou volume non pris en charge")
	errEditWrite    = errors.New("écriture échouée : le fichier n’a pas été publié")
	errEditCleanup  = errors.New("le fichier temporaire n’a pas pu être retiré")
)

type editSnapshot struct {
	root   readRoot
	policy readIgnorePolicy
	stamp  unix.Stat_t
	text   string
}

func mutationPolicy(path string, exception, creation bool) readIgnorePolicy {
	policy := newReadIgnorePolicy(path)
	policy.exactNames, policy.newLeaf = true, creation
	if exception {
		policy.exception = path
	}
	return policy
}

func replaceTextFile(ctx context.Context, root readRoot, path string, exception bool, status string,
	prepare func(string) (updated, preview string, err error)) (MutationResult, error) {
	policy := mutationPolicy(path, exception, false)
	dir, name, err := readParent(ctx, root, path, policy.collect)
	if err != nil {
		return MutationResult{}, err
	}
	defer unix.Close(dir)
	snapshot := editSnapshot{root: root, policy: policy}
	snapshot.text, snapshot.stamp, err = readEditSource(ctx, root, dir, name, nil)
	if err != nil {
		return MutationResult{}, err
	}
	if err := verifyReadTarget(ctx, root, path, snapshot.stamp, policy.recheck); err != nil {
		return MutationResult{}, editConflict(ctx)
	}
	updated, preview, err := prepare(snapshot.text)
	if err != nil || updated == snapshot.text {
		return MutationResult{}, err
	}
	if err := snapshot.commit(ctx, dir, name, updated); err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Preview: preview, status: status}, nil
}

func readEditSource(ctx context.Context, root readRoot, dir int, name string, expected *unix.Stat_t) (string, unix.Stat_t, error) {
	var entry, opened unix.Stat_t
	if err := ctx.Err(); err != nil {
		return "", opened, err
	}
	if unix.Fstatat(dir, name, &entry, unix.AT_SYMLINK_NOFOLLOW) != nil || !ordinaryReadFile(entry, root) {
		return "", opened, errEditDenied
	}
	if expected != nil && !sameEditFile(entry, *expected) {
		return "", opened, errEditChanged
	}
	// Un remplacement par renommage ne doit pas contourner le droit d’écriture du fichier.
	const flags = unix.O_RDWR | unix.O_NONBLOCK | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Openat(dir, name, flags, 0)
	if err != nil {
		return "", opened, errEditDenied
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	if unix.Fstat(fd, &opened) != nil || !sameEditFile(entry, opened) {
		return "", opened, errEditChanged
	}
	if opened.Size < 0 || opened.Size > maxMutationFile {
		return "", opened, errMutationLimit
	}
	if !plainEditFile(fd, opened) {
		return "", opened, errEditMetadata
	}
	data, err := io.ReadAll(io.LimitReader(file, opened.Size+1))
	if err != nil || int64(len(data)) != opened.Size || unix.Fstat(fd, &entry) != nil || !sameEditFile(opened, entry) {
		return "", opened, errEditChanged
	}
	return string(data), opened, ctx.Err()
}

func (s editSnapshot) commit(ctx context.Context, dir int, name, updated string) error {
	return stageMutation(ctx, dir, updated, &s.stamp, func(temp string, staged unix.Stat_t) error {
		return s.publish(ctx, dir, name, temp, staged)
	})
}

func stageMutation(ctx context.Context, dir int, content string, original *unix.Stat_t,
	publish func(string, unix.Stat_t) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	temp := ".maki-edit-" + rand.Text()
	fd, openErr := unix.Openat(dir, temp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if openErr != nil {
		return errEditWrite
	}
	file := os.NewFile(uintptr(fd), temp)
	var created unix.Stat_t
	if unix.Fstat(fd, &created) != nil {
		file.Close()
		return errors.Join(errEditWrite, errEditCleanup)
	}
	published := false
	defer func() {
		if !published && !removeEditTemp(dir, temp, created) {
			err = errors.Join(err, errEditCleanup)
		}
	}()
	source := created
	source.Mode = unix.S_IFREG | 0600
	if original != nil {
		source = *original
	}
	staged, err := writeEditTemp(file, created, source, content)
	if err != nil {
		return err
	}
	err = publish(temp, staged)
	published = err == nil
	return err
}

// Le descripteur du temporaire ne s’échappe pas ; toute erreur précède le renommage.
func writeEditTemp(file *os.File, created, source unix.Stat_t, updated string) (staged unix.Stat_t, err error) {
	defer func() {
		if file.Close() != nil && err == nil {
			err = errEditWrite
		}
	}()
	fd := int(file.Fd())
	if !plainEditFile(fd, created) {
		return staged, errEditMetadata
	}
	if _, err := file.WriteString(updated); err != nil {
		return staged, errEditWrite
	}
	if !sameEditOwner(created, source) && unix.Fchown(fd, int(source.Uid), int(source.Gid)) != nil {
		return staged, errEditMetadata
	}
	if unix.Fchmod(fd, uint32(source.Mode&0777)) != nil || unix.Fstat(fd, &staged) != nil ||
		staged.Mode != source.Mode || !sameEditOwner(staged, source) || !plainEditFile(fd, staged) {
		return staged, errEditMetadata
	}
	if file.Sync() != nil {
		return staged, errEditWrite
	}
	return staged, nil
}

func (s editSnapshot) publish(ctx context.Context, dir int, name, temp string, staged unix.Stat_t) error {
	// La création du temporaire change les dates du dossier. Revérifier les
	// exclusions, les identités des dossiers et les règles, pas ces dates.
	policy := newReadIgnorePolicy(s.policy.path)
	policy.exactNames, policy.exception = true, s.policy.exception
	current, _, err := readParent(ctx, s.root, policy.path, policy.collect)
	if err != nil {
		return editConflict(ctx)
	}
	defer unix.Close(current)
	if !sameEditRules(s.policy, policy) {
		return editConflict(ctx)
	}
	text, _, err := readEditSource(ctx, s.root, current, name, &s.stamp)
	if errors.Is(err, errEditMetadata) {
		return err
	}
	if err != nil || text != s.text {
		return editConflict(ctx)
	}
	if !sameStagedFile(dir, temp, staged) {
		return errEditWrite
	}
	if err := verifyReadTarget(ctx, s.root, policy.path, s.stamp, policy.recheck); err != nil {
		return editConflict(ctx)
	}
	if unix.Renameat(dir, temp, dir, name) != nil {
		return errEditWrite
	}
	return nil
}

func sameStagedFile(dir int, temp string, staged unix.Stat_t) bool {
	var current unix.Stat_t
	return unix.Fstatat(dir, temp, &current, unix.AT_SYMLINK_NOFOLLOW) == nil && sameEditFile(staged, current)
}

func sameEditRules(before, after readIgnorePolicy) bool {
	if len(before.stamps) != len(after.stamps) {
		return false
	}
	for offset, old := range before.stamps {
		new, ok := after.stamps[offset]
		if !ok || !sameEditIdentity(old.dir, new.dir) || old.present != new.present ||
			old.present && !sameEditFile(old.file, new.file) {
			return false
		}
	}
	return true
}

func editConflict(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errEditChanged
}

func removeEditTemp(dir int, name string, created unix.Stat_t) bool {
	var entry unix.Stat_t
	return unix.Fstatat(dir, name, &entry, unix.AT_SYMLINK_NOFOLLOW) == nil &&
		sameEditIdentity(entry, created) && unix.Unlinkat(dir, name, 0) == nil
}

func sameEditIdentity(a, b unix.Stat_t) bool { return a.Ino == b.Ino && a.Dev == b.Dev }
func sameEditOwner(a, b unix.Stat_t) bool    { return a.Uid == b.Uid && a.Gid == b.Gid }
func sameEditFile(a, b unix.Stat_t) bool     { return sameReadFile(a, b) && sameEditOwner(a, b) }
