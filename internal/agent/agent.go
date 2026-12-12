package agent

import (
	"context"
	"errors"
)

// Provider reçoit les messages d’un tour en lecture seule, sans les conserver.
type Provider interface {
	CheckModel(ctx context.Context, model string) error
	Chat(ctx context.Context, model string, messages []Message) (string, error)
}

// Agent gère une conversation, un tour à la fois.
type Agent struct {
	provider     Provider
	model        string
	maxExchanges int
	history      []Message
}

func New(ctx context.Context, provider Provider, model string, maxExchanges int) (*Agent, error) {
	if maxExchanges < 0 {
		return nil, errors.New("la taille de l’historique doit être positive ou nulle")
	}
	if err := provider.CheckModel(ctx, model); err != nil {
		return nil, err
	}
	return &Agent{provider: provider, model: model, maxExchanges: maxExchanges}, nil
}

func (a *Agent) Ask(ctx context.Context, question string) (string, error) {
	messages := append(a.history, Message{Role: "user", Content: question})
	answer, err := a.provider.Chat(ctx, a.model, messages)
	if err != nil {
		return "", err
	}
	messages = append(messages, Message{Role: "assistant", Content: answer})
	a.history = trimHistory(messages, a.maxExchanges)
	return answer, nil
}
