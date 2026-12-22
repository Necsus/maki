package provider

import (
	"context"
	"encoding/json"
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
	Limit json.RawMessage `json:"limit"`
}

func (m openCodeModel) textChat() bool {
	return m.Type == "chat" && slices.Contains(m.Modalities.Input, "text") && slices.Contains(m.Modalities.Output, "text")
}

func (p openCode) decodeModel(raw json.RawMessage) (openCodeModel, bool) {
	if p.goPlan {
		var entry openCodeModel
		err := json.Unmarshal(raw, &entry)
		return entry, err == nil
	}
	var entry struct {
		openCodeModel
		Cost struct {
			Text struct {
				Input  openCodePrice `json:"input"`
				Output openCodePrice `json:"output"`
			} `json:"text"`
		} `json:"cost"`
	}
	err := json.Unmarshal(raw, &entry)
	in, out := entry.Cost.Text.Input.Price, entry.Cost.Text.Output.Price
	return entry.openCodeModel, err == nil && in != nil && out != nil && *in >= 0 && *out >= 0 && (*in > 0 || *out > 0)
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
		return nil, fmt.Errorf("%s : impossible de lire le catalogue dans la limite de 1 Mio", p.label())
	}
	var catalog struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil || catalog.Data == nil {
		return nil, fmt.Errorf("%s : catalogue invalide", p.label())
	}
	models := make(map[string]int)
	for _, raw := range catalog.Data {
		entry, valid := p.decodeModel(raw)
		if !openCodeModelID.MatchString(entry.ID) || strings.Contains(entry.ID, p.key) {
			continue
		}
		if _, duplicate := models[entry.ID]; duplicate || !valid || !entry.textChat() {
			models[entry.ID] = -1 // Entrée ambiguë, même si une autre du même ID est valide.
			continue
		}
		models[entry.ID] = entry.window()
	}
	maps.DeleteFunc(models, func(_ string, window int) bool { return window < 0 })
	if len(models) == 0 {
		if p.goPlan {
			return nil, fmt.Errorf("OpenCode Go : catalogue inexploitable, aucun modèle de conversation texte vérifiable")
		}
		return nil, fmt.Errorf("OpenCode : catalogue inexploitable, aucun modèle de conversation texte payant vérifiable")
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
		return 0, fmt.Errorf("%s : ne passez pas la clé de la Console dans -model", p.label())
	}
	models, err := p.models(ctx)
	if err != nil {
		return 0, err
	}
	if window, ok := models[model]; ok {
		return window, nil
	}
	name := "opencode"
	if p.goPlan {
		name = "opencode-go"
	}
	return 0, fmt.Errorf("%s : %w : %q ; utilisez -provider %s -model '?'", p.label(), agent.ErrModelUnavailable, model, name)
}
