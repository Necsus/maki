//go:build (!darwin || ios) && (!linux || android) && !windows

package agent

import (
	"context"
	"errors"
)

const readSupported = false

type readRoot struct {
	path     string
	external bool
}

var errReadUnsupported = errors.New("read is not supported on this platform")

func captureReadRoot() (readRoot, error) { return readRoot{}, errReadUnsupported }

func captureExternalRoot(context.Context, string) (readRoot, error) {
	return readRoot{}, errReadUnsupported
}

func readFile(context.Context, readRoot, ReadRequest, bool) (string, error) {
	return "", errReadUnsupported
}
