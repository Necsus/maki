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
	mutationUnchanged  = "Aucun changement."
)

var (
	errMutationPath  = errors.New("écriture refusée : chemin invalide")
	errMutationScope = errors.New("écriture refusée : nom hors du périmètre automatique")
	errMutationText  = errors.New("écriture refusée : fichier non textuel ou UTF-8 invalide")
	errMutationLimit = errors.New("écriture refusée : fichier ou aperçu trop volumineux")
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
