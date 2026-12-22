package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

var openCodeModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*$`)

type openCodePrice struct {
	Price *float64 `json:"price"`
}

type openCodeModel struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Modalities struct {
		Input  []string `json:"input"`
		Output []string `json:"output"`
	} `json:"modalities"`
	Cost struct {
		Text struct {
			Input  openCodePrice `json:"input"`
			Output openCodePrice `json:"output"`
		} `json:"text"`
	} `json:"cost"`
	Limit json.RawMessage `json:"limit"`
}

func (m openCodeModel) paidTextChat() bool {
	in, out := m.Cost.Text.Input.Price, m.Cost.Text.Output.Price
	return m.Type == "chat" && slices.Contains(m.Modalities.Input, "text") && slices.Contains(m.Modalities.Output, "text") &&
		in != nil && out != nil && *in >= 0 && *out >= 0 && (*in > 0 || *out > 0)
}

func (m openCodeModel) window() int {
	var limit struct {
		Context int `json:"context"`
	}
	if len(m.Limit) == 0 || json.Unmarshal(m.Limit, &limit) != nil || limit.Context < 0 {
		return 0
	}
	return limit.Context
}

// Les valeurs sont les fenêtres déclarées, ou zéro si elles sont inconnues.
func (p openCode) models(ctx context.Context) (map[string]int, error) {
	response, err := p.request(ctx, http.MethodGet, openCodeModels, nil, "")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := readBody(response)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("OpenCode : impossible de lire le catalogue dans la limite de 1 Mio")
	}
	var catalog struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil || catalog.Data == nil {
		return nil, errors.New("OpenCode : catalogue invalide")
	}
	models := make(map[string]int)
	for _, raw := range catalog.Data {
		var entry openCodeModel
		err := json.Unmarshal(raw, &entry)
		if !openCodeModelID.MatchString(entry.ID) || strings.Contains(entry.ID, p.key) {
			continue
		}
		if _, duplicate := models[entry.ID]; duplicate || err != nil || !entry.paidTextChat() {
			models[entry.ID] = -1 // Entrée ambiguë, même si une autre du même ID est valide.
			continue
		}
		models[entry.ID] = entry.window()
	}
	maps.DeleteFunc(models, func(_ string, window int) bool { return window < 0 })
	if len(models) == 0 {
		return nil, errors.New("OpenCode : catalogue inexploitable, aucun modèle de conversation texte payant vérifiable")
	}
	return models, nil
}

func (p openCode) ListModels(ctx context.Context) ([]string, error) {
	models, err := p.models(ctx)
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(models)), nil
}

func (p openCode) CheckModel(ctx context.Context, model string) error {
	_, err := p.CheckModelWithWindow(ctx, model)
	return err
}

func (p openCode) CheckModelWithWindow(ctx context.Context, model string) (int, error) {
	if strings.Contains(model, p.key) {
		return 0, errors.New("OpenCode : ne passez pas la clé de la Console dans -model")
	}
	models, err := p.models(ctx)
	if err != nil {
		return 0, err
	}
	if window, ok := models[model]; ok {
		return window, nil
	}
	return 0, fmt.Errorf("OpenCode : %w : %q ; utilisez -provider opencode -model '?'", agent.ErrModelUnavailable, model)
}
