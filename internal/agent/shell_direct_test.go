package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type cwdShellExecutor struct{ dir string }

func (e cwdShellExecutor) LaunchDir() string { return e.dir }

func (cwdShellExecutor) Run(context.Context, ShellRequest) (ShellResult, error) {
	panic("unexpected shell process launch")
}

func TestDirectShellReadAndListInScope(t *testing.T) {
	if !readSupported {
		t.Skip("read not supported on this platform")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".agentignore"), []byte("secret.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("line1\nline2\nline3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("SECRET\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "note.txt"), []byte("subline\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		tool string
		cmd  string
		want string
		not  string
	}{
		{powershellName, "Get-Content README.md -TotalCount 2", "line2", "line3"},
		{powershellName, "Get-Content -TotalCount 1 README.md", "line1", "line2"},
		{powershellName, "Get-Content sub/note.txt", "subline", ""},
		{powershellName, "Get-ChildItem", `directory	"sub"`, ""},
		{powershellName, "Get-ChildItem sub", `file	"note.txt"`, ""},
		{bashName, "cat README.md", "line3", ""},
		{bashName, "head -n 2 README.md", "line2", "line3"},
		{bashName, "head -n1 README.md", "line1", "line2"},
		{bashName, "ls", `directory	"sub"`, ""},
		{bashName, "ls sub", `file	"note.txt"`, ""},
	} {
		t.Run(tc.tool+" "+tc.cmd, func(t *testing.T) {
			tool := NewShellTool(tc.tool, cwdShellExecutor{dir: resolved}, "")
			var event ToolExecution
			out, err := runTool(t.Context(), tool, tool.parseArguments(`{"command":"`+tc.cmd+`"}`), "", ToolHooks{
				Approve: func(ToolConsent) ToolDecision {
					t.Fatal("unexpected approval prompt for in-scope direct command")
					return ToolRefused
				},
				Observe: func(e ToolExecution) { event = e },
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !event.ShellDirect || !strings.Contains(out, "no shell started") {
				t.Fatalf("expected direct execution without shell: event=%+v out=%q", event, out)
			}
			if !strings.Contains(out, tc.want) || (tc.not != "" && strings.Contains(out, tc.not)) {
				t.Fatalf("unexpected output: %q (want %q, not %q)", out, tc.want, tc.not)
			}
		})
	}
}

func TestDirectShellFallsBackToAskOnUnsafeOrOutOfScope(t *testing.T) {
	if !readSupported {
		t.Skip("read not supported on this platform")
	}
	dir := t.TempDir()
	outside := t.TempDir()
	extFile := filepath.Join(outside, "ext.txt")
	if err := os.WriteFile(extFile, []byte("OUTSIDE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".agentignore"), []byte("secret.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("SECRET\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		tool string
		cmd  string
	}{
		{powershellName, "Get-Content secret.txt"},
		{powershellName, "Get-Content " + filepath.ToSlash(extFile)},
		{powershellName, "Get-Content ../secret.txt"},
		{powershellName, "Get-Content README.md -TotalCount 201"},
		{powershellName, "Get-Content README.md; echo hi"},
		{powershellName, "Get-ChildItem | Select-Object Name"},
		{powershellName, "Get-Content README.md  -TotalCount 1"},
		{powershellName, "Get-ChildItem -Recurse"},
		{bashName, "cat secret.txt"},
		{bashName, "cat " + filepath.ToSlash(extFile)},
		{bashName, "head -n 201 README.md"},
		{bashName, "ls -la"},
		{bashName, "cat README.md | wc -l"},
	}
	for _, tc := range cases {
		t.Run(tc.tool+" "+tc.cmd, func(t *testing.T) {
			launches := 0
			asked := false
			tool := NewShellTool(tc.tool, fakeShellExecutorWithDir(resolved, func(context.Context, ShellRequest) (ShellResult, error) {
				launches++
				return ShellResult{Output: "shell-ran"}, nil
			}), "")
			args := map[string]any{"command": tc.cmd, "timeout": 10}
			_, err := runTool(t.Context(), tool, args, "", ToolHooks{
				Approve: func(ToolConsent) ToolDecision {
					asked = true
					return ToolRefused
				},
			})
			if err == nil || !asked || launches != 0 {
				t.Fatalf("expected approval fallback without launch: asked=%v launches=%d err=%v", asked, launches, err)
			}
		})
	}
}

type dirFakeShellExecutor struct {
	dir string
	run func(context.Context, ShellRequest) (ShellResult, error)
}

func fakeShellExecutorWithDir(dir string, run func(context.Context, ShellRequest) (ShellResult, error)) ShellExecutor {
	return dirFakeShellExecutor{dir: dir, run: run}
}

func (e dirFakeShellExecutor) LaunchDir() string { return e.dir }

func (e dirFakeShellExecutor) Run(ctx context.Context, req ShellRequest) (ShellResult, error) {
	return e.run(ctx, req)
}
