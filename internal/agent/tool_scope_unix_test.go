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

func TestToolScopesDoNotFallBackToGitignore(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".gitignore", "*\n")
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	writeReadFile(t, ".cache.txt", "témoin caché")
	writeReadFile(t, "secret.env", "témoin libre")
	writeReadFile(t, "café.go", "témoin unicode go")
	writeReadFile(t, "Makefile", "témoin sans extension")
	for _, tc := range []struct {
		tool Tool
		args map[string]any
		want []string
	}{
		{readDefinition(), map[string]any{"path": ".cache.txt"}, []string{"témoin caché"}},
		{readDefinition(), map[string]any{"path": "secret.env"}, []string{"témoin libre"}},
		{readDefinition(), map[string]any{"path": "café.go"}, []string{"témoin unicode go"}},
		{readDefinition(), map[string]any{"path": filepath.Join(root.path, ".cache.txt")}, []string{"témoin caché"}},
		{grepDefinition(), map[string]any{"path": ".", "pattern": "témoin"}, []string{"témoin caché", "témoin libre", "témoin unicode go", "témoin sans extension"}},
		{editDefinition(), map[string]any{"path": ".cache.txt", "old_text": "caché", "new_text": "modifié"}, []string{editApplied}},
		{writeDefinition(), map[string]any{"path": ".nouveau-café.toml", "operation": writeCreate, "content": "ok\n"}, []string{writeCreated}},
		{editDefinition(), map[string]any{"path": ".gitignore", "old_text": "*", "new_text": "*.tmp"}, []string{editApplied}},
	} {
		asked := false
		got, err := runNativeScopeTest(t, tc.tool, tc.args, func(ToolConsent) ToolDecision { asked = true; return ToolRefused })
		if asked || err != nil {
			t.Fatalf("%s sans .agentignore : accord %v, erreur %v", tc.tool.Name, asked, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Fatalf("%s : %q absent de %q", tc.tool.Name, want, got)
			}
		}
	}
}

func TestToolScopesInsideLaunchDirectory(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".agentignore", "ignore.txt\nferme/\n")
	writeReadFile(t, ".gitignore", "visible.txt\n!ignore.txt\n")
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
		{readDefinition(), map[string]any{"path": ".cache.txt"}, []string{"témoin caché"}, nil},
		{grepDefinition(), map[string]any{"path": ".", "pattern": "témoin"}, []string{"témoin visible", "témoin caché", "témoin sans extension", "témoin autre extension"}, []string{"témoin ignoré"}},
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
	writeReadFile(t, ".agentignore", "ignore.txt\n")
	const contents = "témoin exclu"
	writeReadFile(t, "ignore.txt", contents)
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"ignore.txt", filepath.Join(root.path, "ignore.txt")} {
		args := map[string]any{"path": target, "line_count": 1}
		for _, decision := range []ToolDecision{ToolRefused, ToolApproved} {
			asked := 0
			got, err := runNativeScopeTest(t, readDefinition(), args, func(consent ToolConsent) ToolDecision {
				asked++
				want := ToolScope{Tool: "read", Path: target, Start: 1, Count: 1, Ignored: true}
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
	writeReadFile(t, ".agentignore", "ferme/\n")
	if err := os.Mkdir("ferme", 0700); err != nil {
		t.Fatal(err)
	}
	writeReadFile(t, "ferme/.agentignore", "ignore.txt\n")
	writeReadFile(t, "ferme/visible.go", "témoin visible")
	writeReadFile(t, "ferme/.cache.txt", "témoin caché")
	writeReadFile(t, "ferme/ignore.txt", "témoin ignoré")
	asked := 0
	got, err := runNativeScopeTest(t, grepDefinition(), map[string]any{"path": "ferme", "pattern": "témoin"}, func(c ToolConsent) ToolDecision {
		asked++
		if c.Scope.Path != "ferme" || c.Scope.Outside {
			t.Errorf("exception inattendue : %+v", c.Scope)
		}
		return ToolApproved
	})
	if asked != 1 || err != nil || !strings.Contains(got, "témoin visible") || !strings.Contains(got, "témoin caché") || strings.Contains(got, "témoin ignoré") {
		t.Fatalf("ferme : %q / %v / %d demandes", got, err, asked)
	}
}

func TestAgentIgnoreMutationRequiresApproval(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, ".agentignore", "secret.txt\n")
	writeReadFile(t, "secret.txt", "témoin protégé")
	root, err := captureReadRoot()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		tool Tool
		args map[string]any
		file string
	}{
		{"edit racine", editDefinition(), map[string]any{"path": ".agentignore", "old_text": "secret.txt", "new_text": ""}, ".agentignore"},
		{"edit absolu intérieur", editDefinition(), map[string]any{"path": filepath.Join(root.path, ".agentignore"), "old_text": "secret.txt", "new_text": ""}, ".agentignore"},
		{"write replace racine", writeDefinition(), map[string]any{"path": ".agentignore", "operation": writeReplace, "content": ""}, ".agentignore"},
		{"write create sous-dossier", writeDefinition(), map[string]any{"path": "docs/.agentignore", "operation": writeCreate, "content": "!secret.txt\n"}, "docs/.agentignore"},
		{"write create alias casse", writeDefinition(), map[string]any{"path": "docs/.AGENTIGNORE", "operation": writeCreate, "content": "!secret.txt\n"}, "docs/.AGENTIGNORE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := runNativeScopeTest(t, tc.tool, tc.args, nil); err == nil {
				t.Fatal("modification de .agentignore acceptée sans accord")
			}
			asked := 0
			if _, err := runNativeScopeTest(t, tc.tool, tc.args, func(c ToolConsent) ToolDecision {
				asked++
				if !c.Scope.IgnoreRule || c.Scope.Outside || !strings.Contains(c.Warning, ".agentignore") {
					t.Errorf("consentement .agentignore incomplet : %+v", c)
				}
				return ToolRefused
			}); err == nil || asked != 1 {
				t.Fatalf("refus non respecté : err=%v, demandes=%d", err, asked)
			}
		})
	}
	data, err := os.ReadFile(".agentignore")
	if err != nil || string(data) != "secret.txt\n" {
		t.Fatalf(".agentignore modifié malgré les refus : %q, %v", data, err)
	}
	if _, err := os.Lstat("docs/.agentignore"); !os.IsNotExist(err) {
		t.Fatalf("docs/.agentignore créé malgré le refus : %v", err)
	}
	// Après refus, le fichier protégé reste ignoré.
	if got, err := runNativeScopeTest(t, readDefinition(), map[string]any{"path": "secret.txt"}, nil); err == nil || got != "" {
		t.Fatalf("secret.txt lisible après refus : %q, %v", got, err)
	}
	// Avec un accord ponctuel explicite, la modification aboutit.
	asked := 0
	if got, err := runNativeScopeTest(t, editDefinition(), map[string]any{"path": ".agentignore", "old_text": "secret.txt", "new_text": "autre.txt"}, func(c ToolConsent) ToolDecision {
		asked++
		return ToolApproved
	}); err != nil || got != editApplied || asked != 1 {
		t.Fatalf("modification approuvée : %q / %v / %d demandes", got, err, asked)
	}
}

func TestUnreadableAgentIgnoreBlocksWithoutException(t *testing.T) {
	makeReadRoot(t)
	writeReadFile(t, "visible.txt", "ancien\n")
	writeReadFile(t, ".agentignore", "# invalide \xff\n")
	for _, tc := range []struct {
		tool Tool
		args map[string]any
	}{
		{readDefinition(), map[string]any{"path": "visible.txt"}},
		{editDefinition(), map[string]any{"path": "visible.txt", "old_text": "ancien", "new_text": "nouveau"}},
		{writeDefinition(), map[string]any{"path": "neuf.txt", "operation": writeCreate, "content": "x"}},
	} {
		asked := false
		if _, err := runNativeScopeTest(t, tc.tool, tc.args, func(ToolConsent) ToolDecision { asked = true; return ToolApproved }); !errors.Is(err, errReadIgnoreRules) || asked {
			t.Fatalf("%s sur .agentignore illisible : err=%v, accord=%v", tc.tool.Name, err, asked)
		}
	}
}

func TestSiblingCommonPrefixRequiresApproval(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	launch := filepath.Join(parent, "projet")
	sibling := filepath.Join(parent, "projet-voisin")
	if err := os.Mkdir(launch, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(sibling, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sibling, "temoin.txt")
	writeReadFile(t, target, "extérieur voisin")
	t.Chdir(launch)

	asked := 0
	got, err := runNativeScopeTest(t, readDefinition(), map[string]any{"path": target}, func(c ToolConsent) ToolDecision {
		asked++
		if !c.Scope.Outside || c.Scope.Path != target {
			t.Errorf("voisin non marqué extérieur : %+v", c.Scope)
		}
		return ToolRefused
	})
	if asked != 1 || err == nil || got != "" {
		t.Fatalf("chemin voisin : %q / %v / %d demandes", got, err, asked)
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

func TestExternalTargetSwappedBetweenDecisionAndAccessIsRejected(t *testing.T) {
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeReadFile(t, filepath.Join(other, "temoin.txt"), "autre cible")
	target := filepath.Join(outside, "temoin.txt")
	writeReadFile(t, target, "initial")
	makeReadRoot(t)

	got, err := runNativeScopeTest(t, readDefinition(), map[string]any{"path": target}, func(c ToolConsent) ToolDecision {
		if err := os.Remove(target); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(other, "temoin.txt"), target); err != nil {
			t.Fatal(err)
		}
		return ToolApproved
	})
	if err == nil || got != "" {
		t.Fatalf("lien substitué accepté après accord : %q / %v", got, err)
	}
}
