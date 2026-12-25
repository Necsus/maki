package acp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// RequiredTierID is the Google AI Pro tier advertised by agy acp in _meta.antigravity.tier.id.
	RequiredTierID = "g1-pro-tier"
	// RequiredModeID is the interactive review mode enforced for Antigravity ACP sessions.
	RequiredModeID = "default"
)

// ErrBlockedPolicy indicates that local configuration or session metadata does
// not satisfy Maki's billing or permission safeguards for Antigravity.
var ErrBlockedPolicy = errors.New("antigravity policy check failed")

type settingsFile struct {
	ModelProvider           string              `json:"modelProvider"`
	UseG1Credits            bool                `json:"useG1Credits"`
	ToolPermission          string              `json:"toolPermission"`
	AllowNonWorkspaceAccess bool                `json:"allowNonWorkspaceAccess"`
	GCP                     *gcpSettings        `json:"gcp"`
	Permissions             *permissionSettings `json:"permissions"`
}

type gcpSettings struct {
	Project string `json:"project"`
}

type permissionSettings struct {
	Allow []string `json:"allow"`
}

// DefaultSettingsPath returns ~/.gemini/antigravity-cli/settings.json.
func DefaultSettingsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("%w: could not locate the Antigravity settings directory", ErrBlockedPolicy)
	}
	return filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"), nil
}

// CheckSettings validates Antigravity CLI settings before launching agy acp.
// A missing settings file is allowed because CLI defaults keep API keys,
// AI credit overages, GCP projects, and permissive rules disabled.
func CheckSettings(path string) error {
	if path == "" {
		var err error
		path, err = DefaultSettingsPath()
		if err != nil {
			return err
		}
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: Antigravity settings file could not be read; cannot verify plan and permission safeguards", ErrBlockedPolicy)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return fmt.Errorf("%w: Antigravity settings file is empty or invalid; cannot verify plan and permission safeguards", ErrBlockedPolicy)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return fmt.Errorf("%w: Antigravity settings file is invalid JSON; cannot verify plan and permission safeguards", ErrBlockedPolicy)
	}
	var cfg settingsFile
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("%w: Antigravity settings file has unsupported field types; cannot verify plan and permission safeguards", ErrBlockedPolicy)
	}
	if strings.TrimSpace(cfg.ModelProvider) != "" {
		return fmt.Errorf("%w: Antigravity is configured with a non-account modelProvider (API key billing is blocked)", ErrBlockedPolicy)
	}
	if cfg.UseG1Credits {
		return fmt.Errorf("%w: Antigravity has AI credit overages enabled (useG1Credits: true); disable it before using Antigravity from Maki", ErrBlockedPolicy)
	}
	if cfg.GCP != nil && strings.TrimSpace(cfg.GCP.Project) != "" {
		return fmt.Errorf("%w: Antigravity has a Google Cloud project configured (gcp.project); clear it to stay on the Google AI Pro plan", ErrBlockedPolicy)
	}
	if strings.EqualFold(strings.TrimSpace(cfg.ToolPermission), "always-proceed") {
		return fmt.Errorf("%w: Antigravity has toolPermission set to always-proceed, which bypasses permission prompts", ErrBlockedPolicy)
	}
	if cfg.AllowNonWorkspaceAccess {
		return fmt.Errorf("%w: Antigravity has allowNonWorkspaceAccess enabled; disable it before using Antigravity from Maki", ErrBlockedPolicy)
	}
	if cfg.Permissions != nil && len(cfg.Permissions.Allow) > 0 {
		return fmt.Errorf("%w: Antigravity defines permissions.allow rules that bypass ACP approval prompts; remove them before continuing", ErrBlockedPolicy)
	}
	return nil
}

var blockedEnvKeys = map[string]struct{}{
	"GEMINI_API_KEY":             {},
	"GOOGLE_API_KEY":             {},
	"GOOGLE_GEMINI_BASE_URL":     {},
	"AGY_ADC_AUTH":               {},
	"GOOGLE_CLOUD_PROJECT":       {},
	"GOOGLE_CLOUD_QUOTA_PROJECT": {},
	"GOOGLE_CLOUD_LOCATION":      {},
	"GOOGLE_GENAI_USE_VERTEXAI":  {},
	"GOOGLE_GENAI_USE_ENTERPRISE": {},
}

// SanitizedEnv removes environment variables that could divert Antigravity
// from the Google AI Pro subscription toward an API key or billed GCP project.
func SanitizedEnv(base []string) []string {
	out := make([]string, 0, len(base))
	for _, entry := range base {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if _, blocked := blockedEnvKeys[strings.ToUpper(key)]; blocked {
			continue
		}
		out = append(out, entry)
	}
	return out
}
