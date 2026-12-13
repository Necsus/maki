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

type ollama struct{ api localAPI }

func (o ollama) CheckModel(ctx context.Context, model string) error {
	response, err := o.api.request(ctx, http.MethodPost, "/show", map[string]string{"model": model})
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

func (o ollama) Chat(ctx context.Context, model string, messages []agent.Message, out io.Writer) error {
	request := struct {
		Model    string          `json:"model"`
		Messages []agent.Message `json:"messages"`
		Stream   bool            `json:"stream"`
		Think    bool            `json:"think"`
	}{Model: model, Messages: messages, Stream: false, Think: false}
	response, err := o.api.request(ctx, http.MethodPost, "/chat", request)
	if err != nil {
		return fmt.Errorf("joindre Ollama : %w", err)
	}
	defer response.Body.Close()
	data, err := o.api.readBody(response)
	if err != nil {
		return fmt.Errorf("Ollama : %w", err)
	}

	var result struct {
		Message agent.Message `json:"message"`
		Done    bool          `json:"done"`
		Error   string        `json:"error"`
	}
	decodeErr := json.Unmarshal(data, &result)
	if result.Error != "" && decodeErr == nil {
		return fmt.Errorf("Ollama : %s", result.Error)
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Ollama : HTTP %d", response.StatusCode)
	}
	if decodeErr != nil {
		return fmt.Errorf("décoder la réponse Ollama : %w", decodeErr)
	}
	answer := strings.TrimSpace(result.Message.Content)
	if !result.Done || result.Message.Role != "assistant" || answer == "" {
		return errors.New("réponse Ollama vide ou incomplète")
	}
	_, err = io.WriteString(out, answer)
	return err
}
