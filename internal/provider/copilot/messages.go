package copilot

import (
	"cmp"
	"encoding/json"
	"errors"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

type messageEvent struct {
	Type    string       `json:"type"`
	Index   int          `json:"index"`
	Error   *streamError `json:"error"`
	Message struct {
		Usage json.RawMessage `json:"usage"`
	} `json:"message"`
	Block struct {
		Type     string          `json:"type"`
		Text     string          `json:"text"`
		Thinking string          `json:"thinking"`
		ID       string          `json:"id"`
		Name     string          `json:"name"`
		Input    json.RawMessage `json:"input"`
	} `json:"content_block"`
	Delta struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		PartialJSON string `json:"partial_json"`
		Stop        string `json:"stop_reason"`
	} `json:"delta"`
	Usage json.RawMessage `json:"usage"`
}

type messageState struct {
	started, stopped, toolStop bool
	block                      string
	index                      int
	current                    *pendingCall
	calls                      streamedCalls
	usage                      messagesUsage
	initialOutput              *int
}

type blockDelta struct {
	text, reasoning string
}

// Les blocs de raisonnement restent séparés de la réponse et ne sont jamais
// réinjectés dans l’historique ; les blocs opaques sont ignorés.
func (s *messageState) blockText(e messageEvent) (blockDelta, error) {
	var out blockDelta
	if !s.started || s.stopped || e.Index != s.index {
		return out, errInvalidEvent
	}
	switch e.Type {
	case "content_block_start":
		if s.block != "" || e.Block.Type == "" {
			return out, errInvalidEvent
		}
		s.block = e.Block.Type
		switch s.block {
		case "text":
			out.text = e.Block.Text
		case "thinking":
			out.reasoning = cmp.Or(e.Block.Thinking, e.Block.Text)
		case "redacted_thinking":
		case "tool_use":
			s.current = s.calls.startBlock(e.Index, e.Block.ID, e.Block.Name, e.Block.Input)
		case "server_tool_use":
			return out, errTool
		default:
			return out, errInvalidEvent
		}
	case "content_block_delta":
		if s.block == "" {
			return out, errInvalidEvent
		}
		switch e.Delta.Type {
		case "text_delta":
			if s.block != "text" {
				return out, errInvalidEvent
			}
			out.text = e.Delta.Text
		case "thinking_delta":
			if s.block == "redacted_thinking" {
				return out, nil
			}
			if s.block != "thinking" {
				return out, errInvalidEvent
			}
			out.reasoning = e.Delta.Thinking
		case "input_json_delta":
			if s.block != "tool_use" {
				return out, errInvalidEvent
			}
			if s.current != nil {
				s.current.append(e.Delta.PartialJSON)
			}
		case "":
			return out, errInvalidEvent
		}
	case "content_block_stop":
		if s.block == "" {
			return out, errInvalidEvent
		}
		if s.block == "tool_use" && s.current != nil {
			s.current.closed = true
			s.current = nil
		}
		s.block = ""
		s.index++
	}
	return out, nil
}

func (p *Provider) readMessages(stream *responses.SSEStream) (agent.Usage, error) {
	var state messageState
	err := p.consumeMessages(stream, &state)
	var requests *agent.ToolRequests
	if state.usage.Output == nil && err != nil && (!errors.As(err, &requests) || requests.Cause != nil) {
		state.usage.Output = state.initialOutput
	}
	return state.usage.usage(), err
}

func (p *Provider) consumeMessages(stream *responses.SSEStream, state *messageState) error {
	for {
		data, err := stream.Next()
		if err != nil {
			return state.calls.result(err)
		}
		var e messageEvent
		if json.Unmarshal(data, &e) != nil || e.Type == "" {
			return state.calls.result(errInvalidEvent)
		}
		if e.Type == "error" || e.Error != nil {
			return state.calls.result(e.Error.failure())
		}
		switch e.Type {
		case "message_start":
			if state.started {
				return state.calls.result(errInvalidEvent)
			}
			state.started = true
			state.usage.update(e.Message.Usage)
			state.initialOutput, state.usage.Output = state.usage.Output, nil
		case "content_block_start", "content_block_delta", "content_block_stop":
			delta, err := state.blockText(e)
			if err != nil {
				return state.calls.result(err)
			}
			if delta.reasoning != "" {
				if err := stream.WriteReasoning(delta.reasoning); err != nil {
					return err
				}
			}
			if err := p.writeDelta(stream, delta.text); err != nil {
				if err == responses.ErrAnswerTooLarge {
					return state.calls.result(err)
				}
				return err
			}
		case "message_delta":
			if !state.started || state.block != "" {
				return state.calls.result(errInvalidEvent)
			}
			state.usage.update(e.Usage)
			switch e.Delta.Stop {
			case "end_turn", "stop_sequence":
				state.stopped = true
			case "tool_use":
				state.stopped, state.toolStop = true, true
			case "model_context_window_exceeded":
				return state.calls.result(agent.ErrContextWindowExceeded)
			case "":
			default:
				return state.calls.result(errIncomplete)
			}
		case "message_stop":
			if !state.stopped {
				return state.calls.result(errIncomplete)
			}
			if state.calls.hasAny() {
				if !state.toolStop {
					return state.calls.result(errIncomplete)
				}
				return state.calls.result(nil)
			}
			if state.toolStop || !stream.HasText() {
				return errIncomplete
			}
			return nil
		}
	}
}
