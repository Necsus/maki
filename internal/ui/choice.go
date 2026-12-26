package ui

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

// Le profil et le reste de la session ne font jamais partie du fichier.
// Reasoning est la préférence d’effort pour ce couple fournisseur/modèle ;
// son absence signifie le réglage par défaut du fournisseur.
type modelChoice struct {
	Provider  string                `json:"provider"`
	Model     string                `json:"model"`
	Reasoning agent.ReasoningEffort `json:"reasoning,omitempty"`
}

func makiDir() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, ".maki")
}

func (m *tui) useChoiceFile() {
	dir := makiDir()
	if dir == "" {
		m.saveChoice = func(modelChoice) error { return errors.New("configuration directory unavailable") }
		return
	}
	path := filepath.Join(dir, "state.json")
	m.saveChoice = func(c modelChoice) error { return c.save(path) }
	if m.agent == nil {
		m.lastChoice = readChoice(path)
	}
}

const maxChoiceBytes = 64 << 10

func readChoice(path string) modelChoice {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxChoiceBytes {
		return modelChoice{}
	}
	file, err := os.Open(path)
	if err != nil {
		return modelChoice{}
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxChoiceBytes+1))
	var choice modelChoice
	if err != nil || len(data) > maxChoiceBytes || json.Unmarshal(data, &choice) != nil ||
		!slices.Contains(providerChoices, choice.Provider) || strings.TrimSpace(choice.Model) == "" {
		return modelChoice{}
	}
	// Un niveau inconnu invalide le champ, pas le choix du modèle.
	if level, ok := agent.ParseReasoningEffort(string(choice.Reasoning)); ok {
		choice.Reasoning = level
	} else {
		choice.Reasoning = agent.ReasoningDefault
	}
	return choice
}

func (c modelChoice) save(path string) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if len(data) > maxChoiceBytes {
		return errors.New("saved selection too large")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Même répertoire pour remplacer le fichier sans jamais le tronquer en place.
	file, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	err = errors.Join(err, file.Close())
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	return nil
}
