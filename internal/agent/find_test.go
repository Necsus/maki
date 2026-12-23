package agent

import (
	"strings"
	"testing"
)

func TestFindRejectsInvalidRequest(t *testing.T) {
	for _, pattern := range []string{"", "foo/bar", "foo\x00bar", "ok*[", `[a-]`, `fin\`, strings.Repeat("a", maxFindPattern+1)} {
		if err := checkFindRequest(".", pattern); err == nil {
			t.Errorf("motif %q accepté", pattern)
		}
	}
	for _, start := range []string{"", "//", "..", "docs/../ailleurs", "docs//guide"} {
		if err := checkFindRequest(start, "*.go"); err != errFindDenied {
			t.Errorf("départ %q : erreur inattendue %v", start, err)
		}
	}
}

func TestFindOutputByteLimitIncludesNoticeAndKeepsWholePaths(t *testing.T) {
	var result findResult
	path := strings.Repeat("abcdef/", 150) + "test.txt"
	for result.add(path) {
	}
	if result.bytes > maxFindBytes || result.bytes+len(path)+3 <= maxFindBytes {
		t.Fatalf("plafond incorrect : %d octets", result.bytes)
	}
	wantPaths := strings.Repeat(`"`+path+`"`+"\n", len(result.paths))
	// Force une marge insuffisante pour le marqueur après avoir atteint exactement le plafond.
	if !result.add(strings.Repeat("z", maxFindBytes-result.bytes-3)) {
		t.Fatal("le dernier chemin tient exactement dans le plafond")
	}
	result.incomplete = true
	got := result.output()
	paths, ok := strings.CutSuffix(got, findIncomplete)
	if len(got) > maxFindBytes || !ok || paths != wantPaths {
		t.Fatalf("résultat incomplet ou chemin coupé : %d octets", len(got))
	}
}
