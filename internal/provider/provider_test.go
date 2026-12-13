package provider

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestUnknownProvider(t *testing.T) {
	if _, err := New("autre", "", nil, nil); err == nil || !strings.Contains(err.Error(), "autre") {
		t.Fatalf("fournisseur inconnu non signalé : %v", err)
	}
}

func TestOllamaCheckModel(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "test-only")
	for _, tc := range []struct {
		status int
		want   string
	}{
		{http.StatusOK, ""},
		{http.StatusNotFound, "ollama list"},
		{http.StatusInternalServerError, "HTTP 500"},
		{0, "Ollama est-il démarré"},
	} {
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			defer req.Body.Close()
			if req.Header.Get("Authorization") != "" {
				t.Fatal("Ollama ne doit pas recevoir la clé oMLX")
			}
			if req.Method != http.MethodPost || req.URL.String() != "http://127.0.0.1:11434/api/show" {
				t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
			}
			var body map[string]string
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body["model"] != "test:1" {
				t.Fatalf("requête invalide : %v (%v)", body, err)
			}
			if tc.status == 0 {
				return nil, errors.New("connexion refusée")
			}
			return &http.Response{StatusCode: tc.status, Body: http.NoBody}, nil
		})}
		provider, err := New("ollama", "", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		err = provider.CheckModel(t.Context(), "test:1")
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "test:1") {
			t.Errorf("statut %d : obtenu %v, attendu %q et le nom du modèle", tc.status, err, tc.want)
		}
	}
}

func TestOllamaChat(t *testing.T) {
	messages := []agent.Message{{Role: "user", Content: "Bonjour"}}
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if req.Method != http.MethodPost || req.URL.Path != "/api/chat" || req.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("requête inattendue : %s %s %v", req.Method, req.URL, req.Header)
		}
		var body struct {
			Messages []agent.Message `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || !slices.Equal(body.Messages, messages) {
			t.Fatalf("messages inattendus : %v (%v)", body.Messages, err)
		}
		data := `{"message":{"role":"assistant","content":"Salut"},"done":true}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	provider, err := New("ollama", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	var answer strings.Builder
	err = provider.Chat(t.Context(), "test:1", messages, &answer)
	if err != nil || answer.String() != "Salut" {
		t.Fatalf("réponse inattendue : %q (%v)", answer.String(), err)
	}
}
