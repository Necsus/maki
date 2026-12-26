package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

type ollama struct{ api localAPI }

func (o ollama) ListModels(ctx context.Context) ([]string, error) {
	response, err := o.api.request(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, fmt.Errorf("connect to Ollama: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ollama: HTTP %d on /api/tags", response.StatusCode)
	}
	body, err := readBody(response)
	if err != nil {
		return nil, fmt.Errorf("Ollama: %w", err)
	}
	var catalog struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &catalog); err != nil || catalog.Models == nil {
		return nil, errors.New("invalid Ollama model list")
	}
	names := make([]string, 0, len(catalog.Models))
	for _, model := range catalog.Models {
		if model.Name == "" {
			return nil, errors.New("missing model ID in Ollama catalog")
		}
		names = append(names, model.Name)
	}
	return names, nil
}

func (o ollama) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	var caps agent.ModelCapabilities
	response, err := o.api.request(ctx, http.MethodPost, "/api/show", map[string]string{"model": model})
	if err != nil {
		return caps, fmt.Errorf("could not verify model %q (is Ollama running?): %w", model, err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		body, err := readBody(response)
		// Les serveurs sans métadonnées exploitables restent utilisables en texte.
		var details struct {
			Capabilities []string        `json:"capabilities"`
			ModelInfo    json.RawMessage `json:"model_info"`
			RemoteModel  string          `json:"remote_model"`
			RemoteHost   string          `json:"remote_host"`
			Thinking     *struct {
				Values []json.RawMessage `json:"values"`
			} `json:"thinking"`
		}
		if err == nil && json.Unmarshal(body, &details) == nil {
			name := strings.TrimSuffix(model, ":latest")
			caps.Local = (len(details.Capabilities) != 0 || len(details.ModelInfo) != 0 && string(details.ModelInfo) != "null") &&
				details.RemoteModel == "" && details.RemoteHost == "" &&
				!strings.HasSuffix(name, "-cloud") && !strings.HasSuffix(name, ":cloud")
			switch {
			case slices.Contains(details.Capabilities, "tools"):
				caps.Tools = agent.ToolsSupported
			case details.Capabilities != nil:
				caps.Tools = agent.ToolsUnsupported
			}
			if slices.Contains(details.Capabilities, "thinking") && details.Thinking != nil {
				caps.ReasoningEfforts = parseOllamaThinking(details.Thinking.Values)
			}
		}
		return caps, ctx.Err()
	case http.StatusNotFound:
		return caps, fmt.Errorf("model %q not found in Ollama; run `ollama list` to see installed models", model)
	default:
		return caps, fmt.Errorf("could not verify model %q: Ollama returned HTTP %d", model, response.StatusCode)
	}
}

// /api/show décrit le modèle, /api/ps donne la fenêtre réellement chargée.
func (o ollama) ContextWindow(ctx context.Context, model string) *int {
	response, err := o.api.request(ctx, http.MethodGet, "/api/ps", nil)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	body, err := readBody(response)
	if err != nil {
		return nil
	}
	var running struct {
		Models []struct {
			Name          string `json:"name"`
			Model         string `json:"model"`
			ContextLength int    `json:"context_length"`
		} `json:"models"`
	}
	if json.Unmarshal(body, &running) != nil {
		return nil
	}
	var window *int
	for _, entry := range running.Models {
		name := entry.Name
		if name == "" {
			name = entry.Model
		}
		if strings.TrimSuffix(name, ":latest") != strings.TrimSuffix(model, ":latest") {
			continue
		}
		if window != nil || entry.ContextLength <= 0 {
			return nil
		}
		window = &entry.ContextLength
	}
	return window
}

func (ollama) CheckModelOnPick() bool { return true }

func parseOllamaThinking(rawValues []json.RawMessage) []agent.ReasoningEffort {
	levels := make([]agent.ReasoningEffort, 0, len(rawValues))
	for _, raw := range rawValues {
		var flag bool
		if json.Unmarshal(raw, &flag) == nil {
			if flag {
				levels = append(levels, agent.ReasoningOn)
			} else {
				levels = append(levels, agent.ReasoningOff)
			}
			continue
		}
		var name string
		if json.Unmarshal(raw, &name) == nil {
			if level, ok := agent.ParseReasoningEffort(name); ok && level.IsEffortLevel() {
				levels = append(levels, level)
			}
		}
	}
	return agent.NormalizeReasoningEfforts(levels)
}

func ollamaThink(effort agent.ReasoningEffort) any {
	switch effort {
	case agent.ReasoningDefault:
		return nil
	case agent.ReasoningOff:
		return false
	case agent.ReasoningOn:
		return true
	default:
		if effort.IsEffortLevel() {
			return string(effort)
		}
		return nil
	}
}

func (o ollama) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	api := o.api
	if prompt.HasToolData() || len(prompt.Tools) != 0 {
		api = api.withoutRedirect()
	}
	request := responses.NewRequest(model, prompt)
	request.Think = ollamaThink(prompt.Reasoning)
	response, err := api.request(ctx, http.MethodPost, "/v1/responses", request)
	if err != nil {
		return agent.Usage{}, fmt.Errorf("connect to Ollama: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if err := responses.ReadHTTPContextError(response); err != nil {
			return agent.Usage{}, fmt.Errorf("Ollama: %w", err)
		}
		return agent.Usage{}, fmt.Errorf("Ollama: HTTP %d on /v1/responses", response.StatusCode)
	}
	usage, err := responses.ReadStream(ctx, response.Body, out, o.api.trace)
	if err != nil {
		return usage, fmt.Errorf("Ollama: %w", err)
	}
	return usage, nil
}
