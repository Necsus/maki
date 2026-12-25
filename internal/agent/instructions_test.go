package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func instructionFixture(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestInstructionFilesBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, data, status string }{
		{"vide", "", "empty"},
		{"blanc", "\ufeff \n\t", "empty"},
		{"UTF-8", "début\xff", "not UTF-8 text"},
		{"NUL", "début\x00", "not UTF-8 text"},
		{"hors limite", strings.Repeat("é", maxInstructionBytes/2) + "x", "file too large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := t.TempDir()
			t.Chdir(t.TempDir())
			instructionFixture(t, filepath.Join(config, instructionName), tc.data)
			instructionFixture(t, instructionName, tc.data)
			files := LoadInstructionFiles(t.Context(), config)
			if files.Global.Status != tc.status || files.Local.Status != tc.status || files.prefix() != SystemInstructions {
				t.Fatalf("global=%q local=%q, préfixe de %d octets", files.Global.Status, files.Local.Status, len(files.prefix()))
			}
		})
	}
}

func TestInstructionFilesScopeBudgetAndDeduplication(t *testing.T) {
	config := t.TempDir()
	parent := t.TempDir()
	current := filepath.Join(parent, "project")
	child := filepath.Join(current, "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(current)
	instructionFixture(t, filepath.Join(parent, instructionName), "parent")
	instructionFixture(t, filepath.Join(child, instructionName), "child")
	if files := LoadInstructionFiles(t.Context(), config); files.prefix() != SystemInstructions || files.Local.Status != "not found" || files.Global.Status != "not found" {
		t.Fatalf("recherche hors périmètre : %+v", files)
	}
	global := strings.Repeat("é", maxInstructionBytes/2)
	local := strings.Repeat("b", maxInstructionBytes)
	instructionFixture(t, filepath.Join(config, instructionName), global)
	instructionFixture(t, instructionName, local)
	files := LoadInstructionFiles(t.Context(), config)
	if files.Global.Text != global || files.Local.Text != local {
		t.Fatal("le budget cumulé exact de 64 Kio doit être accepté")
	}
	t.Chdir(config)
	files = LoadInstructionFiles(t.Context(), config)
	if strings.Count(files.prefix(), global) != 1 || files.Local.Text != "" {
		t.Fatal("le fichier commun doit être chargé une seule fois")
	}
}

func TestProjectInstructionsRespectAgentIgnore(t *testing.T) {
	config := t.TempDir()
	t.Chdir(t.TempDir())
	instructionFixture(t, filepath.Join(config, instructionName), "GLOBAL")
	instructionFixture(t, instructionName, "LOCAL")
	instructionFixture(t, ".gitignore", "AGENTS.md\n")
	for _, tc := range []struct{ rules, status string }{
		{"/AGENTS.md\n", "excluded by .agentignore"},
		{"*.md\n!AGENTS.md\n", "active"},
		{"\xff", "cannot verify .agentignore"},
		{strings.Repeat("#", maxIgnoreFile+1), "cannot verify .agentignore"},
	} {
		instructionFixture(t, readIgnoreName, tc.rules)
		files := LoadInstructionFiles(t.Context(), config)
		if files.Global.Text != "GLOBAL" || files.Local.Status != tc.status || strings.Contains(files.prefix(), "LOCAL") != (tc.status == "active") {
			t.Fatalf("état attendu %s : %+v", tc.status, files)
		}
	}
}

func TestProjectInstructionsCannotBypassExclusionWithCaseAlias(t *testing.T) {
	t.Chdir(t.TempDir())
	instructionFixture(t, "agents.md", "NOT_FOR_MODEL")
	instructionFixture(t, readIgnoreName, "agents.md\n!AGENTS.md\n")
	if files := LoadInstructionFiles(t.Context(), t.TempDir()); files.prefix() != SystemInstructions {
		t.Fatal("alias de casse transmis malgré l’exclusion")
	}
}

func TestInstructionFilesRejectLinksAndNonRegularFiles(t *testing.T) {
	for _, kind := range []string{"directory", "symlink", "hardlink", "unreadable"} {
		t.Run(kind, func(t *testing.T) {
			config := t.TempDir()
			t.Chdir(t.TempDir())
			target := filepath.Join(t.TempDir(), "outside")
			instructionFixture(t, target, "NOT_FOR_MODEL")
			for _, path := range []string{instructionName, filepath.Join(config, instructionName)} {
				var err error
				switch kind {
				case "directory":
					err = os.Mkdir(path, 0700)
				case "symlink":
					err = os.Symlink(target, path)
					if err != nil && runtime.GOOS == "windows" {
						t.Skipf("création de lien indisponible : %v", err)
					}
				case "hardlink":
					err = os.Link(target, path)
				case "unreadable":
					if runtime.GOOS == "windows" || os.Geteuid() == 0 {
						t.Skip("permissions Unix non applicables")
					}
					err = os.WriteFile(path, []byte("NOT_FOR_MODEL"), 0)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			files := LoadInstructionFiles(t.Context(), config)
			if files.prefix() != SystemInstructions || files.Global.Status == "not found" || files.Local.Status == "not found" {
				t.Fatalf("source non rejetée : %+v", files)
			}
		})
	}
}
