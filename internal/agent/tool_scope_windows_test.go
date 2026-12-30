//go:build windows

package agent

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsNativeToolAvailability(t *testing.T) {
	tools := NativeTools()
	byName := make(map[string]Tool, len(tools))
	for _, tool := range tools {
		byName[tool.Name] = tool
	}
	for _, name := range []string{readName, lsName, findName, grepName} {
		if tool, ok := byName[name]; !ok || tool.Unavailable != "" {
			t.Fatalf("outil %s indisponible sous Windows : %+v", name, tool)
		}
	}
	for _, name := range []string{editName, writeName} {
		if tool, ok := byName[name]; !ok || tool.Unavailable == "" {
			t.Fatalf("outil %s devrait rester indisponible avant le Lot 2 : %+v", name, tool)
		}
	}
}

func TestWindowsPathValidation(t *testing.T) {
	for _, valid := range []string{
		".",
		"README.md",
		"sub/file.txt",
		`sub\file.txt`,
		`C:\Temp\file.txt`,
		`c:/temp/file.txt`,
		`C:\`,
	} {
		if !validToolPath(valid) {
			t.Fatalf("chemin valide rejeté : %q", valid)
		}
	}
	for _, invalid := range []string{
		"",
		`\\server\share\file.txt`,
		`//server/share/file.txt`,
		`\\?\C:\file.txt`,
		`\\.\CON`,
		`C:relative.txt`,
		`/unix/abs.txt`,
		`file.txt:stream`,
		`sub/CON`,
		`sub/nul.txt`,
		`sub/COM1.log`,
		`trailing.`,
		`trailing `,
		`../escape.txt`,
		`sub/../escape.txt`,
		`bad*name.txt`,
		`bad?name.txt`,
		"bad\x00name.txt",
	} {
		if validToolPath(invalid) {
			t.Fatalf("chemin invalide accepté : %q", invalid)
		}
	}
}

func TestWindowsFileToolsScopedReadSearchAndIgnore(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".agentignore"), []byte("secret.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "hello.txt"), []byte("alpha\nbeta\ngamma\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("TOP_SECRET\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hard_src.txt"), []byte("SHARED\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(dir, "hard_src.txt"), filepath.Join(dir, "hard_dst.txt")); err != nil {
		t.Fatalf("os.Link : %v", err)
	}

	root, err := captureReadRoot()
	if err != nil {
		t.Fatalf("captureReadRoot : %v", err)
	}

	t.Run("read allowed file with slash and backslash", func(t *testing.T) {
		readTool := readDefinition()
		out, err := readTool.Run(t.Context(), map[string]any{"path": `sub\hello.txt`, "start_line": 2, "line_count": 1}, nil)
		if err != nil || !strings.Contains(out, "beta") || strings.Contains(out, "alpha") {
			t.Fatalf("read inattendu : out=%q err=%v", out, err)
		}
		out2, err := readTool.Run(t.Context(), map[string]any{"path": "sub/hello.txt", "start_line": 1, "line_count": 2}, nil)
		if err != nil || !strings.Contains(out2, "alpha") || !strings.Contains(out2, "beta") {
			t.Fatalf("read slash inattendu : out=%q err=%v", out2, err)
		}
	})

	t.Run("read blocks ignored file without approval and allows with exception", func(t *testing.T) {
		readTool := readDefinition()
		if _, err := readTool.Run(t.Context(), map[string]any{"path": "secret.txt", "start_line": 1, "line_count": 5}, nil); !errors.Is(err, errReadIgnored) {
			t.Fatalf("fichier ignoré non bloqué : err=%v", err)
		}
		asked := false
		out, err := readTool.Run(t.Context(), map[string]any{"path": "secret.txt", "start_line": 1, "line_count": 5}, func(c ToolConsent) error {
			asked = true
			if !c.Scope.Ignored || c.Scope.Outside {
				t.Fatalf("portée d’exception inattendue : %+v", c.Scope)
			}
			return nil
		})
		if err != nil || !asked || !strings.Contains(out, "TOP_SECRET") {
			t.Fatalf("exception ignorée échouée : asked=%v out=%q err=%v", asked, out, err)
		}
	})

	t.Run("case alias rejected under agentignore", func(t *testing.T) {
		if _, err := readFile(t.Context(), root, ReadRequest{Path: "SECRET.TXT", Start: 1, End: 5}, false); !errors.Is(err, errReadIgnoreRules) {
			t.Fatalf("alias de casse non bloqué : err=%v", err)
		}
	})

	t.Run("hardlink rejected by read", func(t *testing.T) {
		if _, err := readFile(t.Context(), root, ReadRequest{Path: "hard_dst.txt", Start: 1, End: 5}, false); !errors.Is(err, errReadDenied) {
			t.Fatalf("lien dur non bloqué : err=%v", err)
		}
	})

	t.Run("ls lists directory entries", func(t *testing.T) {
		out, err := listDirectory(t.Context(), root, ".")
		if err != nil || !strings.Contains(out, "directory\t\"sub\"") || !strings.Contains(out, "file\t\"secret.txt\"") {
			t.Fatalf("ls inattendu : out=%q err=%v", out, err)
		}
	})

	t.Run("find locates files recursively", func(t *testing.T) {
		out, err := findFiles(t.Context(), root, ".", "*.txt")
		if err != nil || !strings.Contains(out, "sub/hello.txt") {
			t.Fatalf("find inattendu : out=%q err=%v", out, err)
		}
	})

	t.Run("grep respects agentignore and skips hardlinks", func(t *testing.T) {
		out, err := grepFiles(t.Context(), root, ".", "beta", "")
		if err != nil || !strings.Contains(out, `"sub/hello.txt":2: "beta"`) {
			t.Fatalf("grep inattendu : out=%q err=%v", out, err)
		}
		outSecret, err := grepFiles(t.Context(), root, ".", "TOP_SECRET", "")
		if err != nil || strings.Contains(outSecret, "TOP_SECRET") {
			t.Fatalf("grep a exposé un fichier ignoré : out=%q err=%v", outSecret, err)
		}
		outHard, err := grepFiles(t.Context(), root, ".", "SHARED", "")
		if err != nil || strings.Contains(outHard, "SHARED") {
			t.Fatalf("grep a lu un lien dur : out=%q err=%v", outHard, err)
		}
	})

	t.Run("external path requires approval", func(t *testing.T) {
		outside := t.TempDir()
		extFile := filepath.Join(outside, "ext.txt")
		if err := os.WriteFile(extFile, []byte("OUTSIDE_OK\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		readTool := readDefinition()
		if _, err := readTool.Run(t.Context(), map[string]any{"path": extFile, "start_line": 1, "line_count": 5}, nil); !errors.Is(err, errOutsideToolScope) {
			t.Fatalf("chemin extérieur accepté sans accord : err=%v", err)
		}
		asked := false
		out, err := readTool.Run(t.Context(), map[string]any{"path": extFile, "start_line": 1, "line_count": 5}, func(c ToolConsent) error {
			asked = true
			if !c.Scope.Outside {
				t.Fatalf("Outside non marqué : %+v", c.Scope)
			}
			return nil
		})
		if err != nil || !asked || !strings.Contains(out, "OUTSIDE_OK") {
			t.Fatalf("lecture extérieure autorisée échouée : asked=%v out=%q err=%v", asked, out, err)
		}
	})

	t.Run("directory junction is refused by read and skipped by find", func(t *testing.T) {
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "escape.txt"), []byte("ESCAPED\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		junction := filepath.Join(dir, "linkdir")
		cmd := exec.Command("cmd.exe", "/c", "mklink", "/J", junction, outside)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("création de jonction indisponible : %v (%s)", err, string(out))
		}
		if _, err := readFile(t.Context(), root, ReadRequest{Path: "linkdir/escape.txt", Start: 1, End: 5}, false); !errors.Is(err, errReadDenied) {
			t.Fatalf("jonction suivie par read : err=%v", err)
		}
		lsOut, err := listDirectory(t.Context(), root, ".")
		if err != nil || !strings.Contains(lsOut, "symbolic link\t\"linkdir\"") {
			t.Fatalf("jonction non signalée par ls : out=%q err=%v", lsOut, err)
		}
		findOut, err := findFiles(t.Context(), root, ".", "escape.txt")
		if err != nil || strings.Contains(findOut, "escape.txt") {
			t.Fatalf("jonction traversée par find : out=%q err=%v", findOut, err)
		}
	})

	t.Run("file symbolic link is refused by read and grep", func(t *testing.T) {
		link := filepath.Join(dir, "link.txt")
		if err := os.Symlink(filepath.Join(dir, "sub", "hello.txt"), link); err != nil {
			t.Skipf("création de lien symbolique indisponible : %v", err)
		}
		if _, err := readFile(t.Context(), root, ReadRequest{Path: "link.txt", Start: 1, End: 5}, false); !errors.Is(err, errReadDenied) {
			t.Fatalf("lien symbolique suivi par read : err=%v", err)
		}
		lsOut, err := listDirectory(t.Context(), root, ".")
		if err != nil || !strings.Contains(lsOut, "symbolic link\t\"link.txt\"") {
			t.Fatalf("lien symbolique non signalé par ls : out=%q err=%v", lsOut, err)
		}
		grepOut, err := grepFiles(t.Context(), root, ".", "alpha", "")
		if err != nil || strings.Contains(grepOut, `"link.txt"`) {
			t.Fatalf("lien symbolique suivi par grep : out=%q err=%v", grepOut, err)
		}
	})
}
