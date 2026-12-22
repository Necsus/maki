package copilot

import (
	"encoding/json"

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
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content_block"`
	Delta struct {
		Type string `json:"type"`
		Text string `json:"text"`
		Stop string `json:"stop_reason"`
	} `json:"delta"`
	Usage json.RawMessage `json:"usage"`
}

type messageState struct {
	started, stopped bool
	block            string
	index            int
	usage            messagesUsage
}

// Les blocs de raisonnement ne sont ni affichés ni réinjectés dans l’historique.
func (s *messageState) blockText(e messageEvent) (string, error) {
	if !s.started || s.stopped || e.Index != s.index {
		return "", errInvalidEvent
	}
	switch e.Type {
	case "content_block_start":
		if s.block != "" || e.Block.Type == "" {
			return "", errInvalidEvent
		}
		s.block = e.Block.Type
		switch s.block {
		case "text":
			return e.Block.Text, nil
		case "thinking", "redacted_thinking":
		case "tool_use", "server_tool_use":
			return "", errTool
		default:
			return "", errInvalidEvent
		}
	case "content_block_delta":
		if s.block == "" {
			return "", errInvalidEvent
		}
		switch e.Delta.Type {
		case "text_delta":
			if s.block != "text" {
				return "", errInvalidEvent
			}
			return e.Delta.Text, nil
		case "input_json_delta":
			return "", errTool
		case "":
			return "", errInvalidEvent
		}
	case "content_block_stop":
		if s.block == "" {
			return "", errInvalidEvent
		}
		s.block = ""
		s.index++
	}
	return "", nil
}

func (p *Provider) readMessages(stream *responses.SSEStream) (agent.Usage, error) {
	var state messageState
	for {
		data, err := stream.Next()
		if err != nil {
			return agent.Usage{}, err
		}
		var e messageEvent
		if json.Unmarshal(data, &e) != nil || e.Type == "" {
			return agent.Usage{}, errInvalidEvent
		}
		if e.Type == "error" || e.Error != nil {
			return agent.Usage{}, e.Error.failure()
		}
		switch e.Type {
		case "message_start":
			if state.started {
				return agent.Usage{}, errInvalidEvent
			}
			state.started = true
			state.usage.update(e.Message.Usage)
			// Le compte initial ne décrit pas la réponse terminée.
			state.usage.Output = nil
		case "content_block_start", "content_block_delta", "content_block_stop":
			text, err := state.blockText(e)
			if err != nil {
				return agent.Usage{}, err
			}
			if err := p.writeDelta(stream, text); err != nil {
				return agent.Usage{}, err
			}
		case "message_delta":
			if !state.started || state.block != "" {
				return agent.Usage{}, errInvalidEvent
			}
			state.usage.update(e.Usage)
			switch e.Delta.Stop {
			case "end_turn", "stop_sequence":
				state.stopped = true
			case "":
			default:
				return agent.Usage{}, errIncomplete
			}
		case "message_stop":
			if !state.stopped || !stream.HasText() {
				return agent.Usage{}, errIncomplete
			}
			return state.usage.usage(), nil
		}
	}
}
