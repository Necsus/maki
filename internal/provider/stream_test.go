package provider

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

	"github.com/necsus/maki/internal/agent"
)

const (
	first = `data: {"type":"response.output_text.delta","delta":" Bon"}` + "\n\n"
	last  = `data: {"type":"response.output_text.delta","delta":" jour\n"}` + "\n\n" +
		`data: {"type":"response.completed","response":{"status":"completed","metadata":"confidentiel"}}` + "\n\n"
)

// Le transport ne livre la suite du flux qu’après inspection de la sortie.
type streamBody struct {
	io.Reader
	next   func() io.Reader
	closed bool
}

func (b *streamBody) Read(buf []byte) (int, error) {
	n, err := b.Reader.Read(buf)
	if err == io.EOF && b.next != nil {
		b.Reader = b.next()
		b.next = nil
		return b.Reader.Read(buf)
	}
	return n, err
}

func (b *streamBody) Close() error {
	b.closed = true
	return nil
}

func TestLocalChat(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "ignored-environment-key")
	messages := []agent.Message{{Role: "user", Content: "Q"}}
	for _, tc := range []struct{ name, host, auth string }{
		{"ollama", "127.0.0.1:11434", ""},
		{"omlx", "127.0.0.1:8000", "Bearer test-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var answer, trace strings.Builder
			body := &streamBody{Reader: strings.NewReader(first), next: func() io.Reader {
				if answer.String() != " Bon" || !strings.Contains(trace.String(), `delta=" Bon"`) {
					t.Fatal("premier fragment non transmis ou non tracé avant la suite")
				}
				return strings.NewReader(last)
			}}
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				if req.Method != http.MethodPost || req.URL.String() != "http://"+tc.host+"/v1/responses" || req.Header.Get("Authorization") != tc.auth {
					t.Fatal("destination ou autorisation incorrecte")
				}
				if req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "text/event-stream" {
					t.Fatal("types HTTP incorrects")
				}
				var payload struct {
					Model  string          `json:"model"`
					Input  []agent.Message `json:"input"`
					Stream bool            `json:"stream"`
					Store  *bool           `json:"store"`
					Think  *bool           `json:"think"`
				}
				decoder := json.NewDecoder(req.Body)
				decoder.DisallowUnknownFields()
				if err := decoder.Decode(&payload); err != nil || payload.Model != "local" || !payload.Stream || !slices.Equal(payload.Input, messages) {
					t.Fatal("requête Responses invalide")
				}
				if tc.name == "ollama" && (payload.Think != nil || payload.Store != nil) {
					t.Fatal("Ollama ne doit envoyer ni think ni store par défaut")
				}
				if tc.name == "omlx" && (payload.Store == nil || *payload.Store || payload.Think != nil) {
					t.Fatal("oMLX attend store: false sans think")
				}
				return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
			})}
			key := ""
			if tc.name == "omlx" {
				key = "test-only"
			}
			p, err := New(tc.name, "", key, client, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Chat(t.Context(), "local", agent.Prompt{Messages: messages}, &answer)
			if err != nil || !body.closed || answer.String() != " Bon jour\n" {
				t.Fatalf("texte %q, corps fermé %t, erreur %v", answer.String(), body.closed, err)
			}
			log := trace.String()
			if !strings.Contains(log, `<<< SSE "response.completed"`) || strings.Contains(log, "test-only") || strings.Contains(log, "confidentiel") || strings.Contains(log, "Authorization") {
				t.Fatal("trace incomplète ou sensible")
			}
		})
	}
}

func TestLocalChatErrors(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "ignored-environment-key")
	for _, name := range []string{"ollama", "omlx"} {
		for _, tc := range []struct {
			status             int
			stream, want, text string
		}{
			{404, "confidentiel", "HTTP 404", ""},
			{401, "confidentiel", "401", ""},
			{200, "data: {\"type\":\"error\",\"message\":\"confidentiel\"}\n\n", "failed", ""},
			{200, first, "interrupted", " Bon"},
			{200, first + "data: {\"type\":\"response.incomplete\"}\n\n", "incomplete", " Bon"},
		} {
			body := &streamBody{Reader: strings.NewReader(tc.stream)}
			calls := 0
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				calls++
				if req.Header.Get("Authorization") != "" {
					t.Fatal("autorisation inattendue sans clé")
				}
				return &http.Response{StatusCode: tc.status, Body: body}, nil
			})}
			p, err := New(name, "", "", client, nil)
			if err != nil {
				t.Fatal(err)
			}
			var answer strings.Builder
			_, err = p.Chat(t.Context(), "local", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, &answer)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "confidentiel") || answer.String() != tc.text || !body.closed || calls != 1 {
				t.Errorf("%s : attendu %s, reçu %v, texte %q, fermé %t, appels %d", name, tc.want, err, answer.String(), body.closed, calls)
			}
		}
	}
}

func TestCancelLocalChat(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "ignored-environment-key")
	for _, name := range []string{"ollama", "omlx"} {
		ctx, cancel := context.WithCancel(t.Context())
		body := &streamBody{Reader: strings.NewReader(first), next: func() io.Reader {
			cancel()
			return strings.NewReader(last)
		}}
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			defer req.Body.Close()
			return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
		})}
		p, err := New(name, "", "", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		var answer strings.Builder
		_, err = p.Chat(ctx, "local", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, &answer)
		cancel()
		if !errors.Is(err, context.Canceled) || !body.closed || answer.String() != " Bon" {
			t.Errorf("%s : annulation incorrecte : texte %q, corps fermé %t, erreur %v", name, answer.String(), body.closed, err)
		}
	}
}
