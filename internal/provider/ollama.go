package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

type ollama struct{ api localAPI }

func (o ollama) CheckModel(ctx context.Context, model string) error {
	response, err := o.api.request(ctx, http.MethodPost, "/api/show", map[string]string{"model": model})
	if err != nil {
		return fmt.Errorf("impossible de vérifier le modèle %q (Ollama est-il démarré ?) : %w", model, err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return fmt.Errorf("modèle %q introuvable dans Ollama ; voir les modèles installés avec `ollama list`", model)
	default:
		return fmt.Errorf("impossible de vérifier le modèle %q : Ollama a répondu HTTP %d", model, response.StatusCode)
	}
}

func (o ollama) Chat(ctx context.Context, model string, messages []agent.Message, out io.Writer) (agent.Usage, error) {
	request := responses.NewRequest(model, messages)
	think := false
	request.Think = &think
	response, err := o.api.request(ctx, http.MethodPost, "/v1/responses", request)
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
