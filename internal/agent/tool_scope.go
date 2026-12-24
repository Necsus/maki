package agent

import (
	"context"
	"errors"
	"path"
	"strings"
)

var errOutsideToolScope = errors.New("access denied: path outside the launch directory without approval")

func validToolPath(value string) bool {
	if local, absolute := strings.CutPrefix(value, "/"); absolute {
		return value == "/" || len(value) <= 4096 && local != "." && validListPath(local)
	}
	return validListPath(value)
}

// La syntaxe et les arguments sont déjà validés. Avant un accord, ne pas
// ouvrir la cible extérieure, même pour déterminer si elle existe.
func resolveToolPath(ctx context.Context, launch readRoot, scope ToolScope, warning string, authorize ToolAuthorize) (readRoot, string, error) {
	target := scope.Path
	if !strings.HasPrefix(target, "/") {
		return launch, target, nil
	}
	if target == launch.path {
		return launch, ".", nil
	}
	if relative, ok := strings.CutPrefix(target, strings.TrimSuffix(launch.path, "/")+"/"); ok {
		return launch, relative, nil
	}
	scope.Outside = true
	if err := requireToolException(authorize, scope, warning, errOutsideToolScope); err != nil {
		return readRoot{}, "", err
	}
	anchor, relative := target, "."
	if scope.Tool == readName || scope.Tool == editName || scope.Tool == writeName {
		anchor, relative = path.Dir(target), path.Base(target)
	}
	root, err := captureExternalRoot(ctx, anchor)
	return root, relative, err
}

func requireToolException(authorize ToolAuthorize, scope ToolScope, warning string, reason error) error {
	if authorize == nil {
		return reason
	}
	return authorize(ToolConsent{Scope: scope, Warning: warning})
}
