//go:build (!darwin || ios) && (!linux || android) && !windows

package agent

import "context"

func listDirectory(context.Context, readRoot, string) (string, error) {
	return "", errListDenied
}
