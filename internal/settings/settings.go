package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const maxSettingsBytes = 64 << 10

const (
	noColorKey       = "no_color"
	noUpdateCheckKey = "no_update_check"
)

func isBoolSetting(name string) bool {
	return name == noColorKey || name == noUpdateCheckKey
}

// Dir returns Maki's configuration directory, shared with state.json and AGENTS.md.
func Dir() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, ".maki")
}

// File returns the path of the settings file, or "" when the directory is unavailable.
func File() string {
	dir := Dir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "settings.json")
}

// ReadKey returns the stored key for provider, or "" when the file or entry is absent.
// A missing file means no key; unreadable or malformed files return an error naming the path.
func ReadKey(path, providerName string) (string, error) {
	entries, err := read(path)
	if err != nil {
		return "", err
	}
	value, ok := entries[providerName]
	if !ok {
		return "", nil
	}
	var key string
	if err := json.Unmarshal(value, &key); err != nil {
		return "", fmt.Errorf("%s: invalid settings file", path)
	}
	return key, nil
}

// ReadKeys returns the string entries of the settings file, excluding boolean settings.
func ReadKeys(path string) (map[string]string, error) {
	entries, err := read(path)
	if err != nil {
		return nil, err
	}
	keys := make(map[string]string, len(entries))
	for name, value := range entries {
		if isBoolSetting(name) {
			continue
		}
		var key string
		if err := json.Unmarshal(value, &key); err != nil {
			return nil, fmt.Errorf("%s: invalid settings file", path)
		}
		keys[name] = key
	}
	return keys, nil
}

// NoColor reports whether the settings file disables colors.
// A missing file or entry means colors stay enabled.
func NoColor(path string) (bool, error) {
	return readBool(path, noColorKey)
}

// NoUpdateCheck reports whether the settings file disables automatic update checks.
// A missing file or entry means automatic checks stay enabled.
func NoUpdateCheck(path string) (bool, error) {
	return readBool(path, noUpdateCheckKey)
}

func readBool(path, key string) (bool, error) {
	entries, err := read(path)
	if err != nil {
		return false, err
	}
	value, ok := entries[key]
	if !ok {
		return false, nil
	}
	var enabled bool
	if err := json.Unmarshal(value, &enabled); err != nil {
		return false, fmt.Errorf("%s: invalid settings file", path)
	}
	return enabled, nil
}

// SaveKey atomically replaces the file with the provider entry updated, preserving other entries.
// An existing malformed or unreadable file is never overwritten.
func SaveKey(path, providerName, key string) error {
	if path == "" {
		return errors.New("configuration directory unavailable")
	}
	if isBoolSetting(providerName) {
		return fmt.Errorf("%s: %s is not a provider key", path, providerName)
	}
	entries, err := read(path)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(key)
	if err != nil {
		return err
	}
	entries[providerName] = encoded
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if len(data) > maxSettingsBytes {
		return errors.New("saved settings too large")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "settings-*.tmp")
	if err != nil {
		return err
	}
	tmp := file.Name()
	_, writeErr := file.Write(data)
	chmodErr := file.Chmod(0600)
	closeErr := file.Close()
	err = errors.Join(writeErr, chmodErr, closeErr)
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}

func read(path string) (map[string]json.RawMessage, error) {
	if path == "" {
		return nil, errors.New("configuration directory unavailable")
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSettingsBytes {
		return nil, fmt.Errorf("%s: invalid settings file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%s: unreadable settings file", path)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSettingsBytes+1))
	if err != nil || len(data) > maxSettingsBytes {
		return nil, fmt.Errorf("%s: invalid settings file", path)
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil || entries == nil {
		return nil, fmt.Errorf("%s: invalid settings file", path)
	}
	for name, value := range entries {
		if len(value) == 0 {
			return nil, fmt.Errorf("%s: invalid settings file", path)
		}
		if isBoolSetting(name) {
			var enabled bool
			if value[0] != 't' && value[0] != 'f' || json.Unmarshal(value, &enabled) != nil {
				return nil, fmt.Errorf("%s: invalid settings file", path)
			}
			continue
		}
		var key string
		if value[0] != '"' || json.Unmarshal(value, &key) != nil {
			return nil, fmt.Errorf("%s: invalid settings file", path)
		}
	}
	return entries, nil
}
