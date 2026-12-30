// Package responses adapte les requêtes et le flux de l’API Responses.
package responses

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/necsus/maki/internal/agent"
)

// Failure laisse au fournisseur le choix d’interpréter les champs distants.
// Error ne les expose pas.
type Failure struct {
	Code    string          `json:"code"`
	Message json.RawMessage `json:"message"`
}

func (f *Failure) Error() string {
	if err := f.Unwrap(); err != nil {
		return err.Error()
	}
	return "generation failed"
}

func (f *Failure) Unwrap() error {
	if f.Code == "context_length_exceeded" {
		return agent.ErrContextWindowExceeded
	}
	return nil
}

// ReadHTTPContextError reconnaît une erreur de fenêtre codifiée, sans exposer
// le texte distant ni confondre toutes les requêtes refusées avec un dépassement.
func ReadHTTPContextError(r *http.Response) error {
	if r.StatusCode != http.StatusBadRequest && r.StatusCode != http.StatusRequestEntityTooLarge && r.StatusCode != http.StatusUnprocessableEntity {
		return nil
	}
	var problem struct {
		Error Failure `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&problem) != nil {
		return nil
	}
	return problem.Error.Unwrap()
}

type event struct {
	Type      string          `json:"type"`
	Delta     string          `json:"delta"`
	Code      string          `json:"code"`
	Message   json.RawMessage `json:"message"`
	Error     *Failure        `json:"error"`
	Item      outputItem      `json:"item"`
	ItemID    string          `json:"item_id"`
	Arguments json.RawMessage `json:"arguments"`
	Response  struct {
		Status string          `json:"status"`
		Error  *Failure        `json:"error"`
		Usage  json.RawMessage `json:"usage"`
		Output []outputItem    `json:"output"`
	} `json:"response"`
}

// Les statistiques facultatives ne conditionnent pas la validité du texte.
func readUsage(raw json.RawMessage) agent.Usage {
	var u struct {
		Input   *int `json:"input_tokens"`
		Output  *int `json:"output_tokens"`
		Details struct {
			Cached  *int `json:"cached_tokens"`
			Written *int `json:"cache_write_tokens"`
		} `json:"input_tokens_details"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &u) != nil {
		return agent.Usage{}
	}
	if u.Input != nil && *u.Input < 0 {
		u.Input = nil
	}
	if u.Output != nil && *u.Output < 0 {
		u.Output = nil
	}
	cached := u.Details.Cached
	if cached != nil && (*cached < 0 || u.Input != nil && *cached > *u.Input) {
		cached = nil
	}
	written := u.Details.Written
	if written != nil && (*written < 0 || u.Input != nil && *written > *u.Input) {
		written = nil
	}
	return agent.Usage{Input: u.Input, Output: u.Output, Cached: cached, CacheWrite: written}
}

// ReadStream écrit les fragments sans attendre la fin. Seul response.completed
// confirme le succès, même si le dernier fragment est déjà affiché.
func ReadStream(ctx context.Context, r io.Reader, out io.Writer, trace func(string, ...any)) (agent.Usage, error) {
	stream := NewSSEStream(ctx, r, out)
	var calls functionCalls
	var usage agent.Usage
	var reasoningSummary, reasoningRaw bool
	for {
		data, err := stream.Next()
		if err != nil {
			return usage, calls.result(err)
		}
		var e event
		if err := json.Unmarshal(data, &e); err != nil || e.Type == "" {
			return usage, calls.result(errors.New("invalid Responses event"))
		}
		traceEvent(trace, e)
		calls.record(e)
		if len(e.Response.Usage) != 0 {
			next := readUsage(e.Response.Usage)
			usage.Input = cmp.Or(next.Input, usage.Input)
			usage.Output = cmp.Or(next.Output, usage.Output)
			usage.Cached = cmp.Or(next.Cached, usage.Cached)
			usage.CacheWrite = cmp.Or(next.CacheWrite, usage.CacheWrite)
		}
		if err := e.failure(); err != nil {
			return usage, calls.result(err)
		}
		switch e.Type {
		case "response.output_text.delta":
			if err := stream.WriteText(e.Delta); err != nil {
				if err == ErrAnswerTooLarge {
					return usage, calls.result(err)
				}
				return usage, err
			}
		case "response.reasoning_summary_text.delta":
			if e.Delta != "" && !reasoningRaw {
				reasoningSummary = true
				if err := stream.WriteReasoning(e.Delta); err != nil {
					return usage, err
				}
			}
		case "response.reasoning_text.delta":
			if e.Delta != "" && !reasoningSummary {
				reasoningRaw = true
				if err := stream.WriteReasoning(e.Delta); err != nil {
					return usage, err
				}
			}
		case "response.completed":
			if err := calls.result(nil); err != nil {
				return usage, err
			}
			if !stream.HasText() {
				return usage, errors.New("empty response")
			}
			return usage, nil
		}
	}
}

func traceEvent(trace func(string, ...any), e event) {
	// Les événements bruts peuvent contenir des métadonnées sensibles.
	if trace == nil {
		return
	}
	if e.Type == "response.output_text.delta" {
		trace("<<< SSE %q delta=%q\n", e.Type, e.Delta)
	} else {
		trace("<<< SSE %q\n", e.Type)
	}
}

func (e event) failure() error {
	if e.Response.Error != nil {
		return e.Response.Error
	}
	if e.Error != nil {
		if e.Error.Code == "" {
			e.Error.Code = e.Code
		}
		return e.Error
	}
	switch e.Type {
	case "response.failed", "error":
		return &Failure{Code: e.Code, Message: e.Message}
	case "response.incomplete":
		return errors.New("incomplete response")
	case "response.completed":
		if e.Response.Status != "" && e.Response.Status != "completed" {
			return errors.New("incomplete response")
		}
	}
	return nil
}
