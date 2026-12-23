package agent

import (
	"context"
	"errors"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
)

const (
	maxIgnoreFile = 64 << 10
	maxIgnoreRead = 256 << 10
	maxIgnoreWork = 32 << 20
)

var (
	errReadIgnoreRules = errors.New("lecture refusée : règles .gitignore non vérifiables")
	errReadIgnored     = errors.New("lecture refusée : chemin ignoré par .gitignore")
)

type readIgnoreRule struct {
	base                     int
	include, dirOnly, rooted bool
	pattern                  string
	glob                     *regexp.Regexp
}

func parseReadIgnore(ctx context.Context, data string, base int, rules []readIgnoreRule) ([]readIgnoreRule, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	if strings.ContainsRune(data, 0) {
		return nil, errReadIgnoreRules
	}
	for line := range strings.SplitSeq(data, "\n") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line = trimIgnoreSpaces(strings.TrimSuffix(line, "\r"))
		if line == "" || line[0] == '#' {
			continue
		}
		rule := readIgnoreRule{base: base}
		line, rule.include = strings.CutPrefix(line, "!")
		line, rule.dirOnly = strings.CutSuffix(line, "/")
		line, rule.rooted = strings.CutPrefix(line, "/")
		if line == "" {
			continue
		}
		rule.rooted = rule.rooted || strings.Contains(line, "/")
		rule.pattern = line
		if strings.ContainsAny(line, "*?[\\") {
			expression, ok := readIgnoreExpression(line)
			if !ok {
				continue // Comme Git, un motif mal formé ne correspond à aucun chemin.
			}
			var err error
			rule.glob, err = regexp.Compile(expression)
			if err != nil {
				return nil, errReadIgnoreRules
			}
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func trimIgnoreSpaces(line string) string {
	end := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) {
			i++
			end = i + 1
		} else if line[i] != ' ' {
			end = i + 1
		}
	}
	return line[:end]
}

// Les chemins de read sont ASCII. Les classes et les échappements sont
// interprétés comme des octets, et seuls les globstars traversent un slash.
func readIgnoreExpression(pattern string) (string, bool) {
	var expr strings.Builder
	expr.WriteByte('^')
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			end := i + 1
			for end < len(pattern) && pattern[end] == '*' {
				end++
			}
			whole := end-i > 1 && (i == 0 || pattern[i-1] == '/')
			switch {
			case whole && end < len(pattern) && pattern[end] == '/':
				expr.WriteString("(?:[^/]+/)*")
				end++
			case whole && (end == len(pattern) || strings.HasPrefix(pattern[end:], `\/`)):
				expr.WriteString(".*")
			default:
				expr.WriteString("[^/]*")
			}
			i = end - 1
		case '?':
			expr.WriteString("[^/]")
		case '[':
			end, ok := writeIgnoreClass(&expr, pattern[i+1:])
			if !ok {
				return "", false
			}
			i += end
		case '\\':
			i++
			if i == len(pattern) {
				return "", false
			}
			fallthrough
		default:
			expr.WriteString(regexp.QuoteMeta(string(rune(pattern[i]))))
		}
	}
	expr.WriteByte('$')
	return expr.String(), true
}

func writeIgnoreClass(expr *strings.Builder, pattern string) (int, bool) {
	negated := strings.HasPrefix(pattern, "!") || strings.HasPrefix(pattern, "^")
	start := 0
	if negated {
		start++
	}
	var chars [128]bool
	previous := 0
	for i := start; i < len(pattern); i++ {
		c := int(pattern[i])
		switch {
		case c == ']' && i > start:
			writeIgnoreClassASCII(expr, chars, negated)
			return i + 1, true
		case c == '\\':
			i++
			if i == len(pattern) {
				return 0, false
			}
			c = int(pattern[i])
		case c == '-' && previous != 0 && i+1 < len(pattern) && pattern[i+1] != ']':
			i++
			if pattern[i] == '\\' {
				i++
			}
			if i == len(pattern) {
				return 0, false
			}
			for j := previous; j <= int(pattern[i]) && j < len(chars); j++ {
				chars[j] = true
			}
			previous = 0
			continue
		case strings.HasPrefix(pattern[i:], "[:"):
			if close := strings.IndexByte(pattern[i+2:], ']') + i + 2; close > i+2 && pattern[close-1] == ':' {
				if !addIgnorePOSIXClass(&chars, pattern[i:close+1]) {
					return 0, false
				}
				i, previous = close, 0
				continue
			}
		}
		if c < len(chars) {
			chars[c] = true
		}
		previous = c
	}
	return 0, false
}

func addIgnorePOSIXClass(chars *[128]bool, class string) bool {
	switch class {
	case "[:alnum:]", "[:alpha:]", "[:blank:]", "[:cntrl:]", "[:digit:]", "[:graph:]",
		"[:lower:]", "[:print:]", "[:punct:]", "[:space:]", "[:upper:]", "[:xdigit:]":
	default:
		return false
	}
	parsed, err := syntax.Parse("["+class+"]", syntax.POSIX)
	if err != nil {
		return false
	}
	for i := 0; i < len(parsed.Rune); i += 2 {
		for c := parsed.Rune[i]; c <= parsed.Rune[i+1] && c < rune(len(chars)); c++ {
			chars[c] = true
		}
	}
	return true
}

func writeIgnoreClassASCII(expr *strings.Builder, chars [128]bool, negated bool) {
	start := expr.Len()
	expr.WriteByte('[')
	for c := 32; c < 127; c++ {
		if c == '/' || chars[c] == negated {
			continue
		}
		expr.WriteString(`\x`)
		expr.WriteString(strconv.FormatInt(int64(c), 16))
		end := c
		for end+1 < 127 && end+1 != '/' && chars[end+1] != negated {
			end++
		}
		if end != c {
			expr.WriteString(`-\x`)
			expr.WriteString(strconv.FormatInt(int64(end), 16))
			c = end
		}
	}
	if expr.Len() == start+1 {
		// Aucun chemin autorisé ne contient NUL.
		expr.WriteString(`\x00`)
	}
	expr.WriteByte(']')
}

func ignoredReadPath(ctx context.Context, rules []readIgnoreRule, path, name string, dir bool, work *int) (bool, error) {
	// Le chemin de chaque dossier est vérifié avant de charger ses règles.
	// Une négation ne peut donc pas réinclure un descendant d'un dossier exclu.
	for _, rule := range slices.Backward(rules) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		*work -= 1
		if *work < 0 {
			return false, errReadIgnoreRules
		}
		if rule.dirOnly && !dir {
			continue
		}
		text := name
		if rule.rooted {
			text = path[rule.base:]
		}
		if rule.glob == nil {
			if text == rule.pattern {
				return !rule.include, nil
			}
			continue
		}
		*work -= len(rule.pattern) * len(text)
		if *work < 0 {
			return false, errReadIgnoreRules
		}
		if rule.glob.MatchString(text) {
			return !rule.include, nil
		}
	}
	return false, nil
}
