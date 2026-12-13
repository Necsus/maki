package agent

import (
	"context"
	"io"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Provider reçoit les messages d’un tour en lecture seule, sans les conserver.
type Provider interface {
	CheckModel(ctx context.Context, model string) error
	// Chat écrit les fragments dans l’ordre. Une erreur peut suivre un texte partiel.
	Chat(ctx context.Context, model string, messages []Message, out io.Writer) error
}

type Agent struct {
	provider Provider
	model    string
}

func New(ctx context.Context, provider Provider, model string) (*Agent, error) {
	if err := provider.CheckModel(ctx, model); err != nil {
		return nil, err
	}
	return &Agent{provider: provider, model: model}, nil
}

func (a *Agent) Ask(ctx context.Context, question string, out io.Writer) error {
	return a.provider.Chat(ctx, a.model, []Message{{Role: "user", Content: question}}, out)
}
