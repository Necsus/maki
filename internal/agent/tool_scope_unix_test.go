//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runNativeScopeTest(t *testing.T, tool Tool, args map[string]any, approve func(ToolConsent) ToolDecision) (string, error) {
	t.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	parsed := tool.parseArguments(string(data))
	if parsed == nil {
		t.Fatalf("arguments du test invalides : %s", data)
	}
	return runTool(t.Context(), tool, parsed, string(data), ToolHooks{Approve: approve})
}

func TestToolScopesInsideLaunchDirectory(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".gitignore", "ignore.txt\nferme/\n")
	writeReadFile(t, "visible.txt", "témoin visible")
	writeReadFile(t, "Makefile", "témoin sans extension")
	writeReadFile(t, "exemple.toml", "témoin autre extension")
	writeReadFile(t, "ignore.txt", "témoin ignoré")
	writeReadFile(t, ".cache.txt", "témoin caché")
	for _, tc := range []struct {
		tool      Tool
		args      map[string]any
		want, not []string
	}{
		{lsDefinition(), map[string]any{"path": "."}, []string{"visible.txt", "ignore.txt", ".cache.txt"}, nil},
		{findDefinition(), map[string]any{"path": ".", "pattern": "*.txt"}, []string{"visible.txt", "ignore.txt", ".cache.txt"}, nil},
		{readDefinition(), map[string]any{"path": "visible.txt"}, []string{"témoin visible"}, nil},
		{readDefinition(), map[string]any{"path": "Makefile"}, []string{"témoin sans extension"}, nil},
		{readDefinition(), map[string]any{"path": "exemple.toml"}, []string{"témoin autre extension"}, nil},
		{grepDefinition(), map[string]any{"path": ".", "pattern": "témoin"}, []string{"témoin visible"}, []string{"témoin ignoré", "témoin caché", "témoin sans extension", "témoin autre extension"}},
	} {
		asked := false
		got, err := runNativeScopeTest(t, tc.tool, tc.args, func(ToolConsent) ToolDecision { asked = true; return ToolRefused })
		if asked || err != nil {
			t.Fatalf("%s in-scope : accord %v, erreur %v", tc.tool.Name, asked, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Fatalf("%s : %q absent de %q", tc.tool.Name, want, got)
			}
		}
		for _, not := range tc.not {
			if strings.Contains(got, not) {
				t.Fatalf("%s : %q ne doit pas figurer dans %q", tc.tool.Name, not, got)
			}
		}
	}
}

func TestExplicitReadExclusionRequiresAnException(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".gitignore", "ignore.txt\n")
	const contents = "témoin exclu"
	writeReadFile(t, "ignore.txt", contents)
	writeReadFile(t, ".cache.txt", contents)
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"ignore.txt", ".cache.txt", filepath.Join(root.path, "ignore.txt")} {
		args := map[string]any{"path": target, "line_count": 1}
		for _, decision := range []ToolDecision{ToolRefused, ToolApproved} {
			asked := 0
			got, err := runNativeScopeTest(t, readDefinition(), args, func(consent ToolConsent) ToolDecision {
				asked++
				want := ToolScope{Tool: "read", Path: target, Start: 1, Count: 1}
				if consent.Scope != want {
					t.Errorf("consentement : %+v, attendu %+v", consent.Scope, want)
				}
				return decision
			})
			if asked != 1 || decision == ToolApproved && (err != nil || !strings.Contains(got, contents)) ||
				decision == ToolRefused && (err == nil || got != "") {
				t.Fatalf("%s, décision %d : %q / %v / %d demandes", target, decision, got, err, asked)
			}
		}
	}
}

func TestGrepExceptionDoesNotLiftDescendantExclusions(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".gitignore", "ferme/\n")
	for _, start := range []string{"ferme", ".cache"} {
		if err := os.Mkdir(start, 0700); err != nil {
			t.Fatal(err)
		}
		writeReadFile(t, start+"/.gitignore", "ignore.txt\n")
		writeReadFile(t, start+"/visible.txt", "témoin visible")
		writeReadFile(t, start+"/ignore.txt", "témoin ignoré")
		writeReadFile(t, start+"/.cache.txt", "témoin caché")
		asked := 0
		got, err := runNativeScopeTest(t, grepDefinition(), map[string]any{"path": start, "pattern": "témoin"}, func(c ToolConsent) ToolDecision {
			asked++
			if c.Scope.Path != start || c.Scope.Outside {
				t.Errorf("exception inattendue : %+v", c.Scope)
			}
			return ToolApproved
		})
		if asked != 1 || err != nil || !strings.Contains(got, "témoin visible") || strings.Contains(got, "témoin ignoré") || strings.Contains(got, "témoin caché") {
			t.Fatalf("%s : %q / %v / %d demandes", start, got, err, asked)
		}
	}
}

func TestExternalScopeIsDecidedBeforeTargetIsOpened(t *testing.T) {
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	makeReadRoot(t)
	path := filepath.Join(outside, "nouveau")
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	scope := ToolScope{Tool: lsName, Path: path}
	_, _, err = resolveToolPath(t.Context(), root, scope, "noms fictifs", nil)
	if !errors.Is(err, errOutsideToolScope) {
		t.Fatalf("accès extérieur sans accord : %v", err)
	}
	got, err := runNativeScopeTest(t, lsDefinition(), map[string]any{"path": path}, func(c ToolConsent) ToolDecision {
		if !c.Scope.Outside || c.Scope.Path != path {
			t.Errorf("mauvaise cible : %+v", c.Scope)
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		writeReadFile(t, filepath.Join(path, "fictif.txt"), "témoin")
		return ToolApproved
	})
	if err != nil || !strings.Contains(got, "fictif.txt") {
		t.Fatalf("cible créée au moment de l’accord : %q / %v", got, err)
	}
}
