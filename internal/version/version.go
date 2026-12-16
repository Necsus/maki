// Package version describes the running binary, not a pending installation.
package version

import (
	"fmt"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
)

// Set by GoReleaser. Local builds never opt into self-updates via Git metadata.
var (
	Tag    = "dev"
	commit string
)

func String() string {
	revision := commit
	if revision == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, setting := range info.Settings {
				if setting.Key == "vcs.revision" {
					revision = setting.Value
				}
			}
		}
	}
	if revision != "" {
		revision = fmt.Sprintf(" (%.12s)", revision)
	}
	return fmt.Sprintf("Maki %s%s %s/%s", Tag, revision, runtime.GOOS, runtime.GOARCH)
}

var stable = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func Stable(tag string) bool { return len(tag) <= 64 && stable.MatchString(tag) }

func Newer(candidate, current string) bool {
	if !Stable(candidate) || !Stable(current) {
		return false
	}
	parts := strings.Split(current[1:], ".")
	for i, n := range strings.Split(candidate[1:], ".") {
		if n != parts[i] {
			// Canonical decimal components have no leading zeroes.
			return len(n) > len(parts[i]) || len(n) == len(parts[i]) && n > parts[i]
		}
	}
	return false
}
