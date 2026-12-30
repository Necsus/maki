package agent

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/necsus/maki/internal/pricing"
)

// Inference contains only measurements for one model call, never its prompt.
type Inference struct {
	Usage
	Local     bool
	Tariff    *pricing.Tariff
	Attempted bool
	Confirmed bool
	FirstText *time.Duration
	Duration  *time.Duration
}

type inferenceObserverKey struct{}
type dispatchedKey struct{}
type dispatch struct {
	attempted, relayed bool
	started            time.Time
	hasStart           bool
}

// ObserveInferences reports each generation before the agent proceeds to the
// next step, independently of whether it will commit the conversation.
func ObserveInferences(ctx context.Context, observe func(Inference)) context.Context {
	return context.WithValue(ctx, inferenceObserverKey{}, observe)
}

// InferenceDispatched is called when a generation is handed to the HTTP
// transport. This does not imply the server received or accepted the request.
func InferenceDispatched(ctx context.Context) {
	if d, _ := ctx.Value(dispatchedKey{}).(*dispatch); d != nil && ctx.Err() == nil {
		if !d.hasStart {
			d.started = clockNow(ctx)
			d.hasStart = true
		}
		d.attempted = true
	}
}

// InferenceRelayed invalidates the local estimate after a cross-origin redirect.
func InferenceRelayed(ctx context.Context) {
	if d, _ := ctx.Value(dispatchedKey{}).(*dispatch); d != nil {
		d.relayed = true
	}
}

type firstTextWriter struct {
	out   io.Writer
	now   func() time.Time
	first *time.Time
}

func (w *firstTextWriter) Write(data []byte) (int, error) {
	if w.first == nil && len(data) > 0 && strings.TrimSpace(string(data)) != "" {
		at := w.now()
		w.first = &at
	}
	return w.out.Write(data)
}

func (a *Agent) chat(ctx context.Context, prompt Prompt, out io.Writer) (Usage, bool, error) {
	observe, _ := ctx.Value(inferenceObserverKey{}).(func(Inference))
	var sent dispatch
	meter := &firstTextWriter{out: out, now: func() time.Time { return clockNow(ctx) }}
	usage, err := a.provider.Chat(context.WithValue(ctx, dispatchedKey{}, &sent), a.model, prompt, meter)
	if sent.attempted || err == nil || usage != (Usage{}) {
		var requests *ToolRequests
		confirmed := err == nil || errors.As(err, &requests) && requests.Cause == nil
		caps := a.capabilities.Load()
		inference := Inference{Usage: usage, Attempted: sent.attempted, Confirmed: confirmed}
		if caps != nil {
			inference.Local = caps.Local && !sent.relayed
			inference.Tariff = caps.Tariff
		}
		if sent.hasStart {
			started := sent.started
			end := clockNow(ctx)
			if meter.first != nil {
				first := nonNegative(meter.first.Sub(started))
				inference.FirstText = &first
			}
			if confirmed {
				duration := nonNegative(end.Sub(started))
				inference.Duration = &duration
			}
		}
		if observe != nil {
			observe(inference)
		}
		if report := reportFromContext(ctx); report != nil {
			report.addInference(inference)
		}
	}
	return usage, sent.attempted, err
}

func nonNegative(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	return d
}
