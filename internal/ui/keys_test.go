package ui

import (
	"os"
	"testing"

	"github.com/necsus/maki/internal/settings"
)

func storeTestKey(t *testing.T, providerName, key string) {
	t.Helper()
	path := settings.File()
	if path == "" {
		t.Fatal("répertoire de configuration temporaire attendu")
	}
	if err := settings.SaveKey(path, providerName, key); err != nil {
		t.Fatalf("enregistrement de la clé de test : %v", err)
	}
}

func removeTestSettings(t *testing.T) {
	t.Helper()
	path := settings.File()
	if path == "" {
		t.Fatal("répertoire de configuration temporaire attendu")
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatalf("suppression des réglages de test : %v", err)
	}
}

func readTestSettings(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(settings.File())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
