//go:build (!darwin || ios) && (!linux || android)

package agent

import "context"

func listDirectory(context.Context, struct{}, string) (string, error) {
	return "", errListDenied
}
