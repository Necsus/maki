//go:build (!darwin || ios) && (!linux || android)

package agent

import "context"

const readSupported = false

func readAfterConsent(context.Context, string, ReadRequest, func(ReadRequest) bool) (string, error) {
	return "", errReadRefused
}
