// Package chatcompletions encode et lit les échanges Chat Completions en flux.
package chatcompletions

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

var (
	ErrTools         = errors.New("chat completions adapter does not accept native tools")
	ErrIncomplete    = errors.New("incomplete chat completion")
	ErrTruncated     = errors.New("chat completion truncated")
	ErrToolCall      = errors.New("unexpected tool request in chat completion")
	ErrInvalidEvent  = errors.New("invalid chat completion event")
	ErrStreamFailure = errors.New("chat completion stream error")
)

type StreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Request struct {
	Model           string        `json:"model"`
	Messages        []Message     `json:"messages"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
	Stream          bool          `json:"stream"`
	StreamOptions   StreamOptions `json:"stream_options"`
}

// NewRequest traduit le prompt sans outils natifs : les instructions non vides
// forment un unique message system en tête et l'ordre des messages est conservé.
func NewRequest(model string, prompt agent.Prompt) (Request, error) {
	if len(prompt.Tools) != 0 || prompt.HasToolHistory() {
		return Request{}, ErrTools
	}
	messages := make([]Message, 0, len(prompt.Messages)+1)
	if prompt.Instructions != "" {
		messages = append(messages, Message{Role: "system", Content: prompt.Instructions})
	}
	for _, m := range prompt.Messages {
		messages = append(messages, Message{Role: m.Role, Content: m.Content})
	}
	return Request{
		Model:         model,
		Messages:      messages,
		Stream:        true,
		StreamOptions: StreamOptions{IncludeUsage: true},
	}, nil
}

type failure struct {
	Type string          `json:"type"`
	Code json.RawMessage `json:"code"`
}

func (f failure) err() error {
	var code string
	_ = json.Unmarshal(f.Code, &code)
	if code == "context_length_exceeded" || f.Type == "context_length_exceeded" || f.Type == "exceed_context_size_error" {
		return agent.ErrContextWindowExceeded
	}
	return ErrStreamFailure
}

// DeltaPart est un fragment textuel ou de réflexion, dans l'ordre du flux.
type DeltaPart struct {
	Text      string
	Reasoning bool
}

// ParseTextField lit un champ texte facultatif ; null ou absent vaut vide.
func ParseTextField(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}
	var text string
	if trimmed[0] != '"' || json.Unmarshal(trimmed, &text) != nil {
		return "", ErrInvalidEvent
	}
	return text, nil
}

// ParseContent sépare le texte visible des blocs de réflexion typés, sans
// retenir les blocs opaques ou inconnus. Les fragments restent ordonnés.
func ParseContent(raw json.RawMessage) ([]DeltaPart, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	switch trimmed[0] {
	case '"':
		text, err := ParseTextField(trimmed)
		if err != nil {
			return nil, err
		}
		if text == "" {
			return nil, nil
		}
		return []DeltaPart{{Text: text}}, nil
	case '[':
		var blocks []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		}
		if json.Unmarshal(trimmed, &blocks) != nil {
			return nil, ErrInvalidEvent
		}
		parts := make([]DeltaPart, 0, len(blocks))
		for _, block := range blocks {
			switch block.Type {
			case "text":
				if block.Text != "" {
					parts = append(parts, DeltaPart{Text: block.Text})
				}
			case "thinking":
				thinking := cmp.Or(block.Thinking, block.Text)
				if thinking != "" {
					parts = append(parts, DeltaPart{Text: thinking, Reasoning: true})
				}
			}
		}
		return parts, nil
	}
	return nil, ErrInvalidEvent
}

func nonNegative(p *int) *int {
	if p == nil || *p < 0 {
		return nil
	}
	return p
}

func readUsage(raw json.RawMessage) agent.Usage {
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
	in, out, cached := nonNegative(u.Input), nonNegative(u.Output), nonNegative(u.Details.Cached)
	if in != nil && cached != nil && *cached > *in {
		cached = nil
	}
	return agent.Usage{Input: in, Output: out, Cached: cached}
}

type chunk struct {
	Error   *failure        `json:"error"`
	Usage   json.RawMessage `json:"usage"`
	Choices []struct {
		Index        int    `json:"index"`
		FinishReason string `json:"finish_reason"`
		Delta        struct {
			Content          json.RawMessage   `json:"content"`
			ReasoningContent json.RawMessage   `json:"reasoning_content"`
			ToolCalls        []json.RawMessage `json:"tool_calls"`
			FunctionCall     json.RawMessage   `json:"function_call"`
		} `json:"delta"`
	} `json:"choices"`
}

func hasPayload(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) != 0 && !bytes.Equal(trimmed, []byte("null"))
}

// ReadStream écrit chaque fragment dès sa lecture. Seuls finish_reason=stop puis
// [DONE] confirment un tour texte complet ; les compteurs cumulés remplacent les
// champs présents sans s'additionner et les mesures absentes restent nil.
func ReadStream(ctx context.Context, r io.Reader, out io.Writer, trace func(string, ...any)) (agent.Usage, error) {
	stream := responses.NewSSEStream(ctx, r, out)
	var usage agent.Usage
	stopped := false
	for {
		data, err := stream.Next()
		if err != nil {
			return usage, err
		}
		if bytes.Equal(bytes.TrimSpace(data), []byte("[DONE]")) {
			if !stopped || !stream.HasText() {
				return usage, ErrIncomplete
			}
			return usage, nil
		}
		var c chunk
		if json.Unmarshal(data, &c) != nil {
			return usage, ErrInvalidEvent
		}
		if c.Error != nil {
			if trace != nil {
				trace("<<< SSE error\n")
			}
			return usage, c.Error.err()
		}
		if hasPayload(c.Usage) {
			next := readUsage(c.Usage)
			usage.Input = cmp.Or(next.Input, usage.Input)
			usage.Output = cmp.Or(next.Output, usage.Output)
			usage.Cached = cmp.Or(next.Cached, usage.Cached)
			if trace != nil {
				trace("<<< SSE usage\n")
			}
		}
		if len(c.Choices) == 0 {
			if hasPayload(c.Usage) {
				continue
			}
			return usage, ErrInvalidEvent
		}
		if stopped || len(c.Choices) != 1 || c.Choices[0].Index != 0 {
			return usage, ErrInvalidEvent
		}
		choice := c.Choices[0]
		if len(choice.Delta.ToolCalls) != 0 || hasPayload(choice.Delta.FunctionCall) ||
			choice.FinishReason == "tool_calls" || choice.FinishReason == "function_call" {
			if trace != nil {
				trace("<<< SSE tool_call refused\n")
			}
			return usage, ErrToolCall
		}
		reasoning, err := ParseTextField(choice.Delta.ReasoningContent)
		if err != nil {
			return usage, err
		}
		if err := stream.WriteReasoning(reasoning); err != nil {
			return usage, err
		}
		parts, err := ParseContent(choice.Delta.Content)
		if err != nil {
			return usage, err
		}
		for i := 0; i < len(parts); {
			if parts[i].Reasoning {
				if err := stream.WriteReasoning(parts[i].Text); err != nil {
					return usage, err
				}
				i++
				continue
			}
			var text strings.Builder
			for ; i < len(parts) && !parts[i].Reasoning; i++ {
				text.WriteString(parts[i].Text)
			}
			if err := stream.WriteText(text.String()); err != nil {
				return usage, err
			}
			if trace != nil {
				trace("<<< SSE delta=%q\n", text.String())
			}
		}
		switch choice.FinishReason {
		case "":
			continue
		case "stop":
			stopped = true
			if trace != nil {
				trace("<<< SSE finish_reason=%q\n", choice.FinishReason)
			}
		default:
			if trace != nil {
				trace("<<< SSE finish\n")
			}
			if choice.FinishReason == "length" {
				return usage, ErrTruncated
			}
			return usage, ErrIncomplete
		}
	}
}
