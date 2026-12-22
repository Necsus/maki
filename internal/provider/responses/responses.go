// Package responses décode le texte et les demandes de fonction de l’API Responses.
package responses

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/necsus/maki/internal/agent"
)

type Request struct {
	Model        string            `json:"model"`
	Instructions string            `json:"instructions,omitempty"`
	Input        []agent.Message   `json:"input"`
	Tools        []json.RawMessage `json:"tools,omitempty"`
	// nil omet l’option ; false doit être transmis explicitement.
	Store  *bool `json:"store,omitempty"`
	Think  *bool `json:"think,omitempty"`
	Stream bool  `json:"stream"`
}

func NewRequest(model string, prompt agent.Prompt) Request {
	r := Request{Model: model, Instructions: prompt.Instructions, Input: prompt.Messages, Stream: true}
	for _, definition := range prompt.Tools {
		r.Tools = append(r.Tools, json.RawMessage(definition))
	}
	return r
}

// Failure laisse au fournisseur le choix d’interpréter les champs distants.
// Error ne les expose pas.
type Failure struct {
	Code    string          `json:"code"`
	Message json.RawMessage `json:"message"`
}

func (*Failure) Error() string { return "échec de la génération" }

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
			Cached *int `json:"cached_tokens"`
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
	return agent.Usage{Input: u.Input, Output: u.Output, Cached: cached}
}

// ReadStream écrit les fragments sans attendre la fin. Seul response.completed
// confirme le succès, même si le dernier fragment est déjà affiché.
func ReadStream(ctx context.Context, r io.Reader, out io.Writer, trace func(string, ...any)) (agent.Usage, error) {
	stream := NewSSEStream(ctx, r, out)
	var calls functionCalls
	for {
		data, err := stream.Next()
		if err != nil {
			return agent.Usage{}, calls.result(err)
		}
		var e event
		if err := json.Unmarshal(data, &e); err != nil || e.Type == "" {
			return agent.Usage{}, calls.result(errors.New("événement Responses invalide"))
		}
		traceEvent(trace, e)
		calls.record(e)
		if err := e.failure(); err != nil {
			return agent.Usage{}, calls.result(err)
		}
		switch e.Type {
		case "response.output_text.delta":
			if err := stream.WriteText(e.Delta); err != nil {
				if err == errAnswerTooLarge {
					return agent.Usage{}, calls.result(err)
				}
				return agent.Usage{}, err
			}
		case "response.completed":
			if err := calls.result(nil); err != nil {
				return readUsage(e.Response.Usage), err
			}
			if !stream.HasText() {
				return agent.Usage{}, errors.New("réponse vide")
			}
			return readUsage(e.Response.Usage), nil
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
		return errors.New("réponse incomplète")
	case "response.completed":
		if e.Response.Status != "" && e.Response.Status != "completed" {
			return errors.New("réponse incomplète")
		}
	}
	return nil
}
