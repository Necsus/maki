//go:build (!darwin || ios) && (!linux || android) && !windows

package agent

import "context"

func grepFiles(context.Context, readRoot, string, string, string) (string, error) {
	return "", errFindDenied
}
