package version

import (
	"runtime"
	"strings"
	"testing"
)

func TestStableOrder(t *testing.T) {
	for _, tc := range []struct {
		tag, current string
		newer        bool
	}{
		{"v0.10.0", "v0.9.0", true}, {"v1.0.0", "v0.99.99", true},
		{"v1.0.10", "v1.0.9", true}, {"v1.2.0", "v1.2.0", false},
		{"v1.2.0", "v1.3.0", false}, {"v1.2.1-rc.2", "v1.2.0", false},
		{"v01.0.0", "v0.1.0", false}, {"v1.2.3", "dev", false},
		{"v1.2.3/../other", "v1.0.0", false}, {"v1.2", "v0.1.0", false},
	} {
		if Newer(tc.tag, tc.current) != tc.newer {
			t.Errorf("Newer(%q, %q) != %t", tc.tag, tc.current, tc.newer)
		}
	}
}

func TestBuildMetadata(t *testing.T) {
	oldTag, oldCommit := Tag, commit
	t.Cleanup(func() { Tag, commit = oldTag, oldCommit })
	if !strings.HasPrefix(String(), "Maki dev ") {
		t.Fatal(String())
	}
	Tag, commit = "v0.1.0", "1234567890abcdef"
	if String() != "Maki v0.1.0 (1234567890ab) "+runtime.GOOS+"/"+runtime.GOARCH {
		t.Fatal(String())
	}
}
