//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"errors"

	"golang.org/x/sys/unix"
)

var errWriteExists = errors.New("création refusée : une entrée existe déjà à ce chemin")

func createTextFile(ctx context.Context, root readRoot, path, content, preview string, exception bool) (MutationResult, error) {
	policy := mutationPolicy(path, exception, true)
	dir, name, err := readParent(ctx, root, path, policy.collect)
	if err != nil {
		return MutationResult{}, err
	}
	defer unix.Close(dir)
	var entry unix.Stat_t
	switch unix.Fstatat(dir, name, &entry, unix.AT_SYMLINK_NOFOLLOW) {
	case nil:
		return MutationResult{}, errWriteExists
	case unix.ENOENT:
	default:
		return MutationResult{}, errEditDenied
	}
	if err := stageMutation(ctx, dir, content, nil, func(temp string, staged unix.Stat_t) error {
		return publishCreation(ctx, root, policy, dir, name, temp, staged)
	}); err != nil {
		return MutationResult{}, err
	}
	return MutationResult{Preview: preview, status: writeCreated}, nil
}

func publishCreation(ctx context.Context, root readRoot, before readIgnorePolicy, dir int, name, temp string, staged unix.Stat_t) error {
	after := mutationPolicy(before.path, before.exception != "", true)
	current, _, err := readParent(ctx, root, after.path, after.collect)
	if err != nil {
		return editConflict(ctx)
	}
	defer unix.Close(current)
	if !sameEditRules(before, after) {
		return editConflict(ctx)
	}
	if !sameStagedFile(dir, temp, staged) {
		return errEditWrite
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Le test d’absence qui fait autorité est celui du noyau, dans la même
	// opération que la publication. Ne jamais retomber sur Renameat simple.
	switch renameNoReplace(dir, temp, name) {
	case nil:
		return nil
	case unix.EEXIST, unix.ENOTEMPTY, unix.EISDIR:
		return errWriteExists
	default:
		return errEditWrite
	}
}
