package copilot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

func reasoningContext(t *testing.T, builder *strings.Builder) context.Context {
	t.Helper()
	return agent.ObserveReasoning(t.Context(), func(fragment string) error {
		builder.WriteString(fragment)
		return nil
	})
}

func TestChatReasoningOrderAndOpaqueBlocks(t *testing.T) {
	stream := `data: {"choices":[{"index":0,"delta":{"reasoning_content":"Z","content":[{"type":"thinking","thinking":"A"},{"type":"text","text":"1"},{"type":"redacted_thinking","data":"opaque"},{"type":"thinking","thinking":"B"},{"type":"text","text":"2"}]}}]}` + "\n\n" +
		chatStop + chatDone
	var out, reasoning strings.Builder
	p := &Provider{}
	_, err := p.readCompletions(responses.NewSSEStream(reasoningContext(t, &reasoning), strings.NewReader(stream), &out))
	if err != nil || out.String() != "12" || reasoning.String() != "ZAB" || strings.Contains(out.String()+reasoning.String(), "opaque") {
		t.Fatalf("texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
	}
}

func TestMessagesReasoningAndOpaqueBlocks(t *testing.T) {
	stream := `data: {"type":"message_start","message":{}}` + "\n\n" +
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}` + "\n\n" +
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"A"}}` + "\n\n" +
		`data: {"type":"content_block_stop","index":0}` + "\n\n" +
		`data: {"type":"content_block_start","index":1,"content_block":{"type":"redacted_thinking"}}` + "\n\n" +
		`data: {"type":"content_block_delta","index":1,"delta":{"type":"thinking_delta","thinking":"opaque"}}` + "\n\n" +
		`data: {"type":"content_block_stop","index":1}` + "\n\n" +
		`data: {"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}` + "\n\n" +
		`data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"R"}}` + "\n\n" +
		`data: {"type":"content_block_stop","index":2}` + "\n\n" +
		`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}` + "\n\n" +
		messageStop
	var out, reasoning strings.Builder
	p := &Provider{}
	_, err := p.readMessages(responses.NewSSEStream(reasoningContext(t, &reasoning), strings.NewReader(stream), &out))
	if err != nil || out.String() != "R" || reasoning.String() != "A" || strings.Contains(out.String()+reasoning.String(), "opaque") {
		t.Fatalf("texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
	}
}

func TestReasoningWriteFailureStopsBothProtocols(t *testing.T) {
	writeErr := errors.New("affichage impossible")
	completions := `data: {"choices":[{"index":0,"delta":{"reasoning_content":"pensee"}}]}` + "\n\n" + chatText + chatStop + chatDone
	messages := `data: {"type":"message_start","message":{}}` + "\n\n" +
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}` + "\n\n" +
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"pensee"}}` + "\n\n" + messageText
	for _, tc := range []struct {
		name, stream string
		read         func(context.Context, *strings.Builder) (agent.Usage, error)
	}{
		{"completions", completions, func(ctx context.Context, out *strings.Builder) (agent.Usage, error) {
			return (&Provider{}).readCompletions(responses.NewSSEStream(ctx, strings.NewReader(completions), out))
		}},
		{"messages", messages, func(ctx context.Context, out *strings.Builder) (agent.Usage, error) {
			return (&Provider{}).readMessages(responses.NewSSEStream(ctx, strings.NewReader(messages), out))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := agent.ObserveReasoning(t.Context(), func(string) error { return writeErr })
			var out strings.Builder
			_, err := tc.read(ctx, &out)
			if !errors.Is(err, writeErr) || out.Len() != 0 {
				t.Fatalf("réflexion %q, erreur %v", out.String(), err)
			}
		})
	}
}

func TestReasoningOnlyFailsBothProtocols(t *testing.T) {
	completions := `data: {"choices":[{"index":0,"delta":{"reasoning_content":"seul"}}]}` + "\n\n" + chatStop + chatDone
	messages := `data: {"type":"message_start","message":{}}` + "\n\n" +
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}` + "\n\n" +
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"seul"}}` + "\n\n" +
		`data: {"type":"content_block_stop","index":0}` + "\n\n" +
		`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}` + "\n\n" + messageStop
	for _, tc := range []struct {
		name, stream string
		read         func(context.Context, *strings.Builder) (agent.Usage, error)
	}{
		{"completions", completions, func(ctx context.Context, out *strings.Builder) (agent.Usage, error) {
			return (&Provider{}).readCompletions(responses.NewSSEStream(ctx, strings.NewReader(completions), out))
		}},
		{"messages", messages, func(ctx context.Context, out *strings.Builder) (agent.Usage, error) {
			return (&Provider{}).readMessages(responses.NewSSEStream(ctx, strings.NewReader(messages), out))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, reasoning strings.Builder
			_, err := tc.read(reasoningContext(t, &reasoning), &out)
			if err == nil || out.Len() != 0 || reasoning.String() != "seul" {
				t.Fatalf("texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
			}
		})
	}
}
