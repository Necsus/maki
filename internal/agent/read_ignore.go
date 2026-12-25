package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	readIgnoreName       = ".agentignore"
	maxIgnoreFile        = 64 << 10
	maxIgnoreRead        = 256 << 10
	maxIgnoreWork        = 32 << 20
	maxIgnoreNameLookups = 16 << 10
)

var (
	errReadIgnoreRules = errors.New("read denied: could not verify " + readIgnoreName + " rules")
	errReadIgnored     = errors.New("read denied: path ignored by " + readIgnoreName)
)

type readIgnoreRule struct {
	base                     int
	include, dirOnly, rooted bool
	pattern                  string
	glob                     *regexp.Regexp
}

func parseReadIgnore(ctx context.Context, data string, base int, rules []readIgnoreRule) ([]readIgnoreRule, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	if !utf8.ValidString(data) || strings.ContainsRune(data, 0) {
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

// Les motifs et chemins sont en UTF-8. Seuls les globstars traversent un slash.
func readIgnoreExpression(pattern string) (string, bool) {
	var expr strings.Builder
	expr.WriteByte('^')
	for i := 0; i < len(pattern); {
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
			i = end
		case '?':
			expr.WriteString("[^/]")
			i++
		case '[':
			end, ok := writeIgnoreClass(&expr, pattern[i+1:])
			if !ok {
				return "", false
			}
			i += 1 + end
		case '\\':
			i++
			if i == len(pattern) {
				return "", false
			}
			r, size := utf8.DecodeRuneInString(pattern[i:])
			expr.WriteString(regexp.QuoteMeta(string(r)))
			i += size
		default:
			r, size := utf8.DecodeRuneInString(pattern[i:])
			expr.WriteString(regexp.QuoteMeta(string(r)))
			i += size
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
	var ranges [][2]rune
	hasPrevious := false
	var previous rune
	for i := start; i < len(pattern); {
		if pattern[i] == ']' && i > start {
			writeIgnoreClassRanges(expr, ranges, negated)
			return i + 1, true
		}
		if pattern[i] == '-' && hasPrevious && i+1 < len(pattern) && pattern[i+1] != ']' {
			i++
			if pattern[i] == '\\' {
				i++
			}
			if i == len(pattern) {
				return 0, false
			}
			end, size := utf8.DecodeRuneInString(pattern[i:])
			if previous <= end {
				ranges[len(ranges)-1] = [2]rune{previous, end}
			} else {
				ranges = ranges[:len(ranges)-1]
			}
			i += size
			hasPrevious = false
			continue
		}
		if strings.HasPrefix(pattern[i:], "[:") {
			if close := strings.IndexByte(pattern[i+2:], ']') + i + 2; close > i+2 && pattern[close-1] == ':' {
				posix, ok := ignorePOSIXClass(pattern[i : close+1])
				if !ok {
					return 0, false
				}
				ranges = append(ranges, posix...)
				i, hasPrevious = close+1, false
				continue
			}
		}
		if pattern[i] == '\\' {
			i++
			if i == len(pattern) {
				return 0, false
			}
		}
		r, size := utf8.DecodeRuneInString(pattern[i:])
		ranges = append(ranges, [2]rune{r, r})
		previous, hasPrevious = r, true
		i += size
	}
	return 0, false
}

func ignorePOSIXClass(class string) ([][2]rune, bool) {
	switch class {
	case "[:alnum:]", "[:alpha:]", "[:blank:]", "[:cntrl:]", "[:digit:]", "[:graph:]",
		"[:lower:]", "[:print:]", "[:punct:]", "[:space:]", "[:upper:]", "[:xdigit:]":
	default:
		return nil, false
	}
	parsed, err := syntax.Parse("["+class+"]", syntax.POSIX)
	if err != nil {
		return nil, false
	}
	ranges := make([][2]rune, 0, len(parsed.Rune)/2)
	for i := 0; i < len(parsed.Rune); i += 2 {
		ranges = append(ranges, [2]rune{parsed.Rune[i], parsed.Rune[i+1]})
	}
	return ranges, true
}

func writeIgnoreClassRanges(expr *strings.Builder, ranges [][2]rune, negated bool) {
	expr.WriteByte('[')
	if negated {
		expr.WriteString("^/")
	}
	wrote := false
	emit := func(lo, hi rune) {
		if lo > hi {
			return
		}
		writeClassRune(expr, lo)
		if hi > lo {
			expr.WriteByte('-')
			writeClassRune(expr, hi)
		}
		wrote = true
	}
	for _, r := range ranges {
		if !negated && r[0] <= '/' && '/' <= r[1] {
			emit(r[0], '/'-1)
			emit('/'+1, r[1])
			continue
		}
		emit(r[0], r[1])
	}
	if !negated && !wrote {
		// Aucun chemin autorisé ne contient NUL.
		expr.WriteString(`\x00`)
	}
	expr.WriteByte(']')
}

func writeClassRune(expr *strings.Builder, r rune) {
	if strings.ContainsRune(`\]-^[`, r) {
		expr.WriteByte('\\')
	}
	expr.WriteRune(r)
}

// Sur un volume insensible à la casse, un alias ne doit pas contourner les exclusions.
func checkExactName(ctx context.Context, file *os.File, name string, budget *int) error {
	for *budget > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		names, err := file.Readdirnames(min(64, *budget))
		*budget -= len(names)
		if err != nil && err != io.EOF {
			return errReadIgnoreRules
		}
		if slices.Contains(names, name) {
			return nil
		}
		if err == io.EOF || len(names) == 0 {
			break
		}
	}
	return errReadIgnoreRules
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
