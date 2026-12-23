package provider

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestOllamaReadDisabledWithTrace(t *testing.T) {
	var trace strings.Builder
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/show" {
			t.Fatalf("requête inattendue : %s", r.URL.Path)
		}
		body := io.NopCloser(strings.NewReader(`{"capabilities":["tools"]}`))
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})}
	p := ollama{localAPI{baseURL: "http://test", client: client, trace: func(format string, args ...any) {
		fmt.Fprintf(&trace, format, args...)
	}}}
	if caps, err := p.CheckModel(t.Context(), "test"); err != nil || caps.Tools != agent.ToolsSupported {
		t.Fatalf("la trace ne change pas les capacités du modèle : %+v (%v)", caps, err)
	}
	prompt := agent.Prompt{Messages: []agent.Message{{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{{Output: "marqueur fictif"}}}}}}
	if _, err := p.Chat(t.Context(), "test", prompt, io.Discard); err == nil || strings.Contains(trace.String(), "marqueur fictif") {
		t.Fatalf("extrait transmis ou tracé : %v, %s", err, trace.String())
	}
}

func TestOllamaDoesNotRedirectRead(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "ollama.example" || r.URL.Path != "/v1/responses" {
			t.Fatalf("requête redirigée : %s", r.URL)
		}
		return &http.Response{
			StatusCode: http.StatusTemporaryRedirect,
			Header:     http.Header{"Location": {"http://ailleurs.example/v1/responses"}},
			Body:       http.NoBody,
		}, nil
	})}
	p := ollama{localAPI{baseURL: "http://ollama.example", client: client}}
	prompt := agent.Prompt{Messages: []agent.Message{{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{{Output: "marqueur fictif"}}}}}}
	if _, err := p.Chat(t.Context(), "test", prompt, io.Discard); err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("redirection non refusée : %v", err)
	}
}
