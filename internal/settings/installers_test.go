package settings

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func extractSnippet(t *testing.T, path, start, end string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	inside := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == start {
			inside = true
			continue
		}
		if trimmed == end {
			if !inside {
				t.Fatalf("marque de fin sans début dans %s", path)
			}
			return strings.Join(lines, "\n") + "\n"
		}
		if inside {
			lines = append(lines, line)
		}
	}
	t.Fatalf("bloc de configuration introuvable dans %s", path)
	return ""
}

func withEnv(env []string, values map[string]string) []string {
	result := make([]string, 0, len(env)+len(values))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := values[name]; replaced {
			continue
		}
		result = append(result, entry)
	}
	for name, value := range values {
		result = append(result, name+"="+value)
	}
	return result
}

func installerCommand(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	if strings.HasSuffix(script, ".sh") {
		if _, err := exec.LookPath("sh"); err != nil {
			t.Skip("sh introuvable pour vérifier install.sh")
		}
		data, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		return exec.Command("sh", "-c", "umask 077\n"+string(data))
	}
	var name string
	for _, candidate := range []string{"powershell.exe", "powershell", "pwsh.exe", "pwsh"} {
		if found, err := exec.LookPath(candidate); err == nil {
			name = found
			break
		}
	}
	if name == "" {
		t.Skip("PowerShell introuvable pour vérifier install.ps1")
	}
	args := []string{"-NoProfile", "-NonInteractive"}
	if !strings.Contains(strings.ToLower(filepath.Base(name)), "pwsh") {
		args = append(args, "-ExecutionPolicy", "Bypass")
	}
	args = append(args, "-File", script)
	return exec.Command(name, args...)
}

func verifyInstallerSettings(t *testing.T, script string, unixModes bool) {
	t.Helper()
	home := t.TempDir()
	envHome := home
	if runtime.GOOS == "windows" {
		envHome = filepath.ToSlash(home)
	}
	run := func() {
		t.Helper()
		cmd := installerCommand(t, script)
		cmd.Env = withEnv(os.Environ(), map[string]string{
			"HOME":        envHome,
			"USERPROFILE": envHome,
			"SHELL":       "/bin/sh",
		})
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("script installateur : %v\n%s", err, output)
		}
	}
	run()
	settingsPath := filepath.Join(home, ".maki", "settings.json")
	if data, err := os.ReadFile(settingsPath); err != nil || strings.TrimSpace(string(data)) != "{}" {
		t.Fatalf("settings.json initial : %q, %v", data, err)
	}
	if unixModes && runtime.GOOS != "windows" {
		info, err := os.Stat(settingsPath)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("droits de settings.json : %v, %v", info, err)
		}
	}
	const existing = `{"opencode":"cle-conservee"}`
	if err := os.WriteFile(settingsPath, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	run()
	if data, err := os.ReadFile(settingsPath); err != nil || string(data) != existing {
		t.Fatalf("settings.json existant remplacé : %q, %v", data, err)
	}
}

func TestInstallShCreatesSettingsWithoutOverwrite(t *testing.T) {
	snippet := extractSnippet(t, filepath.Join("..", "..", "scripts", "install.sh"), "# Maki config files", "# /Maki config files")
	script := filepath.Join(t.TempDir(), "install-snippet.sh")
	if err := os.WriteFile(script, []byte(snippet), 0600); err != nil {
		t.Fatal(err)
	}
	verifyInstallerSettings(t, script, true)
}

func TestInstallPs1CreatesSettingsWithoutOverwrite(t *testing.T) {
	snippet := extractSnippet(t, filepath.Join("..", "..", "scripts", "install.ps1"), "# Maki config files", "# /Maki config files")
	script := filepath.Join(t.TempDir(), "install-snippet.ps1")
	content := "$ErrorActionPreference = 'Stop'\n" + snippet
	if err := os.WriteFile(script, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	verifyInstallerSettings(t, script, false)
}
