package provider

import (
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
	prompt := agent.Prompt{Messages: []agent.Message{{Type: "function_call_output", Output: "extrait fictif"}}}
	if _, err := p.Chat(t.Context(), "test", prompt, io.Discard); err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("redirection non refusée : %v", err)
	}
}

func TestOMLXCheckModel(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "test-only")
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{200, `{"data":[{"id":"autre"},{"id":"local"}]}`, ""},
		{200, `{"data":[{"id":"local-2"}]}`, "introuvable"},
		{200, `{}`, "invalide"},
		{200, strings.Repeat("x", 1<<20+1), "trop volumineuse"},
		{401, ``, "OMLX_API_KEY"},
		{500, ``, "HTTP 500"},
	} {
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet || req.URL.String() != "http://127.0.0.1:8000/v1/models" || req.Header.Get("Authorization") != "Bearer test-only" {
				t.Fatal("requête de catalogue oMLX incorrecte")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		provider, err := New("omlx", "", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		err = provider.CheckModel(t.Context(), "local")
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("attendu %q, obtenu %v", tc.want, err)
		}
	}
}
