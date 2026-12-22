package copilot

import (
	"cmp"
	"encoding/json"
	"errors"
	"math"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

func (r modelRoute) encode(prompt agent.Prompt) ([]byte, error) {
	switch r.path {
	case responsesPath:
		payload := responses.NewRequest(r.id, prompt)
		payload.Store = new(bool)
		return json.Marshal(payload)
	case completionsPath:
		messages := prompt.Messages
		if prompt.Instructions != "" {
			system := agent.Message{Role: "system", Content: prompt.Instructions}
			messages = append([]agent.Message{system}, messages...)
		}
		return json.Marshal(struct {
			Model    string          `json:"model"`
			Messages []agent.Message `json:"messages"`
			Stream   bool            `json:"stream"`
			Options  map[string]bool `json:"stream_options"`
		}{r.id, messages, true, map[string]bool{"include_usage": true}})
	case messagesPath:
		// Messages exige un plafond même si le catalogue n’en annonce pas.
		limit := r.maxTokens
		if limit <= 0 {
			limit = 8192
		}
		return json.Marshal(struct {
			Model     string          `json:"model"`
			System    string          `json:"system,omitempty"`
			Messages  []agent.Message `json:"messages"`
			Stream    bool            `json:"stream"`
			MaxTokens int             `json:"max_tokens"`
		}{r.id, prompt.Instructions, prompt.Messages, true, limit})
	default:
		return nil, errors.New("protocole GitHub Copilot inconnu")
	}
}

var (
	errIncomplete   = errors.New("GitHub Copilot : réponse incomplète")
	errInvalidEvent = errors.New("GitHub Copilot : événement de conversation invalide")
	errTool         = errors.New("GitHub Copilot : demande d’outil inattendue")
)

type streamError struct {
	Code string `json:"code"`
	Type string `json:"type"`
}

func (e *streamError) failure() error {
	if e == nil {
		return failure(0, "")
	}
	return failure(0, cmp.Or(e.Code, e.Type))
}

func (p *Provider) writeDelta(stream *responses.SSEStream, delta string) error {
	if p.trace != nil && delta != "" {
		p.trace("<<< SSE delta=%q\n", delta)
	}
	return stream.WriteText(delta)
}

func count(n *int) *int {
	if n == nil || *n < 0 {
		return nil
	}
	return n
}

func completionsUsage(raw json.RawMessage) agent.Usage {
	var u struct {
		Input   *int `json:"prompt_tokens"`
		Output  *int `json:"completion_tokens"`
		Details struct {
			Cached *int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	}
	if json.Unmarshal(raw, &u) != nil {
		return agent.Usage{}
	}
	usage := agent.Usage{Input: count(u.Input), Output: count(u.Output), Cached: count(u.Details.Cached)}
	if usage.Input != nil && usage.Cached != nil && *usage.Cached > *usage.Input {
		usage.Cached = nil
	}
	return usage
}

type completionChunk struct {
	Error   *streamError    `json:"error"`
	Usage   json.RawMessage `json:"usage"`
	Choices []struct {
		Index  int    `json:"index"`
		Finish string `json:"finish_reason"`
		Delta  struct {
			Content  string            `json:"content"`
			Tools    []json.RawMessage `json:"tool_calls"`
			Function *json.RawMessage  `json:"function_call"`
		} `json:"delta"`
	} `json:"choices"`
}

func (p *Provider) readCompletions(stream *responses.SSEStream) (agent.Usage, error) {
	var usage agent.Usage
	var stopped bool
	for {
		data, err := stream.Next()
		if err != nil {
			return agent.Usage{}, err
		}
		if string(data) == "[DONE]" {
			if !stopped || !stream.HasText() {
				return agent.Usage{}, errIncomplete
			}
			return usage, nil
		}
		var chunk completionChunk
		if json.Unmarshal(data, &chunk) != nil {
			return agent.Usage{}, errInvalidEvent
		}
		if chunk.Error != nil {
			return agent.Usage{}, chunk.Error.failure()
		}
		// Le bloc de mesures peut arriver après finish_reason, sans choix.
		if len(chunk.Usage) != 0 && string(chunk.Usage) != "null" {
			usage = completionsUsage(chunk.Usage)
		}
		if len(chunk.Choices) == 0 {
			if chunk.Choices == nil && len(chunk.Usage) == 0 {
				return agent.Usage{}, errInvalidEvent
			}
			continue
		}
		choice := chunk.Choices[0]
		if stopped || len(chunk.Choices) != 1 || choice.Index != 0 {
			return agent.Usage{}, errInvalidEvent
		}
		if len(choice.Delta.Tools) != 0 || choice.Delta.Function != nil {
			return agent.Usage{}, errTool
		}
		if err := p.writeDelta(stream, choice.Delta.Content); err != nil {
			return agent.Usage{}, err
		}
		switch choice.Finish {
		case "stop":
			stopped = true
		case "":
		default:
			return agent.Usage{}, errIncomplete
		}
	}
}

type messagesUsage struct {
	Input   *int `json:"input_tokens"`
	Read    *int `json:"cache_read_input_tokens"`
	Created *int `json:"cache_creation_input_tokens"`
	Output  *int `json:"output_tokens"`
}

// Les compteurs de message_delta sont cumulatifs. Une mise à jour partielle
// remplace uniquement les champs présents et ne s’ajoute pas au total précédent.
func (u *messagesUsage) update(raw json.RawMessage) {
	var next messagesUsage
	if len(raw) != 0 && json.Unmarshal(raw, &next) == nil {
		u.Input = cmp.Or(next.Input, u.Input)
		u.Read = cmp.Or(next.Read, u.Read)
		u.Created = cmp.Or(next.Created, u.Created)
		u.Output = cmp.Or(next.Output, u.Output)
	}
}

func (u messagesUsage) usage() agent.Usage {
	usage := agent.Usage{Cached: count(u.Read), Output: count(u.Output)}
	if count(u.Input) == nil {
		return usage
	}
	// Contrairement à Chat Completions, input_tokens exclut les deux formes de cache.
	total := *u.Input
	for _, n := range []*int{u.Read, u.Created} {
		if n == nil {
			continue
		}
		if *n < 0 || *n > math.MaxInt-total {
			return usage
		}
		total += *n
	}
	usage.Input = &total
	return usage
}
