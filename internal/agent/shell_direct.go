package agent

import (
	"context"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type directShellOp struct {
	list  bool
	path  string
	lines int
}

// runDirectShellCommand sert sans démarrer d’interpréteur un sous-ensemble
// strict de lectures et de listages confinés au dossier de lancement.
// Tout écart de syntaxe, hors-scope, exclusion .agentignore ou erreur locale
// renvoie handled=false pour retomber sur la demande d’accord normale.
func runDirectShellCommand(ctx context.Context, name, dir, command string) (out string, handled bool, err error) {
	if !readSupported {
		return "", false, nil
	}
	op, ok := parseDirectShellCommand(name, command)
	if !ok {
		return "", false, nil
	}
	root, err := captureReadRoot()
	if err != nil || !sameLaunchDir(root.path, dir) {
		return "", false, nil
	}
	if !validToolPath(op.path) {
		return "", false, nil
	}
	toolName := readName
	if op.list {
		toolName = lsName
	}
	anchor, target, err := resolveToolPath(ctx, root, ToolScope{Tool: toolName, Path: op.path}, "", nil)
	if err != nil || anchor.external {
		if ctx.Err() != nil {
			return "", true, ctx.Err()
		}
		return "", false, nil
	}
	var status, body string
	if op.list {
		status = "Launch directory listing (no shell started)."
		body, err = listDirectory(ctx, anchor, target)
	} else {
		if target == "." {
			return "", false, nil
		}
		status = "Launch directory read (no shell started)."
		body, err = readFile(ctx, anchor, ReadRequest{Path: target, Start: 1, End: op.lines}, false)
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", true, ctx.Err()
		}
		return "", false, nil
	}
	if event, ok := ctx.Value(toolExecutionKey{}).(*ToolExecution); ok {
		event.ShellDirect = true
		event.Output = shellPreview(body)
	}
	return formatShellModelOutput(status, ShellResult{Output: body}), true, nil
}

func sameLaunchDir(rootPath, dir string) bool {
	normDir := filepath.ToSlash(dir)
	if runtime.GOOS == "windows" {
		if len(normDir) >= 2 && ((normDir[0] >= 'A' && normDir[0] <= 'Z') || (normDir[0] >= 'a' && normDir[0] <= 'z')) && normDir[1] == ':' {
			normDir = strings.ToUpper(normDir[:1]) + normDir[1:]
		}
		return strings.EqualFold(rootPath, normDir)
	}
	return rootPath == normDir
}

func parseDirectShellCommand(name, command string) (directShellOp, bool) {
	if command == "" || strings.ContainsAny(command, "\r\n\t;|&<>$`(){}*?[]~'\"\x00") {
		return directShellOp{}, false
	}
	parts := strings.Split(command, " ")
	for _, p := range parts {
		if p == "" {
			return directShellOp{}, false
		}
	}
	switch name {
	case powershellName:
		return parseDirectPowerShell(parts)
	case bashName:
		return parseDirectBash(parts)
	default:
		return directShellOp{}, false
	}
}

func parseDirectPowerShell(parts []string) (directShellOp, bool) {
	switch parts[0] {
	case "Get-ChildItem":
		if len(parts) == 1 {
			return directShellOp{list: true, path: "."}, true
		}
		if len(parts) == 2 && !strings.HasPrefix(parts[1], "-") {
			return directShellOp{list: true, path: parts[1]}, true
		}
	case "Get-Content":
		if len(parts) == 2 && !strings.HasPrefix(parts[1], "-") {
			return directShellOp{path: parts[1], lines: maxReadLines}, true
		}
		if len(parts) == 4 && parts[2] == "-TotalCount" && !strings.HasPrefix(parts[1], "-") {
			if n, ok := parseDirectLineCount(parts[3]); ok {
				return directShellOp{path: parts[1], lines: n}, true
			}
		}
		if len(parts) == 4 && parts[1] == "-TotalCount" && !strings.HasPrefix(parts[3], "-") {
			if n, ok := parseDirectLineCount(parts[2]); ok {
				return directShellOp{path: parts[3], lines: n}, true
			}
		}
	}
	return directShellOp{}, false
}

func parseDirectBash(parts []string) (directShellOp, bool) {
	switch parts[0] {
	case "ls":
		if len(parts) == 1 {
			return directShellOp{list: true, path: "."}, true
		}
		if len(parts) == 2 && !strings.HasPrefix(parts[1], "-") {
			return directShellOp{list: true, path: parts[1]}, true
		}
	case "cat":
		if len(parts) == 2 && !strings.HasPrefix(parts[1], "-") {
			return directShellOp{path: parts[1], lines: maxReadLines}, true
		}
	case "head":
		if len(parts) == 4 && parts[1] == "-n" && !strings.HasPrefix(parts[3], "-") {
			if n, ok := parseDirectLineCount(parts[2]); ok {
				return directShellOp{path: parts[3], lines: n}, true
			}
		}
		if len(parts) == 3 && strings.HasPrefix(parts[1], "-n") && !strings.HasPrefix(parts[2], "-") {
			if n, ok := parseDirectLineCount(parts[1][2:]); ok {
				return directShellOp{path: parts[2], lines: n}, true
			}
		}
	}
	return directShellOp{}, false
}

func parseDirectLineCount(raw string) (int, bool) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxReadLines {
		return 0, false
	}
	return n, true
}
