package agent

import (
	"context"
	"io"
	"math"
	"strings"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Usage décrit une seule inférence. nil distingue une mesure absente du zéro.
type Usage struct {
	Input, Output, Cached *int
}

// L’estimation ne vaut que pour le modèle actif, contrairement aux compteurs.
type Estimate struct {
	Occupied, Window *int
}

// Conversation ne contient que les tours terminés, dans l’ordre d’envoi.
type Conversation struct {
	Messages []Message
	Usage    Usage
	Estimate *Estimate
}

type windowProvider interface {
	ContextWindow(ctx context.Context, model string) *int
}

// Provider reçoit les messages d’un tour en lecture seule, sans les conserver.
type Provider interface {
	CheckModel(ctx context.Context, model string) error
	// Chat écrit les fragments dans l’ordre. Une erreur peut suivre un texte partiel.
	Chat(ctx context.Context, model string, messages []Message, out io.Writer) (Usage, error)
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

// Ask propose un nouveau contexte que l’interface adopte après affichage.
// Un contexte nil conserve le mode indépendant, sans copie de la réponse.
func (a *Agent) Ask(ctx context.Context, current *Conversation, question string, out io.Writer) (*Conversation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var input []Message
	var answer strings.Builder
	if current != nil {
		input = make([]Message, len(current.Messages), len(current.Messages)+2)
		copy(input, current.Messages)
		out = io.MultiWriter(out, &answer)
	}
	input = append(input, Message{Role: "user", Content: question})
	usage, err := a.provider.Chat(ctx, a.model, input, out)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if current == nil {
		return nil, nil
	}
	estimate := &Estimate{}
	if usage.Input != nil && usage.Output != nil && *usage.Input <= math.MaxInt-*usage.Output {
		occupied := *usage.Input + *usage.Output
		estimate.Occupied = &occupied
	}
	if p, ok := a.provider.(windowProvider); ok {
		lookup, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		estimate.Window = p.ContextWindow(lookup, a.model)
		cancel()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &Conversation{
		Messages: append(input, Message{Role: "assistant", Content: answer.String()}),
		Usage:    usage,
		Estimate: estimate,
	}, nil
}
