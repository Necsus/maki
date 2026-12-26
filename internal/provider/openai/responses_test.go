package openai

import (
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
)

const fragment = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Bon\"}\n\n"

func TestChatGPT(t *testing.T) {
	p := testProvider(t)
	var trace strings.Builder
	p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
	simulateLogin(t, p, nil, testScopes)
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	if trace.Len() != 0 {
		t.Fatal("la connexion OAuth ne doit produire aucune trace HTTP")
	}
	messages := []agent.Message{{Role: "user", Content: "question privée"}}
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != "api.openai.com" || r.Header.Get("Authorization") != "Bearer test-access" {
			t.Fatal("destination ou autorisation incorrecte")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/models":
			return reply(200, `{"models":[{"slug":"visible","visibility":"list"},{"slug":"privé","visibility":"hide"}]}`)
		case "POST /v1/responses":
			if r.Header.Get("Accept") != "text/event-stream" || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("types HTTP incorrects")
			}
			var body struct {
				Model  string          `json:"model"`
				Input  []agent.Message `json:"input"`
				Store  *bool           `json:"store"`
				Stream bool            `json:"stream"`
			}
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&body); err != nil || body.Model != "visible" || !slices.Equal(messages, body.Input) || !body.Stream || body.Store == nil || *body.Store {
				t.Fatal("contrat Responses incorrect")
			}
			if !strings.Contains(trace.String(), `"content": "question privée"`) {
				t.Fatal("la requête doit être tracée avant l’envoi")
			}
			return reply(200, fragment+"event: response.output_text.delta\r\ndata: {\"type\":\"response.output_text.delta\",\r\ndata: \"delta\":\"jour\"}\r\n\r\ndata: {\"type\":\"response.completed\",\"response\":{\"metadata\":\"test-access\"}}\n\n")
		default:
			t.Fatal("route inattendue")
			return nil, nil
		}
	})
	if models, err := p.ListModels(t.Context()); err != nil || !slices.Equal(models, []string{"visible"}) {
		t.Fatalf("modèles visibles : %v, erreur : %v", models, err)
	}
	if _, err := p.CheckModel(t.Context(), "absent"); err == nil || !strings.Contains(err.Error(), "visible") || strings.Contains(err.Error(), "privé") {
		t.Fatalf("catalogue incorrect : %v", err)
	}
	if caps, err := p.CheckModel(t.Context(), "visible"); err != nil || caps.Tools != agent.ToolsSupported {
		t.Fatalf("capacités ChatGPT : %+v (%v)", caps, err)
	}
	var answer strings.Builder
	_, err := p.Chat(t.Context(), "visible", agent.Prompt{Messages: messages}, &answer)
	if answer.String() != "Bonjour" || err != nil {
		t.Fatalf("réponse %q, erreur %v", answer.String(), err)
	}
	log := trace.String()
	for _, forbidden := range []string{"Authorization", "Bearer", "test-access", "test-refresh", "test-code", "auth.openai.com", `"visibility"`} {
		if strings.Contains(log, forbidden) {
			t.Fatal("information sensible ou catalogue dans les traces OpenAI")
		}
	}
	for _, expected := range []string{
		">>> GET https://api.openai.com/v1/models", "<<< HTTP 200 OK",
		">>> POST https://api.openai.com/v1/responses", `"model": "visible"`, `"input": [`,
		`"content": "question privée"`, `"store": false`, `"stream": true`, "<<< HTTP 200 OK",
		`<<< SSE "response.output_text.delta" delta="Bon"`,
		`<<< SSE "response.output_text.delta" delta="jour"`,
		`<<< SSE "response.completed"`,
	} {
		_, rest, found := strings.Cut(log, expected)
		if !found {
			t.Fatalf("trace absente ou dans le mauvais ordre : %s", expected)
		}
		log = rest
	}
}

func TestStreamTraceExcludesRawErrors(t *testing.T) {
	var trace strings.Builder
	p := connectedProvider(t)
	p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
	stream := fragment + `data: {"type":"response.failed","response":{"error":{"message":"test-access"}}}` + "\n\n"
	var text strings.Builder
	err := chatStream(t, p, strings.NewReader(stream), &text)
	if text.String() != "Bon" || err == nil || !strings.Contains(trace.String(), "response.failed") || strings.Contains(trace.String(), "test-access") {
		t.Fatal("une erreur SSE après un fragment doit être signalée sans exposer son contenu")
	}
}

func TestIncompleteStreams(t *testing.T) {
	p := connectedProvider(t)
	for _, tc := range []struct{ event, want string }{
		{"", "interrupted"},
		{`{"type":"response.incomplete"}`, "incomplete"},
		{`{"type":"response.failed","response":{"error":{"code":"subscription_sharing_usage_limit_exceeded"}}}`, "limit"},
		{`{"type":"error","code":"subscription_sharing_usage_unavailable"}`, "unavailable"},
		{`not-json`, "invalid"},
	} {
		stream := fragment
		if tc.event != "" {
			stream += "data: " + tc.event + "\n\n"
		}
		var text strings.Builder
		err := chatStream(t, p, strings.NewReader(stream), &text)
		if text.String() != "Bon" || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("attendu %s après le premier fragment, reçu %q (%v)", tc.want, text.String(), err)
		}
	}
}

func TestRemoteErrors(t *testing.T) {
	p := testProvider(t)
	var trace strings.Builder
	p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
	simulateLogin(t, p, nil, testScopes)
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{401, 403, 429, 503} {
		p.client.Transport = transport(func(*http.Request) (*http.Response, error) {
			return reply(status, `{"detail":"test-access"}`)
		})
		if _, err := p.CheckModel(t.Context(), "test"); err == nil || strings.Contains(err.Error(), "test-access") || strings.Contains(trace.String(), "test-access") {
			t.Fatalf("erreur HTTP %d ignorée ou sensible", status)
		}
	}
	p.client.Transport = transport(func(*http.Request) (*http.Response, error) { return reply(400, "") })
	if err := p.Logout(t.Context()); err == nil || !strings.Contains(err.Error(), "unconfirmed") {
		t.Fatal("échec de révocation non signalé")
	}
	if _, err := p.token(t.Context(), false); !errors.Is(err, errExpired) {
		t.Fatal("jetons locaux conservés")
	}
}

func TestRefreshRecovery(t *testing.T) {
	p := testProvider(t)
	simulateLogin(t, p, nil, testScopes)
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := p.withProfile(func(v *vault, s *profile) error {
		s.Expires = time.Now()
		return v.save()
	}); err != nil {
		t.Fatal(err)
	}
	p.client.Transport = transport(func(*http.Request) (*http.Response, error) { return reply(503, `{}`) })
	if _, err := p.token(t.Context(), false); err == nil || errors.Is(err, errExpired) {
		t.Fatal("indisponibilité temporaire mal gérée")
	}
	p.client.Transport = transport(func(*http.Request) (*http.Response, error) { return reply(400, `{"error":"invalid_grant"}`) })
	if _, err := p.token(t.Context(), false); !errors.Is(err, errExpired) {
		t.Fatal("expiration non signalée")
	}
	simulateLogin(t, p, nil, testScopes)
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestChatGPTToolsAndDebug(t *testing.T) {
	const call = `data: {"type":"response.completed","response":{"usage":{"input_tokens":15,"output_tokens":5},"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"echo","status":"completed","arguments":"{\"word\":\"abricot\"}"}]}}` + "\n\n"
	tool := agent.ToolDefinition{Name: "echo", Description: "Répète un mot.", Parameters: map[string]agent.ToolParameter{"word": {Type: "string"}}}
	p := connectedProvider(t)
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		return reply(200, call)
	})
	usage, err := p.Chat(t.Context(), "test", agent.Prompt{Tools: []agent.ToolDefinition{tool}}, io.Discard)
	var requests *agent.ToolRequests
	if !errors.As(err, &requests) || len(requests.Calls) != 1 || requests.Calls[0].Incomplete ||
		usage.Input == nil || *usage.Input != 15 || usage.Output == nil || *usage.Output != 5 {
		t.Fatalf("appel ou mesures ChatGPT : %+v, %v", usage, err)
	}
	var trace strings.Builder
	p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
	_, err = p.Chat(t.Context(), "test", agent.Prompt{Tools: []agent.ToolDefinition{tool}}, io.Discard)
	if !errors.As(err, &requests) || len(requests.Calls) != 1 || !strings.Contains(trace.String(), `"tools"`) || !strings.Contains(trace.String(), `<<< SSE "response.completed"`) {
		t.Fatalf("outils ChatGPT non tracés en mode debug : err=%v trace=%q", err, trace.String())
	}
}
