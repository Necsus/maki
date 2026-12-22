package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/necsus/maki/internal/ui"
	"github.com/zalando/go-keyring"
)

type probeTransport func(*http.Request) (*http.Response, error)

func (fn probeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestCopilotScriptNeverStartsLogin(t *testing.T) {
	keyring.MockInit()
	t.Setenv("MAKI_COPILOT_CLIENT_ID", "maki-test")
	input, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	writer.Close()
	previous := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = previous }()
	client := &http.Client{Transport: probeTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("appel HTTP sans session")
		return nil, nil
	})}
	actions := providerActions(client, "default", nil)
	actions.ConnectCopilot = func(context.Context, io.Writer) (ui.Catalog, error) {
		t.Fatal("connexion interactive depuis un script")
		return ui.Catalog{}, nil
	}
	err = ui.Run(t.Context(), ui.SessionInfo{Provider: "copilot", Model: "exact"}, false, actions)
	if err == nil || !strings.Contains(err.Error(), "se connecter") {
		t.Fatalf("accès absent : %v", err)
	}
}

func TestLocalAvailabilityProbe(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "")
	for _, tc := range []struct {
		name, host, path, body string
		status                 int
		available              bool
	}{
		{"ollama", "127.0.0.1:11434", "/api/tags", `{"models":[{"name":"example"}]}`, http.StatusOK, true},
		{"omlx", "127.0.0.1:8000", "/v1/models", `{"data":[]}`, http.StatusOK, false},
		{"omlx", "127.0.0.1:8000", "/v1/models", `{"data":[{"id":"example"}]}`, http.StatusUnauthorized, false},
		{"openai", "", "", "", 0, false},
		{"copilot", "", "", "", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			client := &http.Client{Transport: probeTransport(func(r *http.Request) (*http.Response, error) {
				called = true
				if r.Method != http.MethodGet || r.URL.Host != tc.host || r.URL.Path != tc.path {
					t.Fatalf("unexpected probe: %s %s", r.Method, r.URL)
				}
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) > time.Second {
					t.Fatal("probe must have a one-second deadline")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			if got := localAvailable(t.Context(), client, tc.name); got != tc.available || called != (tc.name == "ollama" || tc.name == "omlx") {
				t.Fatalf("availability: %t, HTTP called: %t", got, called)
			}
		})
	}
}
