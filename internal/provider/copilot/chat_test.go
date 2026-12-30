package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
)

const (
	chatText     = `data: {"choices":[{"index":0,"delta":{"content":"R","reasoning_content":"private-thinking"}}]}` + "\n\n"
	chatStop     = `data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n"
	chatUsage    = `data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":7}}}` + "\n\n"
	chatDone     = "data: [DONE]\n\n"
	messageStart = `event: message_start
data: {"type":"message_start","message":{"usage":{"input_tokens":3,"cache_creation_input_tokens":2,"cache_read_input_tokens":7,"output_tokens":1}}}

data: {"type":"ping"}

data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"private-thinking"}}

data: {"type":"content_block_stop","index":0}

data: {"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}

`
	messageText   = `data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"R"}}` + "\n\n"
	blockStop     = `data: {"type":"content_block_stop","index":1}` + "\n\n"
	messageFinish = `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}` + "\n\n"
	messageStop   = `data: {"type":"message_stop"}` + "\n\n"
)

func TestRouteFollowsCatalogNotName(t *testing.T) {
	body := `{"data":[{"id":"claude","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/chat/completions"]}]}`
	var calls int
	p := connected(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/models" {
			return reply(200, body)
		}
		calls++
		if r.URL.Path != "/chat/completions" {
			t.Fatalf("route modifiée : %s", r.URL.Path)
		}
		return reply(200, chatText+chatStop+chatDone)
	})
	a, err := agent.New(t.Context(), p, "claude")
	if err != nil {
		t.Fatal(err)
	}
	body = models
	if _, err := p.ListModels(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Ask(t.Context(), nil, "Q", io.Discard); err != nil || calls != 1 {
		t.Fatalf("%d appels : %v", calls, err)
	}
}

func TestCopilotProtocols(t *testing.T) {
	for _, tc := range []struct{ model, path, first, last string }{
		{"gemini", "/chat/completions", chatText, chatText + chatStop + chatUsage + chatDone},
		{"kimi", "/chat/completions", chatText, chatText + chatStop + chatUsage + chatDone},
		{"claude", "/v1/messages", messageStart + messageText, messageText + blockStop + messageFinish + messageStop},
	} {
		t.Run(tc.model, func(t *testing.T) {
			var trace, out, reasoning strings.Builder
			var want []agent.Message
			var interactive bool
			var calls, catalogs int
			p := connected(t, func(r *http.Request) (*http.Response, error) {
				checkClientIdentity(t, r)
				if r.URL.Path == "/models" {
					catalogs++
					return reply(200, models)
				}
				calls++
				if r.URL.Path != tc.path || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer private-token" || r.Header.Get("Accept") != "text/event-stream" {
					t.Fatalf("envoi inattendu : %s %s", r.Method, r.URL)
				}
				checkPrompt(t, r, tc.model, want, interactive)
				gate := readFunc(func([]byte) (int, error) {
					if out.String() != "R" {
						t.Fatalf("premier fragment non livré : %q", out.String())
					}
					return 0, io.EOF
				})
				body := io.MultiReader(strings.NewReader(tc.first), gate, strings.NewReader(tc.last))
				return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
			})
			p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
			a, err := agent.New(t.Context(), p, tc.model)
			if err != nil {
				t.Fatal(err)
			}
			var current *agent.Conversation
			for i, q := range []string{"Q1", "Q2", "après clear", "script A", "script B"} {
				interactive = i < 3
				switch i {
				case 0, 2:
					current = &agent.Conversation{}
				case 3:
					current = nil
				}
				want = []agent.Message{{Role: "user", Content: q}}
				if i == 1 {
					want = append([]agent.Message{{Role: "user", Content: "Q1"}, {Role: "assistant", Content: "RR"}}, want...)
				}
				out.Reset()
				reasoning.Reset()
				ctx := agent.ObserveReasoning(t.Context(), func(fragment string) error {
					reasoning.WriteString(fragment)
					return nil
				})
				current, err = a.Ask(ctx, current, q, &out)
				wantReasoning := "private-thinkingprivate-thinking"
				if tc.path == "/v1/messages" {
					wantReasoning = "private-thinking"
				}
				if err != nil || out.String() != "RR" || reasoning.String() != wantReasoning || calls != i+1 || catalogs != 1 {
					t.Fatalf("%s : %q, réflexion %q, %d générations, %d catalogues, %v", q, out.String(), reasoning.String(), calls, catalogs, err)
				}
				if !interactive {
					if current != nil {
						t.Fatal("historique de script")
					}
					continue
				}
				u := current.Usage
				if u.Input == nil || *u.Input != 12 || u.Cached == nil || *u.Cached != 7 || u.Output == nil || *u.Output != 2 {
					t.Fatalf("mesures : %+v", u)
				}
			}
			if strings.Contains(trace.String(), "private-") || !strings.Contains(trace.String(), tc.path) || !strings.Contains(trace.String(), `delta="R"`) {
				t.Fatal("traces de conversation incorrectes")
			}
		})
	}
}

func checkPrompt(t *testing.T, r *http.Request, model string, want []agent.Message, interactive bool) {
	t.Helper()
	var payload struct {
		Model     string          `json:"model"`
		System    *string         `json:"system"`
		Messages  []agent.Message `json:"messages"`
		Stream    bool            `json:"stream"`
		Options   map[string]bool `json:"stream_options"`
		MaxTokens int             `json:"max_tokens"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Model != model || !payload.Stream {
		t.Fatal("modèle ou streaming incorrect")
	}
	if r.URL.Path == "/v1/messages" {
		if payload.Options != nil || payload.MaxTokens != 2048 || r.Header.Get("Anthropic-Version") != "2023-06-01" {
			t.Fatal("options Messages incorrectes")
		}
		if interactive != (payload.System != nil) || interactive && *payload.System != agent.SystemInstructions {
			t.Fatal("instructions Messages incorrectes")
		}
	} else {
		if !payload.Options["include_usage"] || payload.System != nil || payload.MaxTokens != 0 || r.Header.Get("Anthropic-Version") != "" {
			t.Fatal("options Chat Completions incorrectes")
		}
		if interactive {
			want = append([]agent.Message{{Role: "system", Content: agent.SystemInstructions}}, want...)
		}
	}
	if !slices.Equal(payload.Messages, want) {
		t.Fatalf("messages : %+v ; attendu %+v", payload.Messages, want)
	}
}

func TestProtocolFailureDoesNotCommitOrRetry(t *testing.T) {
	for _, tc := range []struct{ name, model, stream, problem string }{
		{"sans DONE", "gemini", chatText + chatStop, "interrupted"},
		{"sans motif", "kimi", chatText + chatDone, "incomplete"},
		{"longueur", "kimi", chatText + strings.Replace(chatStop, `"stop"`, `"length"`, 1) + chatDone, "incomplete"},
		{"quota", "gemini", chatText + `data: {"error":{"code":"quota_exceeded","message":"private-error"}}` + "\n\n", "quota"},
		{"outil", "kimi", chatText + `data: {"choices":[{"delta":{"tool_calls":[{}]}}]}` + "\n\n", "tool"},
		{"sans message_stop", "claude", messageStart + messageText + blockStop + messageFinish, "interrupted"},
		{"sans end_turn", "claude", messageStart + messageText + blockStop + messageStop, "incomplete"},
		{"max_tokens", "claude", messageStart + messageText + blockStop + strings.Replace(messageFinish, "end_turn", "max_tokens", 1) + messageStop, "incomplete"},
		{"quota Messages", "claude", messageStart + messageText + `data: {"type":"error","error":{"type":"rate_limit_error","message":"private-error"}}` + "\n\n", "quota"},
		{"bloc mal fermé", "claude", messageStart + messageText + messageFinish + messageStop, "invalid"},
		{"outil Messages", "claude", messageStart + messageText + blockStop + `data: {"type":"content_block_start","index":2,"content_block":{"type":"tool_use"}}` + "\n\n", "tool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			p := connected(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/models" {
					return reply(200, models)
				}
				calls++
				return reply(200, tc.stream)
			})
			a, err := agent.New(t.Context(), p, tc.model)
			if err != nil {
				t.Fatal(err)
			}
			var trace, out strings.Builder
			p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
			prev := &agent.Conversation{}
			next, err := a.Ask(t.Context(), prev, "Q", &out)
			if err == nil || !strings.Contains(err.Error(), tc.problem) || strings.Contains(trace.String()+err.Error(), "private-") {
				t.Fatalf("erreur : %v", err)
			}
			if calls != 1 || out.String() != "R" || next != nil || len(prev.Messages) != 0 {
				t.Fatal("tour partiel rejoué ou conservé")
			}
		})
	}
}

func TestProtocolInterruption(t *testing.T) {
	for _, tc := range []struct{ model, first string }{{"gemini", chatText}, {"claude", messageStart + messageText}} {
		t.Run(tc.model, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			p := connected(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/models" {
					return reply(200, models)
				}
				stream := io.MultiReader(strings.NewReader(tc.first), readFunc(func([]byte) (int, error) { cancel(); return 0, io.EOF }))
				return &http.Response{StatusCode: 200, Body: io.NopCloser(stream)}, nil
			})
			if caps, err := p.CheckModel(ctx, tc.model); err != nil || caps.Tools != agent.ToolsUnknown {
				t.Fatalf("capacités de %s : %+v (%v)", tc.model, caps, err)
			}
			r, w := io.Pipe()
			r.Close()
			defer w.Close()
			if _, err := p.Chat(ctx, tc.model, agent.Prompt{}, w); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatal(err)
			}
			if _, err := p.Chat(ctx, tc.model, agent.Prompt{}, io.Discard); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestCopilotKeepsUsageWhenStreamBreaks(t *testing.T) {
	p := &Provider{}
	completions := `data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":0,"prompt_tokens_details":{"cached_tokens":4,"cache_write_tokens":3}}}` + "\n\n"
	messages := `data: {"type":"message_start","message":{"usage":{"input_tokens":5,"output_tokens":1,"cache_read_input_tokens":4,"cache_creation_input_tokens":3}}}` + "\n\n"
	for _, tc := range []struct {
		name, stream string
		read         func(*responses.SSEStream) (agent.Usage, error)
		output       int
	}{{"completions", completions, p.readCompletions, 0}, {"messages", messages, p.readMessages, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			u, err := tc.read(responses.NewSSEStream(t.Context(), strings.NewReader(tc.stream), io.Discard))
			if err == nil || u.Input == nil || *u.Input != 12 || u.Cached == nil || *u.Cached != 4 ||
				u.CacheWrite == nil || *u.CacheWrite != 3 || u.Output == nil || *u.Output != tc.output {
				t.Fatalf("mesures perdues : %+v (%v)", u, err)
			}
		})
	}
}

func TestProtocolUsage(t *testing.T) {
	u := completionsUsage(json.RawMessage(`{"prompt_tokens":0,"completion_tokens":-1,"prompt_tokens_details":{"cached_tokens":1}}`))
	if u.Input == nil || *u.Input != 0 || u.Output != nil || u.Cached != nil {
		t.Fatal("mesures Chat Completions invalides")
	}
	var m messagesUsage
	m.update(json.RawMessage(`{"input_tokens":0,"cache_read_input_tokens":0}`))
	u = m.usage()
	if u.Input == nil || *u.Input != 0 || u.Cached == nil || *u.Cached != 0 || u.Output != nil {
		t.Fatal("mesures Messages invalides")
	}
	m.update(json.RawMessage(fmt.Sprintf(`{"input_tokens":%d,"cache_creation_input_tokens":1}`, math.MaxInt)))
	if m.usage().Input != nil {
		t.Fatal("dépassement du compteur d’entrée")
	}
}
