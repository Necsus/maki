//go:build (!darwin || ios) && (!linux || android)

package agent

import (
	"context"
	"errors"
)

const editSupported = false

var errMutationUnsupported = errors.New("plateforme sans prise en charge de l’écriture")

func replaceTextFile(context.Context, readRoot, string, bool, string,
	func(string) (string, string, error)) (MutationResult, error) {
	return MutationResult{}, errMutationUnsupported
}

func createTextFile(context.Context, readRoot, string, string, string, bool) (MutationResult, error) {
	return MutationResult{}, errMutationUnsupported
}
