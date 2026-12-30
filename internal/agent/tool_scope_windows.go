//go:build windows

package agent

import (
	"context"
	"path"
	"strings"
)

func validToolPath(value string) bool {
	normalized, abs, ok := normalizeWindowsToolPath(value)
	if !ok {
		return false
	}
	if abs {
		if len(normalized) == 3 {
			return true
		}
		local := normalized[3:]
		return len(normalized) <= 4096 && local != "." && validWindowsRelative(local)
	}
	return validWindowsRelative(normalized)
}

func resolveToolPath(ctx context.Context, launch readRoot, scope ToolScope, warning string, authorize ToolAuthorize) (readRoot, string, error) {
	target, abs, ok := normalizeWindowsToolPath(scope.Path)
	if !ok {
		return readRoot{}, "", errReadDenied
	}
	if !abs {
		return launch, target, nil
	}
	if strings.EqualFold(target, launch.path) {
		return launch, ".", nil
	}
	prefix := strings.TrimSuffix(launch.path, "/") + "/"
	if len(target) > len(prefix) && strings.EqualFold(target[:len(prefix)], prefix) {
		return launch, target[len(prefix):], nil
	}
	scope.Outside = true
	if err := requireToolException(authorize, scope, warning, errOutsideToolScope); err != nil {
		return readRoot{}, "", err
	}
	anchor, relative := target, "."
	if scope.Tool == readName || scope.Tool == editName || scope.Tool == writeName {
		anchor, relative = splitWindowsParentBase(target)
	}
	root, err := captureExternalRoot(ctx, anchor)
	return root, relative, err
}

func normalizeWindowsToolPath(value string) (normalized string, abs, ok bool) {
	if value == "" || len(value) > 4096 || strings.ContainsRune(value, 0) {
		return "", false, false
	}
	// Refuser les chemins UNC et de périphérique (\\server\share, \\?\..., \\.\...).
	if strings.HasPrefix(value, `\\`) || strings.HasPrefix(value, "//") {
		return "", false, false
	}
	s := strings.ReplaceAll(value, `\`, "/")
	if len(s) >= 2 && isASCIILetter(s[0]) && s[1] == ':' {
		if len(s) < 3 || s[2] != '/' {
			return "", false, false // Ex. C:foo (relatif au lecteur) interdit.
		}
		drive := strings.ToUpper(s[:1])
		rest := s[3:]
		if rest == "" {
			return drive + ":/", true, true
		}
		if !validWindowsRelative(rest) {
			return "", false, false
		}
		return drive + ":/" + rest, true, true
	}
	if strings.HasPrefix(s, "/") {
		return "", false, false
	}
	if !validWindowsRelative(s) {
		return "", false, false
	}
	return s, false, true
}

func validWindowsRelative(p string) bool {
	if p == "." {
		return true
	}
	if !validListPath(p) {
		return false
	}
	for part := range strings.SplitSeq(p, "/") {
		if !validWindowsComponent(part) {
			return false
		}
	}
	return true
}

func validWindowsComponent(part string) bool {
	if strings.ContainsAny(part, `:<>|"*?`) {
		return false
	}
	for i := 0; i < len(part); i++ {
		if part[i] < 0x20 {
			return false
		}
	}
	// Windows retire silencieusement les espaces et points finaux, créant des alias.
	if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
		return false
	}
	base, _, _ := strings.Cut(part, ".")
	if isWindowsReservedName(strings.ToUpper(base)) {
		return false
	}
	return true
}

func isWindowsReservedName(upper string) bool {
	switch upper {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func splitWindowsParentBase(normalized string) (anchor, rel string) {
	if len(normalized) <= 3 {
		return normalized, "."
	}
	anchor = path.Dir(normalized)
	if len(anchor) == 2 && anchor[1] == ':' {
		anchor += "/"
	}
	return anchor, path.Base(normalized)
}
