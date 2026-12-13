package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

type omlx struct{ api localAPI }

func (o omlx) CheckModel(ctx context.Context, model string) error {
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := o.query(ctx, http.MethodGet, "/models", nil, &catalog); err != nil {
		return fmt.Errorf("impossible de vérifier le modèle %q : %w", model, err)
	}
	if catalog.Data == nil {
		return errors.New("liste des modèles oMLX invalide : champ data absent ou nul")
	}
	for _, entry := range catalog.Data {
		if entry.ID == model {
			return nil
		}
	}
	return fmt.Errorf("modèle %q introuvable dans oMLX ; vérifier les identifiants dans %s/models", model, o.api.baseURL)
}

func (o omlx) Chat(ctx context.Context, model string, messages []agent.Message, out io.Writer) error {
	request := struct {
		Model    string          `json:"model"`
		Messages []agent.Message `json:"messages"`
		Stream   bool            `json:"stream"`
	}{Model: model, Messages: messages, Stream: false}
	var result struct {
		Choices []struct {
			Message      agent.Message `json:"message"`
			FinishReason string        `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := o.query(ctx, http.MethodPost, "/chat/completions", request, &result); err != nil {
		return err
	}
	if len(result.Choices) == 0 {
		return errors.New("réponse oMLX sans résultat")
	}
	choice := result.Choices[0]
	if choice.FinishReason != "stop" {
		return fmt.Errorf("réponse oMLX incomplète (finish_reason : %q)", choice.FinishReason)
	}
	answer := strings.TrimSpace(choice.Message.Content)
	if choice.Message.Role != "assistant" || answer == "" {
		return errors.New("réponse oMLX vide ou invalide")
	}
	_, err := io.WriteString(out, answer)
	return err
}

func (o omlx) query(ctx context.Context, method, path string, payload, result any) error {
	response, err := o.api.request(ctx, method, path, payload)
	if err != nil {
		return fmt.Errorf("joindre oMLX : %w", err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("oMLX : accès refusé (HTTP %d), vérifier OMLX_API_KEY", response.StatusCode)
	default:
		return fmt.Errorf("oMLX : HTTP %d", response.StatusCode)
	}
	data, err := o.api.readBody(response)
	if err != nil {
		return fmt.Errorf("oMLX : %w", err)
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("décoder la réponse oMLX : %w", err)
	}
	return nil
}
