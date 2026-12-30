package copilot

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/chatcompletions"
	"github.com/necsus/maki/internal/provider/responses"
)

type chatMessage struct {
	Role       string         `json:"role"`
	Content    *string        `json:"content,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
}

type chatToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function chatCallFunction `json:"function"`
}

type chatCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatTool struct {
	Type     string           `json:"type"`
	Function chatToolFunction `json:"function"`
}

type chatToolFunction struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  responses.ObjectSchema `json:"parameters"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type anthropicBlock struct {
	Type      string          `json:"type"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   *string         `json:"content,omitempty"`
}

type anthropicTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema responses.ObjectSchema `json:"input_schema"`
}

func encodeChatMessages(instructions string, messages []agent.Message) []chatMessage {
	encoded := make([]chatMessage, 0, len(messages)+1)
	if instructions != "" {
		encoded = append(encoded, chatMessage{Role: "system", Content: &instructions})
	}
	for _, m := range messages {
		if m.Batch == nil {
			encoded = append(encoded, chatMessage{Role: m.Role, Content: &m.Content})
			continue
		}
		calls := make([]chatToolCall, 0, len(m.Batch.Exchanges))
		for _, e := range m.Batch.Exchanges {
			calls = append(calls, chatToolCall{
				ID: e.Call.CallID, Type: "function",
				Function: chatCallFunction{Name: e.Call.Name, Arguments: e.Call.Arguments},
			})
		}
		encoded = append(encoded, chatMessage{Role: "assistant", ToolCalls: calls})
		for _, e := range m.Batch.Exchanges {
			encoded = append(encoded, chatMessage{Role: "tool", ToolCallID: e.Call.CallID, Content: &e.Output})
		}
	}
	return encoded
}

func encodeChatTools(tools []agent.ToolDefinition) []chatTool {
	if len(tools) == 0 {
		return nil
	}
	encoded := make([]chatTool, 0, len(tools))
	for _, def := range tools {
		encoded = append(encoded, chatTool{
			Type:     "function",
			Function: chatToolFunction{Name: def.Name, Description: def.Description, Parameters: responses.EncodeParameters(def.Parameters)},
		})
	}
	return encoded
}

func encodeAnthropicMessages(messages []agent.Message) ([]anthropicMessage, error) {
	if messages == nil {
		return nil, nil
	}
	encoded := make([]anthropicMessage, 0, len(messages))
	for _, m := range messages {
		if m.Batch == nil {
			encoded = append(encoded, anthropicMessage{Role: m.Role, Content: m.Content})
			continue
		}
		calls := make([]anthropicBlock, 0, len(m.Batch.Exchanges))
		results := make([]anthropicBlock, 0, len(m.Batch.Exchanges))
		for _, e := range m.Batch.Exchanges {
			raw := bytes.TrimSpace([]byte(e.Call.Arguments))
			if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
				return nil, errors.New("invalid tool arguments")
			}
			calls = append(calls, anthropicBlock{Type: "tool_use", ID: e.Call.CallID, Name: e.Call.Name, Input: raw})
			results = append(results, anthropicBlock{Type: "tool_result", ToolUseID: e.Call.CallID, Content: &e.Output})
		}
		encoded = append(encoded,
			anthropicMessage{Role: "assistant", Content: calls},
			anthropicMessage{Role: "user", Content: results})
	}
	return encoded, nil
}

func encodeAnthropicTools(tools []agent.ToolDefinition) []anthropicTool {
	if len(tools) == 0 {
		return nil
	}
	encoded := make([]anthropicTool, 0, len(tools))
	for _, def := range tools {
		encoded = append(encoded, anthropicTool{
			Name: def.Name, Description: def.Description,
			InputSchema: responses.EncodeParameters(def.Parameters),
		})
	}
	return encoded
}

func (r modelRoute) encode(prompt agent.Prompt) ([]byte, error) {
	switch r.path {
	case responsesPath:
		payload := responses.NewRequest(r.id, prompt)
		payload.Store = new(bool)
		payload.Reasoning = responses.Reasoning(prompt.Reasoning)
		return json.Marshal(payload)
	case completionsPath:
		effort := ""
		if prompt.Reasoning.IsEffortLevel() {
			effort = string(prompt.Reasoning)
		}
		return json.Marshal(struct {
			Model           string          `json:"model"`
			Messages        []chatMessage   `json:"messages"`
			Tools           []chatTool      `json:"tools,omitempty"`
			ReasoningEffort string          `json:"reasoning_effort,omitempty"`
			Stream          bool            `json:"stream"`
			Options         map[string]bool `json:"stream_options"`
		}{r.id, encodeChatMessages(prompt.Instructions, prompt.Messages), encodeChatTools(prompt.Tools), effort, true, map[string]bool{"include_usage": true}})
	case messagesPath:
		// Messages exige un plafond même si le catalogue n’en annonce pas.
		limit := r.maxTokens
		if limit <= 0 {
			limit = 8192
		}
		messages, err := encodeAnthropicMessages(prompt.Messages)
		if err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			Model     string             `json:"model"`
			System    string             `json:"system,omitempty"`
			Messages  []anthropicMessage `json:"messages"`
			Tools     []anthropicTool    `json:"tools,omitempty"`
			Stream    bool               `json:"stream"`
			MaxTokens int                `json:"max_tokens"`
		}{r.id, prompt.Instructions, messages, encodeAnthropicTools(prompt.Tools), true, limit})
	default:
		return nil, errors.New("unknown GitHub Copilot protocol")
	}
}

var (
	errIncomplete   = errors.New("GitHub Copilot: incomplete response")
	errInvalidEvent = errors.New("GitHub Copilot: invalid chat event")
	errTool         = errors.New("GitHub Copilot: unexpected tool request")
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

// writeContent livre la réflexion sans la tracer, puis le texte visible.
func (p *Provider) writeContent(stream *responses.SSEStream, reasoningRaw, content json.RawMessage) error {
	reasoning, err := chatcompletions.ParseTextField(reasoningRaw)
	if err != nil {
		return errInvalidEvent
	}
	if err := stream.WriteReasoning(reasoning); err != nil {
		return err
	}
	parts, err := chatcompletions.ParseContent(content)
	if err != nil {
		return errInvalidEvent
	}
	for i := 0; i < len(parts); {
		if parts[i].Reasoning {
			if err := stream.WriteReasoning(parts[i].Text); err != nil {
				return err
			}
			i++
			continue
		}
		var text strings.Builder
		for ; i < len(parts) && !parts[i].Reasoning; i++ {
			text.WriteString(parts[i].Text)
		}
		if err := p.writeDelta(stream, text.String()); err != nil {
			return err
		}
	}
	return nil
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
			Cached  *int `json:"cached_tokens"`
			Written *int `json:"cache_write_tokens"`
		} `json:"prompt_tokens_details"`
	}
	if json.Unmarshal(raw, &u) != nil {
		return agent.Usage{}
	}
	usage := agent.Usage{Input: count(u.Input), Output: count(u.Output), Cached: count(u.Details.Cached), CacheWrite: count(u.Details.Written)}
	if usage.Input != nil && usage.Cached != nil && *usage.Cached > *usage.Input {
		usage.Cached = nil
	}
	return usage
}

type completionToolDelta struct {
	Index    *int   `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type completionChunk struct {
	Error   *streamError    `json:"error"`
	Usage   json.RawMessage `json:"usage"`
	Choices []struct {
		Index  int    `json:"index"`
		Finish string `json:"finish_reason"`
		Delta  struct {
			Content          json.RawMessage       `json:"content"`
			ReasoningContent json.RawMessage       `json:"reasoning_content"`
			Tools            []completionToolDelta `json:"tool_calls"`
			Function         *json.RawMessage      `json:"function_call"`
		} `json:"delta"`
	} `json:"choices"`
}

func (p *Provider) readCompletions(stream *responses.SSEStream) (agent.Usage, error) {
	var usage agent.Usage
	var calls streamedCalls
	var stopped, toolStop bool
	for {
		data, err := stream.Next()
		if err != nil {
			return usage, calls.result(err)
		}
		if string(data) == "[DONE]" {
			if !stopped {
				return usage, calls.result(errIncomplete)
			}
			if calls.hasAny() {
				if !toolStop {
					return usage, calls.result(errIncomplete)
				}
				return usage, calls.result(nil)
			}
			if toolStop || !stream.HasText() {
				return usage, errIncomplete
			}
			return usage, nil
		}
		var chunk completionChunk
		if json.Unmarshal(data, &chunk) != nil {
			return usage, calls.result(errInvalidEvent)
		}
		// Le bloc de mesures peut arriver après finish_reason, sans choix.
		if len(chunk.Usage) != 0 && string(chunk.Usage) != "null" {
			next := completionsUsage(chunk.Usage)
			usage.Input = cmp.Or(next.Input, usage.Input)
			usage.Output = cmp.Or(next.Output, usage.Output)
			usage.Cached = cmp.Or(next.Cached, usage.Cached)
			usage.CacheWrite = cmp.Or(next.CacheWrite, usage.CacheWrite)
		}
		if chunk.Error != nil {
			return usage, calls.result(chunk.Error.failure())
		}
		if len(chunk.Choices) == 0 {
			if chunk.Choices == nil && len(chunk.Usage) == 0 {
				return usage, calls.result(errInvalidEvent)
			}
			continue
		}
		choice := chunk.Choices[0]
		if stopped || len(chunk.Choices) != 1 || choice.Index != 0 {
			return usage, calls.result(errInvalidEvent)
		}
		if choice.Delta.Function != nil {
			calls.missingKey = true
		}
		for _, tc := range choice.Delta.Tools {
			if pending := calls.find(tc.Index); pending != nil {
				if tc.Type != "" && tc.Type != "function" {
					pending.broken = true
				}
				pending.merge(&pending.id, tc.ID)
				pending.merge(&pending.name, tc.Function.Name)
				pending.append(tc.Function.Arguments)
			}
		}
		if err := p.writeContent(stream, choice.Delta.ReasoningContent, choice.Delta.Content); err != nil {
			if err == errInvalidEvent || err == responses.ErrAnswerTooLarge {
				return usage, calls.result(err)
			}
			return usage, err
		}
		switch choice.Finish {
		case "stop":
			stopped = true
		case "tool_calls":
			stopped, toolStop = true, true
			calls.closeAll()
		case "":
		default:
			return usage, calls.result(errIncomplete)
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
	usage := agent.Usage{Cached: count(u.Read), CacheWrite: count(u.Created), Output: count(u.Output), Uncached: count(u.Input)}
	if usage.Uncached == nil {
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
