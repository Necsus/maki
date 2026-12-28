package provider

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestOMLXDoesNotRedirectReadData(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "omlx.example" || r.URL.Path != "/v1/responses" {
			t.Fatalf("requête redirigée : %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Body: http.NoBody,
			Header: http.Header{"Location": {"http://elsewhere.example/v1/responses"}}}, nil
	})}
	p := omlx{api: localAPI{baseURL: "http://omlx.example", client: client}}
	prompt := agent.Prompt{Messages: []agent.Message{{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{{Output: "extrait fictif"}}}}}}
	if _, err := p.Chat(t.Context(), "test", prompt, io.Discard); err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("redirection non refusée : %v", err)
	}
}

func TestOMLXCheckModel(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "ignored-environment-key")
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{200, `{"data":[{"id":"autre"},{"id":"local"}]}`, ""},
		{200, `{"data":[{"id":"local-2"}]}`, "not found"},
		{200, `{}`, "invalid"},
		{200, strings.Repeat("x", 1<<20+1), "too large"},
		{401, ``, "access denied"},
		{500, ``, "HTTP 500"},
	} {
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet || req.URL.String() != "http://127.0.0.1:8000/v1/models" || req.Header.Get("Authorization") != "Bearer test-only" {
				t.Fatal("requête de catalogue oMLX incorrecte")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		provider, err := New("omlx", "", "test-only", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		caps, err := provider.CheckModel(t.Context(), "local")
		if tc.want == "" {
			if err != nil || caps.Tools != agent.ToolsSupported {
				t.Fatalf("capacités oMLX : %+v (%v)", caps, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("attendu %q, obtenu %v", tc.want, err)
		}
	}
}

func TestOMLXToolsAndDebug(t *testing.T) {
	const call = `data: {"type":"response.completed","response":{"usage":{"input_tokens":12,"output_tokens":4},"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"echo","status":"completed","arguments":"{\"word\":\"abricot\"}"}]}}` + "\n\n"
	tool := agent.ToolDefinition{Name: "echo", Description: "Répète un mot.", Parameters: map[string]agent.ToolParameter{"word": {Type: "string"}}}
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(call))}, nil
	})}
	p := omlx{api: localAPI{baseURL: "http://omlx.example", client: client}}
	usage, err := p.Chat(t.Context(), "local", agent.Prompt{Tools: []agent.ToolDefinition{tool}}, io.Discard)
	var requests *agent.ToolRequests
	if !errors.As(err, &requests) || len(requests.Calls) != 1 || requests.Calls[0].Incomplete ||
		usage.Input == nil || *usage.Input != 12 || usage.Output == nil || *usage.Output != 4 {
		t.Fatalf("appel ou mesures oMLX : %+v, %v", usage, err)
	}
	var trace strings.Builder
	p.api.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
	_, err = p.Chat(t.Context(), "local", agent.Prompt{Tools: []agent.ToolDefinition{tool}}, io.Discard)
	if !errors.As(err, &requests) || len(requests.Calls) != 1 || !strings.Contains(trace.String(), `"tools"`) || !strings.Contains(trace.String(), `<<< SSE "response.completed"`) {
		t.Fatalf("outils oMLX non tracés en mode debug : err=%v trace=%q", err, trace.String())
	}
}
