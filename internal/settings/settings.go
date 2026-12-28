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
	keys, err := read(path)
	if err != nil {
		return "", err
	}
	return keys[providerName], nil
}

// SaveKey atomically replaces the file with the provider entry updated, preserving other entries.
// An existing malformed or unreadable file is never overwritten.
func SaveKey(path, providerName, key string) error {
	if path == "" {
		return errors.New("configuration directory unavailable")
	}
	keys, err := read(path)
	if err != nil {
		return err
	}
	keys[providerName] = key
	data, err := json.Marshal(keys)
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

func read(path string) (map[string]string, error) {
	if path == "" {
		return nil, errors.New("configuration directory unavailable")
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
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
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return nil, fmt.Errorf("%s: invalid settings file", path)
	}
	keys := make(map[string]string, len(raw))
	for name, value := range raw {
		var key string
		if len(value) == 0 || value[0] != '"' || json.Unmarshal(value, &key) != nil {
			return nil, fmt.Errorf("%s: invalid settings file", path)
		}
		keys[name] = key
	}
	return keys, nil
}
