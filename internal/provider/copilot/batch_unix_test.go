//go:build (darwin && !ios) || (linux && !android)

package copilot

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

func TestNativeToolBatchRoundTripAllProtocols(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(name+".txt", []byte("Témoin "+name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := "read"
	selection, err := agent.SelectTools(agent.NativeTools(), &read)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ model, path, final string }{
		{"gpt-resp", responsesPath, `data: {"type":"response.output_text.delta","delta":"Fini"}` + "\n\n" + `data: {"type":"response.completed"}` + "\n\n"},
		{"gemini-chat", completionsPath, `data: {"choices":[{"index":0,"delta":{"content":"Fini"}}]}` + "\n\n" + chatStop + chatDone},
		{"claude-msg", messagesPath, messageStart + `data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Fini"}}` + "\n\n" + blockStop + messageFinish + messageStop},
	} {
		t.Run(tc.model, func(t *testing.T) {
			var bodies [][]byte
			p := connected(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/models" {
					return reply(200, toolModels)
				}
				if r.URL.Path != tc.path {
					t.Fatalf("route : %s", r.URL.Path)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				bodies = append(bodies, body)
				if len(bodies) == 1 {
					return reply(200, nativeBatchStream(tc.path))
				}
				return reply(200, tc.final)
			})
			a := agent.NewFromCatalog(p, tc.model)
			var out strings.Builder
			conv, err := a.AskWithTools(t.Context(), agent.NewConversation(), "Lis les deux témoins.", &out, selection, agent.ToolHooks{})
			if err != nil || len(bodies) != 2 || out.String() != "Fini" || len(conv.UsageBeforeTools) != 1 || conv.LastToolResultCount() != 2 {
				t.Fatalf("tour complet : %q, %d envois, %+v (%v)", out.String(), len(bodies), conv, err)
			}
			checkEncodedBatch(t, tc.path, bodies[1])
		})
	}
}

func nativeBatchStream(route string) string {
	switch route {
	case responsesPath:
		return `data: {"type":"response.completed","response":{"output":[` +
			`{"type":"function_call","id":"fc_a","call_id":"a","name":"read","arguments":"{\"path\":\"a.txt\"}"},` +
			`{"type":"function_call","id":"fc_b","call_id":"b","name":"read","arguments":"{\"path\":\"b.txt\"}"}]}}` + "\n\n"
	case completionsPath:
		// Les fragments arrivent dans l’ordre inverse des index du lot.
		return `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"b","type":"function","function":{"name":"read","arguments":"{\"path\":\"b.txt\"}"}}]}}]}` + "\n\n" +
			`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"a","type":"function","function":{"name":"read","arguments":"{\"path\":\"a.txt\"}"}}]}}]}` + "\n\n" +
			`data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n" + chatDone
	default:
		var stream strings.Builder
		stream.WriteString(`data: {"type":"message_start","message":{}}` + "\n\n")
		for i, id := range []string{"a", "b"} {
			fmt.Fprintf(&stream, `data: {"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":%q,"name":"read","input":{"path":%q}}}`+"\n\n", i, id, id+".txt")
			fmt.Fprintf(&stream, `data: {"type":"content_block_stop","index":%d}`+"\n\n", i)
		}
		return stream.String() + `data: {"type":"message_delta","delta":{"stop_reason":"tool_use"}}` + "\n\n" + messageStop
	}
}

func checkEncodedBatch(t *testing.T, route string, body []byte) {
	t.Helper()
	var wire struct {
		Input    []responses.InputItem `json:"input"`
		Messages []struct {
			Role       string          `json:"role"`
			Content    json.RawMessage `json:"content"`
			ToolCalls  []chatToolCall  `json:"tool_calls"`
			ToolCallID string          `json:"tool_call_id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		t.Fatal(err)
	}
	switch route {
	case responsesPath:
		if len(wire.Input) != 5 {
			t.Fatalf("éléments Responses : %s", body)
		}
		for i, id := range []string{"a", "b"} {
			call, result := wire.Input[1+i], wire.Input[3+i]
			if call.Type != "function_call" || call.CallID != id || result.Type != "function_call_output" || result.CallID != id ||
				result.Output == nil || !strings.Contains(*result.Output, "Témoin "+id) {
				t.Fatalf("ordre Responses : %s", body)
			}
		}
	case completionsPath:
		if len(wire.Messages) != 5 || wire.Messages[2].Role != "assistant" || len(wire.Messages[2].ToolCalls) != 2 {
			t.Fatalf("message assistant unique : %s", body)
		}
		for i, id := range []string{"a", "b"} {
			result := wire.Messages[3+i]
			if wire.Messages[2].ToolCalls[i].ID != id || result.Role != "tool" || result.ToolCallID != id || !strings.Contains(string(result.Content), "Témoin "+id) {
				t.Fatalf("ordre Chat Completions : %s", body)
			}
		}
	case messagesPath:
		if len(wire.Messages) != 3 || wire.Messages[1].Role != "assistant" || wire.Messages[2].Role != "user" {
			t.Fatalf("messages regroupés : %s", body)
		}
		var calls, results []anthropicBlock
		if json.Unmarshal(wire.Messages[1].Content, &calls) != nil || json.Unmarshal(wire.Messages[2].Content, &results) != nil || len(calls) != 2 || len(results) != 2 {
			t.Fatalf("blocs regroupés : %s", body)
		}
		for i, id := range []string{"a", "b"} {
			call, result := calls[i], results[i]
			if call.Type != "tool_use" || call.ID != id || result.Type != "tool_result" || result.ToolUseID != id ||
				result.Content == nil || !strings.Contains(*result.Content, "Témoin "+id) {
				t.Fatalf("ordre Messages : %s", body)
			}
		}
	}
}
