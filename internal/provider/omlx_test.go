package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestOMLX(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "test-only")
	messages := []agent.Message{
		{Role: "user", Content: "Q1"},
		{Role: "assistant", Content: "R1"},
		{Role: "user", Content: "Q2"},
	}
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if req.URL.Host != "127.0.0.1:8000" || req.Header.Get("Authorization") != "Bearer test-only" {
			t.Fatal("adresse ou autorisation oMLX incorrecte")
		}
		var data string
		switch req.Method + " " + req.URL.Path {
		case "GET /v1/models":
			data = `{"data":[{"id":"autre"},{"id":"local"}]}`
		case "POST /v1/chat/completions":
			var body struct {
				Model    string          `json:"model"`
				Messages []agent.Message `json:"messages"`
				Stream   *bool           `json:"stream"`
			}
			decoder := json.NewDecoder(req.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Model != "local" || body.Stream == nil || *body.Stream || !slices.Equal(body.Messages, messages) {
				t.Fatalf("requête oMLX incorrecte : %+v", body)
			}
			data = `{"choices":[{"message":{"role":"assistant","content":" R2 "},"finish_reason":"stop"}]}`
		default:
			t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	provider, err := New("omlx", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.CheckModel(t.Context(), "local"); err != nil {
		t.Fatal(err)
	}
	var answer strings.Builder
	err = provider.Chat(t.Context(), "local", messages, &answer)
	if err != nil || answer.String() != "R2" {
		t.Fatalf("réponse inattendue : %q (%v)", answer.String(), err)
	}
}

func TestOMLXErrors(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "")
	for _, tc := range []struct {
		chat   bool
		status int
		body   string
		want   string
	}{
		{false, 200, `{"data":[{"id":"local-2"}]}`, "introuvable"},
		{false, 200, `{}`, "invalide"},
		{false, 401, ``, "OMLX_API_KEY"},
		{false, 500, ``, "HTTP 500"},
		{true, 200, `{"choices":[]}`, "sans résultat"},
		{true, 200, `{"choices":[{"finish_reason":"length"}]}`, "incomplète"},
		{true, 200, `{"choices":[{"finish_reason":"stop","message":{"role":"user","content":"test"}}]}`, "invalide"},
		{true, 200, `{`, "décoder"},
		{true, 200, strings.Repeat("x", 1<<20+1), "trop volumineuse"},
	} {
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			defer req.Body.Close()
			if req.Header.Get("Authorization") != "" {
				t.Fatal("autorisation inattendue sans clé")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		provider, err := New("omlx", "", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.chat {
			err = provider.Chat(t.Context(), "local", []agent.Message{{Role: "user", Content: "Q"}}, io.Discard)
		} else {
			err = provider.CheckModel(t.Context(), "local")
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("attendu %q, obtenu %v", tc.want, err)
		}
	}
}
