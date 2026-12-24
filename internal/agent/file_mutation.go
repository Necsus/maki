package agent

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxMutationFile    = 1 << 20
	maxMutationPreview = 16 << 10
	mutationUnchanged  = "No changes."
)

var (
	errMutationPath  = errors.New("write denied: invalid path")
	errMutationScope = errors.New("write denied: name outside the automatic scope")
	errMutationText  = errors.New("write denied: not a text file or invalid UTF-8")
	errMutationLimit = errors.New("write denied: file or preview too large")
)

// MutationResult sépare le statut transmis de l’aperçu local. Un résultat
// vide indique qu’aucun changement n’était nécessaire.
type MutationResult struct {
	Preview string
	status  string
}

func runScopedMutation(ctx context.Context, launch readRoot, scope ToolScope, warning string, authorize ToolAuthorize,
	run func(readRoot, string, bool) (MutationResult, error)) (MutationResult, error) {
	root, target, err := resolveToolPath(ctx, launch, scope, warning, authorize)
	if err != nil {
		return MutationResult{}, err
	}
	if target == "." {
		return MutationResult{}, errMutationPath
	}
	if !root.external {
		reason := errMutationScope
		if validReadName(target) {
			result, err := run(root, target, false)
			if !errors.Is(err, errReadIgnored) {
				return result, err
			}
			reason = err
		}
		if err := requireToolException(authorize, scope, warning, reason); err != nil {
			return MutationResult{}, err
		}
	}
	return run(root, target, true)
}

func mutationText(text string) bool { return utf8.ValidString(text) && !strings.ContainsRune(text, 0) }

func mutationPreview(before, after string, creation bool) (string, error) {
	if len(before) > maxMutationPreview || len(after) > maxMutationPreview-len(before) {
		return "", errMutationLimit
	}
	preview := "+ " + strconv.QuoteToASCII(after)
	if !creation {
		preview = "- " + strconv.QuoteToASCII(before) + "\n" + preview
	}
	if len(preview) > maxMutationPreview {
		return "", errMutationLimit
	}
	return preview, nil
}
