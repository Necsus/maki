package copilot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

const toolModels = `{"data":[
	{"id":"gpt-resp","capabilities":{"type":"chat","supports":{"tool_calls":true}},"model_picker_enabled":true,"supported_endpoints":["/responses"]},
	{"id":"gemini-chat","capabilities":{"type":"chat","supports":{"tool_calls":true}},"model_picker_enabled":true,"supported_endpoints":["/chat/completions"]},
	{"id":"claude-msg","capabilities":{"type":"chat","limits":{"max_output_tokens":2048},"supports":{"tool_calls":true}},"model_picker_enabled":true,"supported_endpoints":["/v1/messages"]},
	{"id":"no-tools","capabilities":{"type":"chat","supports":{"tool_calls":false}},"model_picker_enabled":true,"supported_endpoints":["/responses"]},
	{"id":"unknown-tools","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/responses"]}
]}`

func TestCopilotToolCapabilities(t *testing.T) {
	p := connected(t, func(*http.Request) (*http.Response, error) { return reply(200, toolModels) })
	for model, want := range map[string]agent.ToolSupport{
		"gpt-resp":      agent.ToolsSupported,
		"gemini-chat":   agent.ToolsSupported,
		"claude-msg":    agent.ToolsSupported,
		"no-tools":      agent.ToolsUnsupported,
		"unknown-tools": agent.ToolsUnknown,
	} {
		if caps, err := p.CheckModel(t.Context(), model); err != nil || caps.Tools != want {
			t.Fatalf("%s : %+v (%v), attendu %v", model, caps, err, want)
		}
	}
}

func TestCopilotToolRoundTripAllProtocols(t *testing.T) {
	one, maxCount := 1, 5
	echoTool := agent.Tool{
		ToolDefinition: agent.ToolDefinition{
			Name: "echo", Description: "Répète un mot.",
			Parameters: map[string]agent.ToolParameter{
				"word":  {Type: "string", Description: "Mot à répéter."},
				"count": {Type: "integer", Minimum: &one, Maximum: &maxCount, DefaultInt: &one},
			},
		},
		Run: func(_ context.Context, args map[string]any, _ agent.ToolAuthorize) (string, error) {
			return fmt.Sprintf("%s×%d", args["word"].(string), args["count"].(int)), nil
		},
	}
	selection, err := agent.SelectTools([]agent.Tool{echoTool}, &echoTool.Name)
	if err != nil {
		t.Fatal(err)
	}

	const (
		respCall = `data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":10,"output_tokens":3},"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"echo","status":"completed","arguments":"{\"word\":\"abricot\"}"}]}}` + "\n\n"
		respDone = `data: {"type":"response.output_text.delta","delta":"Fini"}` + "\n\n" +
			`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":20,"output_tokens":4}}}` + "\n\n"

		chatCall = `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"echo","arguments":"{\"word\":"}}]}}]}` + "\n\n" +
			`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"abricot\"}"}}]}}]}` + "\n\n" +
			`data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n" +
			`data: {"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":3}}` + "\n\n" + chatDone
		chatFinal = `data: {"choices":[{"index":0,"delta":{"content":"Fini"}}]}` + "\n\n" + chatStop +
			`data: {"choices":[],"usage":{"prompt_tokens":20,"completion_tokens":4}}` + "\n\n" + chatDone

		msgCall = `data: {"type":"message_start","message":{"usage":{"input_tokens":10,"output_tokens":1}}}` + "\n\n" +
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call_1","name":"echo","input":{}}}` + "\n\n" +
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"word\":"}}` + "\n\n" +
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"abricot\"}"}}` + "\n\n" +
			`data: {"type":"content_block_stop","index":0}` + "\n\n" +
			`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":3}}` + "\n\n" + messageStop
		msgFinal = `data: {"type":"message_start","message":{"usage":{"input_tokens":20,"output_tokens":1}}}` + "\n\n" +
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Fini"}}` + "\n\n" +
			`data: {"type":"content_block_stop","index":0}` + "\n\n" +
			`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":4}}` + "\n\n" + messageStop
	)

	for _, tc := range []struct {
		model, path, first, second string
		checkSecond                func(*testing.T, []byte)
	}{
		{"gpt-resp", "/responses", respCall, respDone, func(t *testing.T, body []byte) {
			for _, part := range []string{`"tools":[{"type":"function","name":"echo"`, `"required":["word"]`, `"type":"function_call","call_id":"call_1"`, `"type":"function_call_output","call_id":"call_1","output":"abricot×1"`} {
				if !strings.Contains(string(body), part) {
					t.Errorf("%s absent de %s", part, body)
				}
			}
		}},
		{"gemini-chat", "/chat/completions", chatCall, chatFinal, func(t *testing.T, body []byte) {
			for _, part := range []string{`"tools":[{"type":"function","function":{"name":"echo"`, `"required":["word"]`, `"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"echo","arguments":"{\"word\":\"abricot\"}"}}]`, `"role":"tool","content":"abricot×1","tool_call_id":"call_1"`} {
				if !strings.Contains(string(body), part) {
					t.Errorf("%s absent de %s", part, body)
				}
			}
		}},
		{"claude-msg", "/v1/messages", msgCall, msgFinal, func(t *testing.T, body []byte) {
			for _, part := range []string{`"tools":[{"name":"echo"`, `"input_schema":{"type":"object"`, `"required":["word"]`, `"role":"assistant","content":[{"type":"tool_use","id":"call_1","name":"echo","input":{"word":"abricot"}}]`, `"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":"abricot×1"}]`} {
				if !strings.Contains(string(body), part) {
					t.Errorf("%s absent de %s", part, body)
				}
			}
		}},
	} {
		t.Run(tc.model, func(t *testing.T) {
			var bodies [][]byte
			var initiators []string
			p := connected(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/models" {
					return reply(200, toolModels)
				}
				if r.URL.Path != tc.path {
					t.Fatalf("route inattendue : %s", r.URL.Path)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				bodies = append(bodies, body)
				initiators = append(initiators, r.Header.Get("X-Initiator"))
				switch len(bodies) {
				case 1:
					return reply(200, tc.first)
				case 2:
					return reply(200, strings.NewReplacer("call_1", "call_2", "fc_1", "fc_2").Replace(tc.first))
				case 4:
					return reply(200, strings.ReplaceAll(tc.first, "word", "extra"))
				default:
					return reply(200, tc.second)
				}
			})
			a, err := agent.New(t.Context(), p, tc.model)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			var observed []agent.ToolExecution
			conv, err := a.AskWithTools(t.Context(), agent.NewConversation(), "Répète abricot", &out, selection, agent.ToolHooks{Observe: func(e agent.ToolExecution) {
				observed = append(observed, e)
			}})
			if err != nil || out.String() != "Fini" || len(bodies) != 3 || len(observed) != 2 || observed[0].Err != nil || observed[1].Err != nil {
				t.Fatalf("tour échoué : %q, %d requêtes, %+v, err=%v", out.String(), len(bodies), observed, err)
			}
			if initiators[0] != "user" || initiators[1] != "agent" || initiators[2] != "agent" {
				t.Fatalf("X-Initiator inattendus : %v", initiators)
			}
			if len(conv.UsageBeforeTools) != 2 || conv.Usage.Input == nil || *conv.Usage.Input != 20 || conv.Usage.Output == nil || *conv.Usage.Output != 4 {
				t.Fatalf("mesures : avant=%+v, finale=%+v", conv.UsageBeforeTools, conv.Usage)
			}
			for _, u := range conv.UsageBeforeTools {
				if u.Name != "echo" || u.Input == nil || *u.Input != 10 || u.Output == nil || *u.Output != 3 {
					t.Fatalf("mesures d’une demande : %+v", u)
				}
			}
			for _, part := range []string{`"count":{"type":"integer","minimum":1,"maximum":5,"default":1}`, `"additionalProperties":false`} {
				if !strings.Contains(string(bodies[0]), part) {
					t.Errorf("contrat incomplet : %s absent de %s", part, bodies[0])
				}
			}
			tc.checkSecond(t, bodies[1])
			tc.checkSecond(t, bodies[2])
			final := string(bodies[2])
			if strings.Count(final, `"call_2"`) != 2 || strings.LastIndex(final, `"call_1"`) >= strings.Index(final, `"call_2"`) {
				t.Fatalf("ordre des paires : %s", final)
			}
			_, err = a.AskWithTools(t.Context(), agent.NewConversation(), "Appel invalide", io.Discard, selection, agent.ToolHooks{})
			var rejected *agent.ToolRequests
			if !errors.As(err, &rejected) || len(rejected.Calls) != 1 || rejected.Calls[0].Problem != "invalid arguments" || len(bodies) != 4 {
				t.Fatalf("arguments hors contrat non rejetés : %+v (%v)", rejected, err)
			}
		})
	}
}

func TestCopilotToolStreamEdgeCases(t *testing.T) {
	// Appel inline sans input_json_delta (Messages) et texte ressemblant à un appel.
	t.Run("messages inline input", func(t *testing.T) {
		stream := `data: {"type":"message_start","message":{"usage":{"input_tokens":5}}}` + "\n\n" +
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call_1","name":"ping","input":{}}}` + "\n\n" +
			`data: {"type":"content_block_stop","index":0}` + "\n\n" +
			`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":2}}` + "\n\n" + messageStop
		p := connected(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/models" {
				return reply(200, toolModels)
			}
			return reply(200, stream)
		})
		if _, err := p.CheckModel(t.Context(), "claude-msg"); err != nil {
			t.Fatal(err)
		}
		_, err := p.Chat(t.Context(), "claude-msg", agent.Prompt{}, io.Discard)
		var req *agent.ToolRequests
		if !errors.As(err, &req) || len(req.Calls) != 1 || req.Calls[0].Incomplete || req.Calls[0].Arguments != "{}" {
			t.Fatalf("appel inline : %+v (%v)", req, err)
		}
	})

	t.Run("texte ressemblant à un appel", func(t *testing.T) {
		for _, tc := range []struct{ model, stream string }{
			{"gemini-chat", `data: {"choices":[{"index":0,"delta":{"content":"{\"tool_calls\":[{\"name\":\"read\"}]}"}}]}` + "\n\n" + chatStop + chatDone},
			{"claude-msg", messageStart + `data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"{\"type\":\"tool_use\",\"name\":\"read\"}"}}` + "\n\n" + blockStop + messageFinish + messageStop},
		} {
			p := connected(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/models" {
					return reply(200, toolModels)
				}
				return reply(200, tc.stream)
			})
			if _, err := p.CheckModel(t.Context(), tc.model); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if _, err := p.Chat(t.Context(), tc.model, agent.Prompt{}, &out); err != nil || !strings.Contains(out.String(), "read") {
				t.Fatalf("%s : texte pris pour un appel : %q, %v", tc.model, out.String(), err)
			}
		}
	})

	// Appels incomplets et débordements dans Chat Completions et Messages.
	var chatOverflow strings.Builder
	for i := range maxCalls + 1 {
		fmt.Fprintf(&chatOverflow, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":%d,"id":"c%d","type":"function","function":{"name":"echo","arguments":"{}"}}]}}]}`+"\n\n", i, i)
	}
	chatOverflow.WriteString(`data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n" + chatDone)

	var msgOverflow strings.Builder
	msgOverflow.WriteString(`data: {"type":"message_start","message":{}}` + "\n\n")
	for i := range maxCalls + 1 {
		fmt.Fprintf(&msgOverflow, `data: {"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":"c%d","name":"echo","input":{}}}`+"\n\n", i, i)
		fmt.Fprintf(&msgOverflow, `data: {"type":"content_block_stop","index":%d}`+"\n\n", i)
	}
	msgOverflow.WriteString(`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"}}` + "\n\n" + messageStop)

	for _, tc := range []struct {
		name, model, stream string
		wantOverflow        bool
		wantIncomplete      bool
	}{
		{"chat coupé avant DONE", "gemini-chat", `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"echo","arguments":"{}"}}]}}]}` + "\n\n", false, true},
		{"chat finish stop au lieu de tool_calls", "gemini-chat", `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"echo","arguments":"{}"}}]}}]}` + "\n\n" + chatStop + chatDone, false, true},
		{"chat finish length", "gemini-chat", `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"echo","arguments":"{}"}}]}}]}` + "\n\n" + `data: {"choices":[{"index":0,"delta":{},"finish_reason":"length"}]}` + "\n\n" + chatDone, false, true},
		{"chat legacy function_call", "gemini-chat", `data: {"choices":[{"index":0,"delta":{"function_call":{"name":"echo","arguments":"{}"}}}]}` + "\n\n" + chatStop + chatDone, false, true},
		{"chat trop d’appels", "gemini-chat", chatOverflow.String(), true, false},
		{"messages coupé avant stop", "claude-msg", `data: {"type":"message_start","message":{}}` + "\n\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"c1","name":"echo","input":{}}}` + "\n\n", false, true},
		{"messages stop end_turn avec tool_use", "claude-msg", `data: {"type":"message_start","message":{}}` + "\n\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"c1","name":"echo","input":{}}}` + "\n\n" + `data: {"type":"content_block_stop","index":0}` + "\n\n" + messageFinish + messageStop, false, true},
		{"messages trop d’appels", "claude-msg", msgOverflow.String(), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := connected(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/models" {
					return reply(200, toolModels)
				}
				return reply(200, tc.stream)
			})
			if _, err := p.CheckModel(t.Context(), tc.model); err != nil {
				t.Fatal(err)
			}
			_, err := p.Chat(t.Context(), tc.model, agent.Prompt{}, io.Discard)
			var req *agent.ToolRequests
			if !errors.As(err, &req) || req.Overflow != tc.wantOverflow || len(req.Calls) == 0 || req.Calls[0].Incomplete != tc.wantIncomplete {
				t.Fatalf("résultat inattendu : %+v (%v)", req, err)
			}
		})
	}

	t.Run("debug trace les outils", func(t *testing.T) {
		var trace strings.Builder
		const call = `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"echo","arguments":"{}"}}]}}]}` + "\n\n" +
			`data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n" + chatDone
		p := connected(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/models" {
				return reply(200, toolModels)
			}
			return reply(200, call)
		})
		if _, err := p.CheckModel(t.Context(), "gemini-chat"); err != nil {
			t.Fatal(err)
		}
		p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
		prompt := agent.Prompt{Tools: []agent.ToolDefinition{{Name: "echo", Description: "d", Parameters: map[string]agent.ToolParameter{}}}}
		_, err := p.Chat(t.Context(), "gemini-chat", prompt, io.Discard)
		var req *agent.ToolRequests
		if !errors.As(err, &req) || len(req.Calls) != 1 || req.Calls[0].Incomplete || !strings.Contains(trace.String(), `"tools"`) || !strings.Contains(trace.String(), "<<< HTTP 200 OK") {
			t.Fatalf("outils Copilot non tracés en mode debug : err=%v trace=%q", err, trace.String())
		}
	})
}
