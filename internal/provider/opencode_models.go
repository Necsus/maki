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
	"time"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/pricing"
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
	Limit        json.RawMessage `json:"limit"`
	Capabilities json.RawMessage `json:"capabilities"`
	Cost         json.RawMessage `json:"cost"`
}

func (m openCodeModel) textChat() bool {
	return m.Type == "chat" && slices.Contains(m.Modalities.Input, "text") && slices.Contains(m.Modalities.Output, "text")
}

func (p *openCode) decodeModel(raw json.RawMessage) (openCodeModel, bool) {
	var entry openCodeModel
	if err := json.Unmarshal(raw, &entry); err != nil {
		return entry, false
	}
	if p.goPlan {
		return entry, true
	}
	var cost struct {
		Text struct {
			Input  openCodePrice `json:"input"`
			Output openCodePrice `json:"output"`
		} `json:"text"`
	}
	err := json.Unmarshal(entry.Cost, &cost)
	in, out := cost.Text.Input.Price, cost.Text.Output.Price
	return entry, err == nil && in != nil && out != nil && *in >= 0 && *out >= 0 && (*in > 0 || *out > 0)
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

func (m openCodeModel) capabilities() agent.ModelCapabilities {
	caps := agent.ModelCapabilities{StaticWindow: m.window()}
	var raw struct {
		Tools struct {
			Supported *bool `json:"supported"`
		} `json:"tools"`
		Reasoning struct {
			Supported *bool    `json:"supported"`
			Effort    []string `json:"effort"`
		} `json:"reasoning"`
	}
	if len(m.Capabilities) != 0 && json.Unmarshal(m.Capabilities, &raw) == nil {
		if raw.Tools.Supported != nil {
			if *raw.Tools.Supported {
				caps.Tools = agent.ToolsSupported
			} else {
				caps.Tools = agent.ToolsUnsupported
			}
		}
		if raw.Reasoning.Supported != nil && *raw.Reasoning.Supported {
			levels := make([]agent.ReasoningEffort, 0, len(raw.Reasoning.Effort))
			for _, name := range raw.Reasoning.Effort {
				if level, ok := agent.ParseReasoningEffort(name); ok && level.IsEffortLevel() {
					levels = append(levels, level)
				}
			}
			caps.ReasoningEfforts = agent.NormalizeReasoningEfforts(levels)
		}
	}
	return caps
}

func (p *openCode) models(ctx context.Context) (map[string]agent.ModelCapabilities, error) {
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
		return nil, fmt.Errorf("%s: could not read the catalog within the 1 MiB limit", p.label())
	}
	var catalog struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil || catalog.Data == nil {
		return nil, fmt.Errorf("%s: invalid catalog", p.label())
	}
	date := time.Now().UTC().Format(time.DateOnly)
	models := make(map[string]agent.ModelCapabilities)
	ambiguous := make(map[string]bool)
	for _, raw := range catalog.Data {
		entry, valid := p.decodeModel(raw)
		if !openCodeModelID.MatchString(entry.ID) || strings.Contains(entry.ID, p.key) {
			continue
		}
		if _, duplicate := models[entry.ID]; duplicate || ambiguous[entry.ID] || !valid || !entry.textChat() {
			delete(models, entry.ID)
			ambiguous[entry.ID] = true // Entrée ambiguë, même si une autre du même ID est valide.
			continue
		}
		caps := entry.capabilities()
		if !p.goPlan {
			caps.Tariff = pricing.Decode(entry.Cost, openCodeOrigin+"/inference"+openCodeModels, date, "", false)
		}
		models[entry.ID] = caps
	}
	if len(models) == 0 {
		if p.goPlan {
			return nil, fmt.Errorf("OpenCode Go: no verifiable text chat model in the catalog")
		}
		return nil, fmt.Errorf("OpenCode: no verifiable paid text chat model in the catalog")
	}
	p.mu.Lock()
	p.catalog = maps.Clone(models)
	p.mu.Unlock()
	return models, nil
}

func (p *openCode) KnownReasoningEfforts(model string) ([]agent.ReasoningEffort, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	caps, ok := p.catalog[model]
	if !ok {
		return nil, false
	}
	return slices.Clone(caps.ReasoningEfforts), true
}

func (p *openCode) ListModels(ctx context.Context) ([]string, error) {
	models, err := p.models(ctx)
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(models)), nil
}

func (p *openCode) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	if strings.Contains(model, p.key) {
		return agent.ModelCapabilities{}, fmt.Errorf("%s: do not pass the Console key in -model", p.label())
	}
	models, err := p.models(ctx)
	if err != nil {
		return agent.ModelCapabilities{}, err
	}
	if caps, ok := models[model]; ok {
		return caps, nil
	}
	name := "opencode"
	if p.goPlan {
		name = "opencode-go"
	}
	return agent.ModelCapabilities{}, fmt.Errorf("%s: %w: %q; use -provider %s -model '?'", p.label(), agent.ErrModelUnavailable, model, name)
}
