// Package responses décode le texte et les demandes de fonction de l’API Responses.
package responses

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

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
	if prompt.ReadTool != "" {
		r.Tools = []json.RawMessage{json.RawMessage(prompt.ReadTool)}
	}
	return r
}

// Failure permet au fournisseur de traduire un code sans exposer l’erreur brute.
type Failure struct {
	Code string `json:"code"`
}

func (*Failure) Error() string { return "échec de la génération" }

type event struct {
	Type      string          `json:"type"`
	Delta     string          `json:"delta"`
	Code      string          `json:"code"`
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

const (
	maxAnswer = 1 << 20
	maxEvent  = 4 << 20
	maxStream = 32 << 20
)

// Un événement SSE se termine sur une ligne vide et peut contenir plusieurs
// lignes data:. Les commentaires et les autres champs ne font pas partie du JSON.
func readEvent(ctx context.Context, scanner *bufio.Scanner) (event, error) {
	var data bytes.Buffer
	for ctx.Err() == nil && scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return event{}, err
		}
		line := scanner.Text()
		if value, ok := strings.CutPrefix(line, "data:"); ok {
			if data.Len()+len(value)+1 > maxEvent {
				return event{}, errors.New("événement SSE trop volumineux")
			}
			data.WriteString(strings.TrimPrefix(value, " "))
			data.WriteByte('\n')
		}
		if line != "" || data.Len() == 0 {
			continue
		}
		var e event
		if err := json.Unmarshal(data.Bytes(), &e); err != nil || e.Type == "" {
			return event{}, errors.New("événement Responses invalide")
		}
		return e, nil
	}
	if err := ctx.Err(); err != nil {
		return event{}, err
	}
	if scanner.Err() != nil {
		return event{}, errors.New("lecture du flux SSE impossible")
	}
	return event{}, errors.New("flux interrompu avant confirmation")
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
	scanner := bufio.NewScanner(io.LimitReader(r, maxStream))
	scanner.Buffer(make([]byte, 4096), maxEvent)
	var written int
	var hasText bool
	var calls functionCalls
	for {
		e, err := readEvent(ctx, scanner)
		if err != nil {
			return agent.Usage{}, calls.result(err)
		}
		traceEvent(trace, e)
		calls.record(e)
		if err := e.failure(); err != nil {
			return agent.Usage{}, calls.result(err)
		}
		switch e.Type {
		case "response.output_text.delta":
			if e.Delta == "" {
				continue
			}
			if written+len(e.Delta) > maxAnswer {
				return agent.Usage{}, calls.result(errors.New("réponse trop volumineuse"))
			}
			n, err := io.WriteString(out, e.Delta)
			if err != nil {
				return agent.Usage{}, err
			}
			if n != len(e.Delta) {
				return agent.Usage{}, io.ErrShortWrite
			}
			written += n
			hasText = hasText || strings.TrimSpace(e.Delta) != ""
		case "response.completed":
			if err := calls.result(nil); err != nil {
				return readUsage(e.Response.Usage), err
			}
			if !hasText {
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
		return &Failure{Code: e.Code}
	case "response.incomplete":
		return errors.New("réponse incomplète")
	case "response.completed":
		if e.Response.Status != "" && e.Response.Status != "completed" {
			return errors.New("réponse incomplète")
		}
	}
	return nil
}
