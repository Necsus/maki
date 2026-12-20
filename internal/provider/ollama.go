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
		return nil, fmt.Errorf("joindre Ollama : %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Ollama : HTTP %d sur /api/tags", response.StatusCode)
	}
	body, err := readBody(response)
	if err != nil {
		return nil, fmt.Errorf("Ollama : %w", err)
	}
	var catalog struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &catalog); err != nil || catalog.Models == nil {
		return nil, errors.New("liste des modèles Ollama invalide")
	}
	names := make([]string, 0, len(catalog.Models))
	for _, model := range catalog.Models {
		if model.Name == "" {
			return nil, errors.New("identifiant de modèle manquant dans le catalogue Ollama")
		}
		names = append(names, model.Name)
	}
	return names, nil
}

func (o ollama) CheckModel(ctx context.Context, model string) error {
	_, err := o.CheckModelWithRead(ctx, model)
	return err
}

func (o ollama) CheckModelWithRead(ctx context.Context, model string) (bool, error) {
	response, err := o.api.request(ctx, http.MethodPost, "/api/show", map[string]string{"model": model})
	if err != nil {
		return false, fmt.Errorf("impossible de vérifier le modèle %q (Ollama est-il démarré ?) : %w", model, err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		body, err := readBody(response)
		// Les serveurs sans métadonnées exploitables restent utilisables en texte.
		var details struct {
			Capabilities []string `json:"capabilities"`
			RemoteHost   string   `json:"remote_host"`
			RemoteModel  string   `json:"remote_model"`
		}
		read := o.api.trace == nil && err == nil && json.Unmarshal(body, &details) == nil &&
			details.RemoteHost == "" && details.RemoteModel == "" && slices.Contains(details.Capabilities, "tools")
		return read, ctx.Err()
	case http.StatusNotFound:
		return false, fmt.Errorf("modèle %q introuvable dans Ollama ; voir les modèles installés avec `ollama list`", model)
	default:
		return false, fmt.Errorf("impossible de vérifier le modèle %q : Ollama a répondu HTTP %d", model, response.StatusCode)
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

func (o ollama) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	request := responses.NewRequest(model, prompt)
	think := false
	request.Think = &think
	api := o.api
	hasRead := prompt.HasReadResult()
	if api.trace != nil && (hasRead || prompt.ReadTool != "") {
		return agent.Usage{}, errors.New("Ollama : outil read indisponible en mode debug")
	}
	if hasRead || prompt.ReadTool != "" {
		// Garder le même destinataire et ne jamais suivre un 307/308 avec un extrait.
		client := *api.client
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		api.client = &client
	}
	response, err := api.request(ctx, http.MethodPost, "/v1/responses", request)
	if err != nil {
		return agent.Usage{}, fmt.Errorf("joindre Ollama : %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return agent.Usage{}, fmt.Errorf("Ollama : HTTP %d sur /v1/responses", response.StatusCode)
	}
	usage, err := responses.ReadStream(ctx, response.Body, out, o.api.trace)
	if err != nil {
		return agent.Usage{}, fmt.Errorf("Ollama : %w", err)
	}
	return usage, nil
}
