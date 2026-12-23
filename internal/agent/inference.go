package agent

import (
	"context"
	"io"

	"github.com/necsus/maki/internal/pricing"
)

// Inference contains only measurements for one model call, never its prompt.
type Inference struct {
	Usage
	Local  bool
	Tariff *pricing.Tariff
}

type inferenceObserverKey struct{}
type dispatchedKey struct{}
type dispatch struct{ attempted, relayed bool }

// ObserveInferences reports each generation before the agent proceeds to the
// next step, independently of whether it will commit the conversation.
func ObserveInferences(ctx context.Context, observe func(Inference)) context.Context {
	return context.WithValue(ctx, inferenceObserverKey{}, observe)
}

// InferenceDispatched is called when a generation is handed to the HTTP
// transport. This does not imply the server received or accepted the request.
func InferenceDispatched(ctx context.Context) {
	if d, _ := ctx.Value(dispatchedKey{}).(*dispatch); d != nil && ctx.Err() == nil {
		d.attempted = true
	}
}

// InferenceRelayed invalidates the local estimate after a cross-origin redirect.
func InferenceRelayed(ctx context.Context) {
	if d, _ := ctx.Value(dispatchedKey{}).(*dispatch); d != nil {
		d.relayed = true
	}
}

func (a *Agent) chat(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
	observe, _ := ctx.Value(inferenceObserverKey{}).(func(Inference))
	if observe == nil {
		return a.provider.Chat(ctx, a.model, prompt, out)
	}
	var sent dispatch
	usage, err := a.provider.Chat(context.WithValue(ctx, dispatchedKey{}, &sent), a.model, prompt, out)
	if sent.attempted || err == nil || usage != (Usage{}) {
		caps := a.capabilities.Load()
		observe(Inference{Usage: usage, Local: caps.Local && !sent.relayed, Tariff: caps.Tariff})
	}
	return usage, err
}
