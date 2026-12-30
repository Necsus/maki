//go:build (!darwin || ios) && (!linux || android) && !windows

package agent

import "context"

func findFiles(context.Context, readRoot, string, string) (string, error) {
	return "", errFindDenied
}
