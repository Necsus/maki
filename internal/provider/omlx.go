package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

type omlx struct{ api localAPI }

func (o omlx) ListModels(ctx context.Context) ([]string, error) {
	response, err := o.request(ctx, http.MethodGet, "/v1/models", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := readBody(response)
	if err != nil {
		return nil, fmt.Errorf("oMLX : %w", err)
	}
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil || catalog.Data == nil {
		return nil, errors.New("liste des modèles oMLX invalide")
	}
	ids := make([]string, 0, len(catalog.Data))
	for _, entry := range catalog.Data {
		if entry.ID == "" {
			return nil, errors.New("identifiant de modèle manquant dans le catalogue oMLX")
		}
		ids = append(ids, entry.ID)
	}
	return ids, nil
}

func (o omlx) CheckModel(ctx context.Context, model string) error {
	ids, err := o.ListModels(ctx)
	if err != nil {
		return fmt.Errorf("impossible de vérifier le modèle %q : %w", model, err)
	}
	if slices.Contains(ids, model) {
		return nil
	}
	return fmt.Errorf("modèle %q introuvable dans oMLX ; vérifier les identifiants dans %s/v1/models", model, o.api.baseURL)
}

func (o omlx) Chat(ctx context.Context, model string, messages []agent.Message, out io.Writer) (agent.Usage, error) {
	request := responses.NewRequest(model, messages)
	store := false
	request.Store = &store
	response, err := o.request(ctx, http.MethodPost, "/v1/responses", request)
	if err != nil {
		return agent.Usage{}, err
	}
	defer response.Body.Close()
	usage, err := responses.ReadStream(ctx, response.Body, out, o.api.trace)
	if err != nil {
		return agent.Usage{}, fmt.Errorf("oMLX : %w", err)
	}
	return usage, nil
}

func (o omlx) request(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	response, err := o.api.request(ctx, method, path, payload)
	if err != nil {
		return nil, fmt.Errorf("joindre oMLX : %w", err)
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	response.Body.Close()
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("oMLX : accès refusé (HTTP %d), vérifier OMLX_API_KEY", response.StatusCode)
	default:
		return nil, fmt.Errorf("oMLX : HTTP %d sur %s", response.StatusCode, path)
	}
}
