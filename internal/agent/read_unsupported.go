//go:build (!darwin || ios) && (!linux || android)

package agent

import (
	"context"
	"errors"
)

const readSupported = false

func captureReadRoot() (struct{}, error) { return struct{}{}, nil }

func readFile(context.Context, struct{}, ReadRequest) (string, error) {
	return "", errors.New("plateforme sans prise en charge de read")
}
