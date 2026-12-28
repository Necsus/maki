package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/settings"
)

func actionKeyPolicy(actions ProviderActions, name string) provider.KeyPolicy {
	if actions.KeyPolicy == nil {
		return provider.KeyPolicy{Mode: provider.KeyNone}
	}
	return actions.KeyPolicy(name)
}

func (m *tui) keyPolicy(name string) provider.KeyPolicy {
	return actionKeyPolicy(m.actions, name)
}

// ReadStoredKey returns the archived key for name, or "" when the file or entry is absent.
func ReadStoredKey(name string) (string, error) {
	return settings.ReadKey(settings.File(), name)
}

func MissingKeyError(name string) error {
	path := settings.File()
	if path == "" {
		return fmt.Errorf("%s: configuration directory unavailable", KeyLabel(name))
	}
	return fmt.Errorf("%s: API key missing; add it in %s", KeyLabel(name), path)
}

func InvalidStoredKeyError(name string) error {
	path := settings.File()
	if path == "" {
		return fmt.Errorf("%s: configuration directory unavailable", KeyLabel(name))
	}
	return fmt.Errorf("%s: invalid API key format in %s", KeyLabel(name), path)
}

// ResolveKey returns the key to use for a non-interactive launch, or an error naming the settings file.
func ResolveKey(name string, policy provider.KeyPolicy) (string, error) {
	if policy.Mode == provider.KeyNone {
		return "", nil
	}
	key, err := ReadStoredKey(name)
	if err != nil {
		return "", err
	}
	if key == "" {
		if policy.Mode == provider.KeyRequired {
			return "", MissingKeyError(name)
		}
		return "", nil
	}
	if !policy.Validate(key) {
		if policy.Mode == provider.KeyRequired {
			return "", InvalidStoredKeyError(name)
		}
		return "", nil
	}
	return key, nil
}

func KeyLabel(name string) string {
	return (SessionInfo{Provider: name}).providerLabel()
}

func settingsDisplayPath() string {
	path := settings.File()
	if path == "" {
		return "configuration directory unavailable"
	}
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
			return filepath.Join("~", rel)
		}
	}
	return path
}

func withoutKey(text, key string) string {
	if key == "" {
		return text
	}
	return strings.ReplaceAll(text, key, "[redacted]")
}

type redactedError struct {
	err  error
	text string
}

func (e redactedError) Error() string { return e.text }
func (e redactedError) Unwrap() error { return e.err }

// RedactError masks key in an error message while preserving error wrapping.
func RedactError(err error, key string) error {
	if err == nil || key == "" || !strings.Contains(err.Error(), key) {
		return err
	}
	return redactedError{err: err, text: withoutKey(err.Error(), key)}
}

func saveStoredKey(name, key string) error {
	path := settings.File()
	if path == "" {
		return errors.New("configuration directory unavailable")
	}
	return settings.SaveKey(path, name, key)
}
