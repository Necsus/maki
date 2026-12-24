package agent

import (
	"errors"
	"path"
	"testing"
)

func TestReadIgnorePatterns(t *testing.T) {
	for _, tc := range []struct {
		rules, candidate string
		dir, ignored     bool
	}{
		{"\ufeff# commentaire\r\n*.txt  \r\n!ok.txt", "docs/ok.txt", false, false},
		{"*.txt  \r\n!ok.txt", "docs/cache.txt", false, true},
		{"/cache.txt", "cache.txt", false, true},
		{"/cache.txt", "docs/cache.txt", false, false},
		{"src/cache.txt", "docs/src/cache.txt", false, false},
		{"cache/", "docs/cache", true, true},
		{"cache/", "docs/cache", false, false},
		{"src/**/cache.txt", "src/cache.txt", false, true},
		{"src/**/cache.txt", "src/a/b/cache.txt", false, true},
		{"**/src/cache.txt", "docs/src/cache.txt", false, true},
		{"src/**", "src", true, false},
		{"src/**", "src/docs/cache.txt", false, true},
		{"src/*/cache.txt", "src/a/b/cache.txt", false, false},
		{"src/a**/cache.txt", "src/a/b/cache.txt", false, false},
		{"src/[!x]a?he.[[:alpha:]][[:alpha:]][[:alpha:]]", "src/cache.txt", false, true},
		{"src/[!x]a?he.txt", "src/xa/he.txt", false, false},
		{"src/c[a-e]che.[^a-z]xt", "src/cache.1xt", false, true},
		{"src/c[[:digit:]]che.txt", "src/c7che.txt", false, true},
		{"src/c[\\]-a]che.txt", "src/cache.txt", false, true},
		{"src/c[he", "src/cache.txt", false, false},
		{"src/c[[:unknown:]]che.txt", "src/cache.txt", false, false},
		{`src/\cache.txt`, "src/cache.txt", false, true},
		{`src/cache.txt\`, "src/cache.txt", false, false},
		{`src/zone\ /`, "src/zone ", true, true},
		{"cache.txt\n!cache.txt\ncache.txt", "cache.txt", false, true},
		{"café.txt", "docs/café.txt", false, true},
		{"*é.txt", "docs/café.txt", false, true},
		{"caf?.txt", "docs/café.txt", false, true},
		{"caf[éè].txt", "docs/café.txt", false, true},
		{"caf[é-ê].txt", "docs/cafê.txt", false, true},
		{"caf[!a].txt", "docs/café.txt", false, true},
		{"caf[!é].txt", "docs/café.txt", false, false},
		{"caf[!é].txt", "docs/cafe.txt", false, true},
		{"src/[[:punct:]]x.txt", "src/a/x.txt", false, false},
		{"src/[[:punct:]]x.txt", "src/_x.txt", false, true},
		{`caf\é.txt`, "docs/café.txt", false, true},
		{".env", ".env", false, true},
		{".env*\n!.env.example", ".env.local", false, true},
		{".env*\n!.env.example", ".env.example", false, false},
	} {
		t.Run(tc.rules+" → "+tc.candidate, func(t *testing.T) {
			rules, err := parseReadIgnore(t.Context(), tc.rules, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			work := maxIgnoreWork
			got, err := ignoredReadPath(t.Context(), rules, tc.candidate, path.Base(tc.candidate), tc.dir, &work)
			if err != nil || got != tc.ignored {
				t.Fatalf("ignoré = %v, erreur = %v ; attendu %v", got, err, tc.ignored)
			}
		})
	}
}

func TestReadIgnoreMatchBudget(t *testing.T) {
	rules, err := parseReadIgnore(t.Context(), "*.txt", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	work := 4
	if _, err := ignoredReadPath(t.Context(), rules, "cache.txt", "cache.txt", false, &work); !errors.Is(err, errReadIgnoreRules) {
		t.Fatalf("plafond non appliqué : %v", err)
	}
}

func TestReadIgnoreRejectsInvalidUTF8(t *testing.T) {
	if _, err := parseReadIgnore(t.Context(), "cache.txt\n\xff\n", 0, nil); !errors.Is(err, errReadIgnoreRules) {
		t.Fatalf("UTF-8 invalide accepté : %v", err)
	}
}
