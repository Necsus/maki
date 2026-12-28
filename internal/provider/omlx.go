package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

var omlxKeyPolicy = KeyPolicy{Mode: KeyOptional, Valid: regexp.MustCompile(`^[\x21-\x7e]+$`).MatchString}

type omlx struct{ api localAPI }

type omlxModel struct {
	ID string `json:"id"`
	// Une limite mal formée ne doit pas rendre le catalogue inutilisable.
	MaxModelLen json.RawMessage `json:"max_model_len"`
}

func (o omlx) models(ctx context.Context) ([]omlxModel, error) {
	response, err := o.request(ctx, http.MethodGet, "/v1/models", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := readBody(response)
	if err != nil {
		return nil, fmt.Errorf("oMLX: %w", err)
	}
	var catalog struct {
		Data []omlxModel `json:"data"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil || catalog.Data == nil {
		return nil, errors.New("invalid oMLX model list")
	}
	return catalog.Data, nil
}

func (o omlx) ListModels(ctx context.Context) ([]string, error) {
	models, err := o.models(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(models))
	for _, entry := range models {
		if entry.ID == "" {
			return nil, errors.New("missing model ID in oMLX catalog")
		}
		ids = append(ids, entry.ID)
	}
	return ids, nil
}

// Le moteur chargé peut avoir réduit la limite annoncée avant l’inférence.
func (o omlx) ContextWindow(ctx context.Context, model string) *int {
	models, err := o.models(ctx)
	if err != nil {
		return nil
	}
	var window *int
	for _, entry := range models {
		if entry.ID != model {
			continue
		}
		var limit int
		if window != nil || json.Unmarshal(entry.MaxModelLen, &limit) != nil || limit <= 0 {
			return nil
		}
		window = &limit
	}
	return window
}

func (omlx) KnownReasoningEfforts(string) ([]agent.ReasoningEffort, bool) { return nil, true }

func (o omlx) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	caps := agent.ModelCapabilities{Tools: agent.ToolsSupported, Local: true}
	ids, err := o.ListModels(ctx)
	if err != nil {
		return agent.ModelCapabilities{}, fmt.Errorf("could not verify model %q: %w", model, err)
	}
	if slices.Contains(ids, model) {
		return caps, nil
	}
	return agent.ModelCapabilities{}, fmt.Errorf("model %q not found in oMLX; check the IDs at %s/v1/models", model, o.api.baseURL)
}

func (o omlx) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	if prompt.HasToolData() || len(prompt.Tools) != 0 {
		o.api = o.api.withoutRedirect()
	}
	request := responses.NewRequest(model, prompt)
	store := false
	request.Store = &store
	response, err := o.request(ctx, http.MethodPost, "/v1/responses", request)
	if err != nil {
		return agent.Usage{}, err
	}
	defer response.Body.Close()
	usage, err := responses.ReadStream(ctx, response.Body, out, o.api.trace)
	if err != nil {
		return usage, fmt.Errorf("oMLX: %w", err)
	}
	return usage, nil
}

func (o omlx) request(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	response, err := o.api.request(ctx, method, path, payload)
	if err != nil {
		return nil, fmt.Errorf("connect to oMLX: %w", err)
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	defer response.Body.Close()
	if path == "/v1/responses" {
		if err := responses.ReadHTTPContextError(response); err != nil {
			return nil, fmt.Errorf("oMLX: %w", err)
		}
	}
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, rejectKey(fmt.Sprintf("oMLX: access denied (HTTP %d)", response.StatusCode))
	default:
		return nil, fmt.Errorf("oMLX: HTTP %d on %s", response.StatusCode, path)
	}
}
