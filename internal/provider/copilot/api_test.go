package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
	"github.com/necsus/maki/internal/version"
)

const (
	models = `{"data":[
		{"id":"exact","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/chat/completions","/v1/messages","/responses"]},
		{"id":"off","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/responses"],"policy":{"state":"disabled"}},
		{"id":"ask","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/responses"],"policy":{"state":"unconfigured"}},
		{"id":"gemini","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/chat/completions"]},
		{"id":"kimi","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/chat/completions"]},
		{"id":"claude","capabilities":{"type":"chat","limits":{"max_output_tokens":2048}},"model_picker_enabled":true,"supported_endpoints":["/chat/completions","/v1/messages"]},
		{"id":"nonstream","capabilities":{"type":"chat","supports":{"streaming":false}},"model_picker_enabled":true,"supported_endpoints":["/chat/completions"]},
		{"id":"unknown","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/other"]},
		{"id":"auto","capabilities":{"type":"chat"},"model_picker_enabled":true,"supported_endpoints":["/responses"]},
		{"id":"decision","capabilities":{"type":"decisions"},"model_picker_enabled":true,"supported_endpoints":["/responses"]}
	]}`
	delta     = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"R\"}\n\n"
	completed = `data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":3,"input_tokens_details":{"cached_tokens":0}}}}` + "\n\n"
)

func connected(t *testing.T, fn transport) *Provider {
	t.Helper()
	p := testProvider(t, fn)
	p.access = access{token: "private-token", baseURL: "https://api.individual.githubcopilot.com", expires: time.Now().Add(time.Hour)}
	return p
}

func TestEditorVersion(t *testing.T) {
	previous := version.Tag
	t.Cleanup(func() { version.Tag = previous })
	p := connected(t, func(r *http.Request) (*http.Response, error) {
		checkClientIdentity(t, r)
		return reply(200, models)
	})
	for _, tag := range []string{"dev", "v1.2.3"} {
		version.Tag = tag
		if _, err := p.ListModels(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func checkClientIdentity(t *testing.T, r *http.Request) {
	t.Helper()
	if r.UserAgent() != "Maki/"+version.Tag || r.Header.Get("Editor-Version") != "vscode/1.107.0" {
		t.Fatalf("User-Agent ou Editor-Version incorrect sur %s pour %s", r.URL.Path, version.Tag)
	}
	if r.Header.Values("Copilot-Integration-Id") != nil {
		t.Fatalf("identifiant d’intégration inattendu sur %s", r.URL.Path)
	}
}

func TestCatalogWithoutGeneration(t *testing.T) {
	body := models
	p := connected(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Path != "/models" {
			t.Fatalf("appel inattendu : %v", r.URL)
		}
		return reply(200, body)
	})
	if ids, err := p.ListModels(t.Context()); err != nil || !slices.Equal(ids, []string{"exact", "gemini", "kimi", "claude"}) {
		t.Fatalf("%v, %v", ids, err)
	}
	if _, err := p.Chat(t.Context(), "gemini", agent.Prompt{}, io.Discard); err == nil {
		t.Fatal("le catalogue seul ne vérifie pas le modèle")
	}
	if _, err := p.CheckModel(t.Context(), "Exact"); err == nil || !strings.Contains(err.Error(), "exact") {
		t.Fatal(err)
	}
	body = `{"data":[{"id":"enabled","capabilities":{"type":"chat","supports":{"tool_calls":true}},"policy":{"state":"enabled"},"supported_endpoints":["/responses"]}]}`
	if caps, err := p.CheckModel(t.Context(), "enabled"); err != nil || caps.Tools != agent.ToolsSupported {
		t.Fatalf("capacités Copilot : %+v (%v)", caps, err)
	}
	p.access.baseURL = "https://api.business.githubcopilot.com"
	if _, err := p.CheckModel(t.Context(), "enabled"); err == nil || !strings.Contains(err.Error(), "no compatible GitHub Copilot chat models") {
		t.Fatal(err)
	}
	body = `{"data":null}`
	if _, err := p.ListModels(t.Context()); err == nil {
		t.Fatal("catalogue absent accepté")
	}
}

func TestCatalogBadRequest(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"error":{"code":"invalid_integration_id","message":"private-value"}}`, "Copilot-Integration-Id"},
		{"missing Editor-Version header for IDE auth: private-value", "Editor-Version"},
		{`{"message":"invalid apiVersion: private-value"}`, "X-GitHub-Api-Version"},
		{"private-value: Editor-Plugin-Version and Editor-Version", "Editor-Version, Editor-Plugin-Version"},
		{"private-value\x1b[2J", "unrecognized reason"},
		{strings.Repeat("x", 16<<10) + "Editor-Version", "unrecognized reason"},
	} {
		var trace strings.Builder
		calls := 0
		p := connected(t, func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "GET" || r.URL.Path != "/models" {
				t.Fatalf("appel inattendu : %v", r.URL)
			}
			return reply(http.StatusBadRequest, tc.body)
		})
		p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
		_, err := p.CheckModel(t.Context(), "?")
		if calls != 1 || err == nil || !strings.Contains(err.Error(), "HTTP 400") || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%d appels, attendu %q : %v", calls, tc.want, err)
		}
		if output := trace.String() + err.Error(); strings.Contains(output, "private-") || strings.Contains(output, "\x1b") {
			t.Fatal("contenu sensible dans le diagnostic")
		}
	}
}

func TestConversationAndScripts(t *testing.T) {
	var requests []responses.Request
	var trace strings.Builder
	p := connected(t, func(r *http.Request) (*http.Response, error) {
		checkClientIdentity(t, r)
		if r.URL.Path == "/models" {
			return reply(200, models)
		}
		if r.Header.Get("X-Initiator") != "user" {
			t.Fatal("initiateur incorrect")
		}
		if r.Method != "POST" || r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer private-token" || r.Header.Get("Accept") != "text/event-stream" {
			t.Fatal("requête inattendue")
		}
		var request responses.Request
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, request)
		return reply(200, delta+completed)
	})
	p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
	a, err := agent.New(t.Context(), p, "exact")
	if err != nil {
		t.Fatal(err)
	}
	var current *agent.Conversation
	for i, q := range []string{"Q1", "Q2", "Q3", "S1", "S2"} {
		switch i {
		case 0, 2:
			current = &agent.Conversation{}
		case 3:
			current = nil
		}
		var out strings.Builder
		current, err = a.Ask(t.Context(), current, q, &out)
		if err != nil || out.String() != "R" {
			t.Fatalf("%s : %v", q, err)
		}
		if len(requests) != i+1 {
			t.Fatal("nombre d’envois incorrect")
		}
		req := requests[i]
		want := []responses.InputItem{{Role: "user", Content: q}}
		if i == 1 {
			want = append([]responses.InputItem{{Role: "user", Content: "Q1"}, {Role: "assistant", Content: "R"}}, want...)
		}
		if req.Model != "exact" || !req.Stream || req.Store == nil || *req.Store || len(req.Tools) != 0 || !slices.Equal(req.Input, want) {
			t.Fatalf("envoi incorrect : %+v", req)
		}
		if i >= 3 {
			if current != nil || req.Instructions != "" {
				t.Fatal("historique ou instruction du script")
			}
		} else if req.Instructions != agent.SystemInstructions || current == nil || current.Usage.Output != nil || current.Usage.Cached == nil || *current.Usage.Cached != 0 {
			t.Fatal("instruction ou mesures incorrectes")
		}
	}
	if strings.Contains(trace.String(), "private") || !strings.Contains(trace.String(), agent.SystemInstructions) || !strings.Contains(trace.String(), "Q2") {
		t.Fatal("traces incorrectes")
	}
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(b []byte) (int, error) { return f(b) }

func TestStreamingAndFailures(t *testing.T) {
	var out strings.Builder
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	gate := readFunc(func([]byte) (int, error) {
		if out.String() != "R" {
			t.Fatal("premier fragment non écrit")
		}
		return 0, io.EOF
	})
	stream := io.MultiReader(strings.NewReader(delta), gate, strings.NewReader(delta+completed))
	calls := 0
	p := connected(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/models" {
			return reply(200, models)
		}
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(stream)}, nil
	})
	if _, err := p.CheckModel(ctx, "exact"); err != nil {
		t.Fatal(err)
	}
	chat := func(w io.Writer) error { _, err := p.Chat(ctx, "exact", agent.Prompt{}, w); return err }
	if err := chat(&out); err != nil || out.String() != "RR" {
		t.Fatal(err)
	}
	stream = strings.NewReader(delta)
	if err := chat(io.Discard); err == nil {
		t.Fatal("flux tronqué accepté")
	}
	stream = strings.NewReader(delta + `data: {"type":"error","code":"quota_exceeded","message":"private"}` + "\n\n")
	if err := chat(io.Discard); err == nil || !strings.Contains(err.Error(), "quota") || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	stream = strings.NewReader(delta + completed)
	if err := chat(w); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	stream = io.MultiReader(strings.NewReader(delta), readFunc(func([]byte) (int, error) { cancel(); return 0, io.EOF }))
	if err := chat(io.Discard); !errors.Is(err, context.Canceled) || calls != 5 {
		t.Fatalf("%d appels : %v", calls, err)
	}
}
