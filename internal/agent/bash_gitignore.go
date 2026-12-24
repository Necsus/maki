package agent

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

var errBashIgnoreUnsupported = errors.New("bash denied: .gitignore rule cannot be faithfully enforced by system confinement")

type bashIgnoreFile struct {
	dir   string // Chemin relatif au dossier de lancement ("" pour la racine).
	rules []readIgnoreRule
}

type bashSandboxConfig struct {
	rootPath     string
	tempDir      string
	ignoreFiles  []bashIgnoreFile
	excludedDirs []string // Dossiers existants déjà exclus par .gitignore (relatifs à rootPath).
}

func buildSeatbeltProfile(cfg bashSandboxConfig) (string, error) {
	if cfg.rootPath == "" || !strings.HasPrefix(cfg.rootPath, "/") || strings.ContainsAny(cfg.rootPath, "\r\n\x00") ||
		cfg.tempDir == "" || !strings.HasPrefix(cfg.tempDir, "/") || strings.ContainsAny(cfg.tempDir, "\r\n\x00") {
		return "", errors.New("bash denied: invalid confinement paths")
	}
	ignoreRules, err := translateGitignoreToSBPL(cfg.rootPath, cfg.ignoreFiles, cfg.excludedDirs)
	if err != nil {
		return "", err
	}
	metaDirs := collectMetadataDirs(cfg.rootPath, cfg.tempDir)
	var b strings.Builder
	b.WriteString("(version 1)\n")
	b.WriteString("(deny default)\n")
	b.WriteString("(allow process-exec process-fork)\n")
	b.WriteString("(allow signal (target same-sandbox))\n")
	b.WriteString("(allow sysctl-read)\n")
	b.WriteString("(allow file-read-metadata\n")
	for _, dir := range metaDirs {
		fmt.Fprintf(&b, "  (literal %q)\n", dir)
	}
	b.WriteString(")\n")
	b.WriteString("(allow file-read* file-map-executable\n")
	b.WriteString("  (literal \"/\")\n")
	for _, dir := range []string{
		"/bin", "/usr/bin", "/usr/lib", "/usr/libexec", "/usr/share",
		"/System/Cryptexes/OS", "/System/Volumes/Preboot/Cryptexes/OS",
		"/System/Library/Frameworks", "/System/Library/PrivateFrameworks", "/System/Library/Dyld",
		"/Library/Apple/System/Library/Dyld",
		"/usr/local/go", "/opt/homebrew", "/Library/Developer/CommandLineTools",
	} {
		fmt.Fprintf(&b, "  (subpath %q)\n", dir)
	}
	b.WriteString(")\n")
	b.WriteString("(allow file-read*\n")
	for _, file := range []string{
		"/System/Library/CoreServices/SystemVersion.plist",
		"/private/var/select/sh",
		"/dev/null", "/dev/zero", "/dev/random", "/dev/urandom",
	} {
		fmt.Fprintf(&b, "  (literal %q)\n", file)
	}
	b.WriteString("  (subpath \"/dev/fd\")\n")
	b.WriteString(")\n")
	b.WriteString("(allow file-write* (literal \"/dev/null\"))\n")
	b.WriteString("(allow file-read* file-write* file-map-executable\n")
	fmt.Fprintf(&b, "  (subpath %q)\n", cfg.rootPath)
	fmt.Fprintf(&b, "  (subpath %q)\n", cfg.tempDir)
	b.WriteString(")\n")
	for _, rule := range ignoreRules {
		b.WriteString(rule)
		b.WriteByte('\n')
	}
	b.WriteString("(deny network*)\n")
	return b.String(), nil
}

func collectMetadataDirs(paths ...string) []string {
	seen := make(map[string]bool)
	for _, dir := range []string{
		"/private", "/private/var", "/private/var/select", "/private/tmp",
		"/tmp", "/var", "/opt", "/usr", "/usr/local",
		"/Library", "/Library/Developer", "/System",
	} {
		seen[dir] = true
	}
	for _, p := range paths {
		cur := path.Dir(p)
		for {
			seen[cur] = true
			next := path.Dir(cur)
			if next == cur {
				break
			}
			cur = next
		}
	}
	result := make([]string, 0, len(seen))
	for dir := range seen {
		result = append(result, dir)
	}
	slices.Sort(result)
	return result
}

func translateGitignoreToSBPL(rootPath string, files []bashIgnoreFile, excludedDirs []string) ([]string, error) {
	rootCI := sbplRegexLiteral(strings.TrimSuffix(rootPath, "/"), true)
	rootExact := sbplRegexLiteral(strings.TrimSuffix(rootPath, "/"), false)
	var out []string
	var dirOnlyDenies []string
	hasNegation := false
	protectedDirs := make(map[string]bool)

	for _, file := range files {
		if file.dir != "" {
			addAncestorDirs(protectedDirs, file.dir)
		}
		prefixCI := rootCI
		prefixExact := rootExact
		if file.dir != "" {
			prefixCI += "/" + sbplRegexLiteral(file.dir, true)
			prefixExact += "/" + sbplRegexLiteral(file.dir, false)
		}
		for _, rule := range file.rules {
			if rule.include && rule.dirOnly {
				// Une négation réservée aux dossiers ne peut pas être traduite sans risque d’autoriser un fichier.
				return nil, errBashIgnoreUnsupported
			}
			caseInsensitive := !rule.include
			expr, ok := sbplGlobToERE(rule.pattern, caseInsensitive)
			if !ok {
				return nil, errBashIgnoreUnsupported
			}
			prefix := prefixCI
			if !caseInsensitive {
				prefix = prefixExact
			}
			var regex string
			switch {
			case rule.include && rule.rooted:
				regex = "^" + prefix + "/" + expr + "$"
			case rule.include && !rule.rooted:
				regex = "^" + prefix + "(/[^/]+)*/" + expr + "$"
			case !rule.include && rule.rooted:
				regex = "^" + prefix + "/" + expr + "(/.*)?$"
			default:
				regex = "^" + prefix + "(/[^/]+)*/" + expr + "(/.*)?$"
			}
			if rule.include {
				hasNegation = true
				out = append(out, fmt.Sprintf("(allow file-read* file-write* (regex %s))", sbplRegexToken(regex)))
			} else {
				stmt := fmt.Sprintf("(deny file-read* file-write* (regex %s))", sbplRegexToken(regex))
				out = append(out, stmt)
				if rule.dirOnly {
					dirOnlyDenies = append(dirOnlyDenies, stmt)
				}
			}
		}
	}

	// Empêcher une négation (ex. !ok.txt) de rouvrir un dossier déjà exclu.
	if hasNegation {
		out = append(out, dirOnlyDenies...)
		for _, dir := range excludedDirs {
			if dir == "" {
				continue
			}
			regex := "^" + rootCI + "/" + sbplRegexLiteral(dir, true) + "(/.*)?$"
			out = append(out, fmt.Sprintf("(deny file-read* file-write* (regex %s))", sbplRegexToken(regex)))
		}
	}

	// Empêcher de contourner un .gitignore en renommant un dossier qui en porte un.
	dirs := make([]string, 0, len(protectedDirs))
	for d := range protectedDirs {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	for _, d := range dirs {
		regex := "^" + rootCI + "/" + sbplRegexLiteral(d, true) + "$"
		out = append(out, fmt.Sprintf("(deny file-write-unlink (regex %s))", sbplRegexToken(regex)))
	}

	// Interdire en dernier toute création, modification, suppression ou renommage de .gitignore (toutes casses).
	out = append(out, fmt.Sprintf("(deny file-write* (regex %s))", sbplRegexToken("^"+rootCI+"(/[^/]+)*/\\.[gG][iI][tT][iI][gG][nN][oO][rR][eE]$")))
	return out, nil
}

// sbplRegexToken formate une ERE POSIX en littéral SBPL #"..." sans doubler les antislashs.
func sbplRegexToken(ere string) string {
	return `#"` + strings.ReplaceAll(ere, `"`, `\"`) + `"`
}

func addAncestorDirs(dst map[string]bool, rel string) {
	cur := rel
	for cur != "" && cur != "." && cur != "/" {
		dst[cur] = true
		cur = path.Dir(cur)
	}
}

func sbplRegexLiteral(s string, caseInsensitive bool) string {
	var b strings.Builder
	for _, r := range s {
		writeSBPLLiteralRune(&b, r, caseInsensitive)
	}
	return b.String()
}

func writeSBPLLiteralRune(b *strings.Builder, r rune, caseInsensitive bool) {
	if caseInsensitive && r >= 'a' && r <= 'z' {
		b.WriteByte('[')
		b.WriteRune(r)
		b.WriteRune(r - 'a' + 'A')
		b.WriteByte(']')
		return
	}
	if caseInsensitive && r >= 'A' && r <= 'Z' {
		b.WriteByte('[')
		b.WriteRune(r - 'A' + 'a')
		b.WriteRune(r)
		b.WriteByte(']')
		return
	}
	if strings.ContainsRune(`.^$+*?()|[]{}\`, r) {
		b.WriteByte('\\')
	}
	b.WriteRune(r)
}

// sbplGlobToERE traduit un motif .gitignore vers une ERE POSIX acceptée par Seatbelt.
// Retourne false si le motif ne peut pas être traduit fidèlement (refus fermé).
func sbplGlobToERE(pattern string, caseInsensitive bool) (string, bool) {
	if !utf8.ValidString(pattern) || strings.ContainsRune(pattern, 0) {
		return "", false
	}
	var expr strings.Builder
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
				expr.WriteString("([^/]+/)*")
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
			consumed, ok := writeSBPLClass(&expr, pattern[i+1:], caseInsensitive)
			if !ok {
				return "", false
			}
			i += 1 + consumed
		case '\\':
			i++
			if i == len(pattern) {
				return "", false
			}
			r, size := utf8.DecodeRuneInString(pattern[i:])
			writeSBPLLiteralRune(&expr, r, caseInsensitive)
			i += size
		default:
			r, size := utf8.DecodeRuneInString(pattern[i:])
			writeSBPLLiteralRune(&expr, r, caseInsensitive)
			i += size
		}
	}
	return expr.String(), true
}

func writeSBPLClass(expr *strings.Builder, pattern string, caseInsensitive bool) (int, bool) {
	negated := strings.HasPrefix(pattern, "!") || strings.HasPrefix(pattern, "^")
	start := 0
	if negated {
		start++
	}
	var chars [128]bool
	hasPrev := false
	previous := 0
	for i := start; i < len(pattern); {
		if pattern[i] == ']' && i > start {
			writeSBPLASCIIBits(expr, chars, negated)
			return i + 1, true
		}
		if pattern[i] >= utf8.RuneSelf {
			// Classe de caractères non-ASCII non garantie en ERE POSIX macOS : refus fermé.
			return 0, false
		}
		if pattern[i] == '-' && hasPrev && i+1 < len(pattern) && pattern[i+1] != ']' {
			i++
			if pattern[i] == '\\' {
				i++
			}
			if i == len(pattern) || pattern[i] >= utf8.RuneSelf {
				return 0, false
			}
			end := int(pattern[i])
			for c := previous; c <= end; c++ {
				markSBPLChar(&chars, c, caseInsensitive)
			}
			hasPrev = false
			i++
			continue
		}
		if strings.HasPrefix(pattern[i:], "[:") {
			if close := strings.IndexByte(pattern[i+2:], ']') + i + 2; close > i+2 && pattern[close-1] == ':' {
				posix, ok := ignorePOSIXClass(pattern[i : close+1])
				if !ok {
					return 0, false
				}
				for _, rg := range posix {
					for c := rg[0]; c <= rg[1] && c < 128; c++ {
						markSBPLChar(&chars, int(c), caseInsensitive)
					}
				}
				i, hasPrev = close+1, false
				continue
			}
		}
		if pattern[i] == '\\' {
			i++
			if i == len(pattern) || pattern[i] >= utf8.RuneSelf {
				return 0, false
			}
		}
		c := int(pattern[i])
		markSBPLChar(&chars, c, caseInsensitive)
		previous, hasPrev = c, true
		i++
	}
	return 0, false
}

func markSBPLChar(chars *[128]bool, c int, caseInsensitive bool) {
	if c < 0 || c >= 128 {
		return
	}
	chars[c] = true
	if caseInsensitive {
		if c >= 'a' && c <= 'z' {
			chars[c-'a'+'A'] = true
		} else if c >= 'A' && c <= 'Z' {
			chars[c-'A'+'a'] = true
		}
	}
}

func writeSBPLASCIIBits(expr *strings.Builder, chars [128]bool, negated bool) {
	expr.WriteByte('[')
	if negated {
		expr.WriteByte('^')
		expr.WriteByte('/')
		// Placer ']' en premier et '-' en dernier en ERE POSIX.
		if chars[']'] {
			expr.WriteByte(']')
		}
		for c := 32; c < 127; c++ {
			if c == '/' || c == ']' || c == '-' || c == '^' || !chars[c] {
				continue
			}
			expr.WriteByte(byte(c))
		}
		if chars['^'] {
			expr.WriteByte('^')
		}
		if chars['-'] {
			expr.WriteByte('-')
		}
		expr.WriteByte(']')
		return
	}
	wrote := false
	if chars[']'] {
		expr.WriteByte(']')
		wrote = true
	}
	for c := 32; c < 127; c++ {
		if c == '/' || c == ']' || c == '-' || c == '^' || !chars[c] {
			continue
		}
		expr.WriteByte(byte(c))
		wrote = true
	}
	if chars['^'] {
		expr.WriteByte('^')
		wrote = true
	}
	if chars['-'] {
		expr.WriteByte('-')
		wrote = true
	}
	if !wrote {
		// Classe impossible en pratique : utiliser un caractère de contrôle absent des noms courants.
		expr.WriteByte(0x1f)
	}
	expr.WriteByte(']')
}
