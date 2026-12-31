package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMissingSettingsFileHasNoKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent", "settings.json")
	key, err := ReadKey(path, "opencode")
	if err != nil || key != "" {
		t.Fatalf("clé %q, erreur %v", key, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("la lecture ne doit pas créer le fichier : %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("la lecture ne doit pas créer le répertoire : %v", err)
	}
}

func TestSaveKeyCreatesRestrictedFileAndPreservesEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".maki", "settings.json")
	if err := SaveKey(path, "omlx", "ancienne-valeur"); err != nil {
		t.Fatal(err)
	}
	if err := SaveKey(path, "opencode", "nouvelle-valeur"); err != nil {
		t.Fatal(err)
	}
	for provider, want := range map[string]string{"omlx": "ancienne-valeur", "opencode": "nouvelle-valeur"} {
		got, err := ReadKey(path, provider)
		if err != nil || got != want {
			t.Fatalf("%s : %q, %v", provider, got, err)
		}
	}
	if runtime.GOOS != "windows" {
		file, err := os.Stat(path)
		if err != nil || file.Mode().Perm() != 0600 {
			t.Fatalf("droits du fichier : %v, %v", file, err)
		}
		dir, err := os.Stat(filepath.Dir(path))
		if err != nil || dir.Mode().Perm() != 0700 {
			t.Fatalf("droits du répertoire : %v, %v", dir, err)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("fichiers temporaires restants : %v, %v", entries, err)
	}
	var raw map[string]string
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &raw) != nil || len(raw) != 2 {
		t.Fatalf("contenu JSON invalide : %s, %v", data, err)
	}
}

func TestMalformedSettingsFileIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".maki", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const invalid = `{"opencode":"valeur-sensible"`
	if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	if key, err := ReadKey(path, "opencode"); err == nil || key != "" || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "valeur-sensible") {
		t.Fatalf("lecture mal formée : %q, %v", key, err)
	}
	if err := SaveKey(path, "omlx", "nouvelle"); err == nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "valeur-sensible") {
		t.Fatalf("écriture mal formée : %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != invalid {
		t.Fatalf("fichier modifié : %q, %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("fichiers temporaires restants : %v, %v", entries, err)
	}
}

func TestNoColorSetting(t *testing.T) {
	testBoolSetting(t, NoColor, "no_color")
}

func TestNoUpdateCheckSetting(t *testing.T) {
	testBoolSetting(t, NoUpdateCheck, "no_update_check")
}

func testBoolSetting(t *testing.T, read func(string) (bool, error), name string) {
	t.Helper()
	missing := filepath.Join(t.TempDir(), "absent", "settings.json")
	if disabled, err := read(missing); err != nil || disabled {
		t.Fatalf("fichier absent : %t, %v", disabled, err)
	}
	for _, tc := range []struct {
		content  string
		disabled bool
	}{
		{`{}`, false},
		{`{"` + name + `":false}`, false},
		{`{"` + name + `":true}`, true},
		{`{"opencode":"clé","` + name + `":true}`, true},
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
			t.Fatal(err)
		}
		disabled, err := read(path)
		if err != nil || disabled != tc.disabled {
			t.Fatalf("%s : %t, %v", tc.content, disabled, err)
		}
	}
	for _, invalid := range []string{
		`{"` + name + `":"true"}`, `{"` + name + `":null}`, `{"` + name + `":1}`, `{"` + name + `":{}}`,
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := read(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("%q accepté : %v", invalid, err)
		}
	}
}

func TestReadKeysExcludesBoolSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"opencode":"clé","no_color":true,"no_update_check":true,"copilot-client-id":"id","omlx":""}`), 0600); err != nil {
		t.Fatal(err)
	}
	keys, err := ReadKeys(path)
	if err != nil || len(keys) != 3 || keys["opencode"] != "clé" || keys["copilot-client-id"] != "id" || keys["omlx"] != "" {
		t.Fatalf("entrées lues : %+v, %v", keys, err)
	}
	for _, name := range []string{"no_color", "no_update_check"} {
		if _, ok := keys[name]; ok {
			t.Fatalf("%s ne doit pas être exposé comme une clé", name)
		}
	}
	missing := filepath.Join(t.TempDir(), "absent", "settings.json")
	if keys, err := ReadKeys(missing); err != nil || len(keys) != 0 {
		t.Fatalf("fichier absent : %+v, %v", keys, err)
	}
}

func TestSaveKeyPreservesBoolSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".maki", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"no_color":true,"no_update_check":true,"opencode":"ancienne"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SaveKey(path, "omlx", "nouvelle"); err != nil {
		t.Fatal(err)
	}
	if disabled, err := NoColor(path); err != nil || !disabled {
		t.Fatalf("no_color perdu : %t, %v", disabled, err)
	}
	if disabled, err := NoUpdateCheck(path); err != nil || !disabled {
		t.Fatalf("no_update_check perdu : %t, %v", disabled, err)
	}
	if key, err := ReadKey(path, "opencode"); err != nil || key != "ancienne" {
		t.Fatalf("clé existante : %q, %v", key, err)
	}
	for _, name := range []string{"no_color", "no_update_check"} {
		if err := SaveKey(path, name, "clé"); err == nil {
			t.Fatalf("%s accepté comme clé de fournisseur", name)
		}
	}
}

func TestInvalidSettingsShapeRejected(t *testing.T) {
	for _, invalid := range []string{
		``, `null`, `[]`, `{} {}`, `{"opencode":null}`, `{"opencode":42}`, `{"opencode":{}}`,
		`{"no_color":"true"}`, `{"no_color":null}`, `{"no_color":1}`, `{"no_color":{}}`,
		`{"no_update_check":"true"}`, `{"no_update_check":null}`, `{"no_update_check":1}`, `{"no_update_check":{}}`,
	} {
		path := filepath.Join(t.TempDir(), "settings.json")
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadKey(path, "opencode"); err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("%q accepté ou erreur sans chemin : %v", invalid, err)
		}
		if err := SaveKey(path, "opencode", "clé"); err == nil {
			t.Fatalf("%q écrasé", invalid)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != invalid {
			t.Fatalf("%q modifié : %q, %v", invalid, data, err)
		}
	}
}

func TestSettingsPathMustBeRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadKey(path, "opencode"); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("répertoire accepté : %v", err)
	}
	if err := SaveKey(path, "opencode", "clé"); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("répertoire écrasé : %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("répertoire remplacé : %v, %v", info, err)
	}
}
