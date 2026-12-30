package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/necsus/maki/internal/settings"
	"github.com/necsus/maki/internal/ui"
	"github.com/zalando/go-keyring"
)

type probeTransport func(*http.Request) (*http.Response, error)

func (fn probeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestCopilotScriptNeverStartsLogin(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	if err := settings.SaveKey(settings.File(), "copilot-client-id", "maki-test"); err != nil {
		t.Fatal(err)
	}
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
	if err == nil || !strings.Contains(err.Error(), "sign in") {
		t.Fatalf("accès absent : %v", err)
	}
}

func TestLocalAvailabilityUsesStoredOMLXKeyOnlyWhenAccepted(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	if err := settings.SaveKey(settings.File(), "omlx", "probe-key"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status int
		want   bool
	}{
		{http.StatusOK, true},
		{http.StatusUnauthorized, false},
		{http.StatusForbidden, false},
	} {
		client := &http.Client{Transport: probeTransport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "Bearer probe-key" {
				t.Fatalf("en-tête oMLX inattendu : %q", r.Header.Get("Authorization"))
			}
			body := `{"data":[{"id":"example"}]}`
			if tc.status != http.StatusOK {
				body = `{"error":"refus"}`
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		if got := localAvailable(t.Context(), client, "omlx"); got != tc.want {
			t.Fatalf("statut %d : disponible %t, attendu %t", tc.status, got, tc.want)
		}
	}
	if err := os.WriteFile(settings.File(), []byte(`{"omlx":"clé"`), 0600); err != nil {
		t.Fatal(err)
	}
	called := false
	client := &http.Client{Transport: probeTransport(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, nil
	})}
	if localAvailable(t.Context(), client, "omlx") || called {
		t.Fatal("fichier mal formé : la sonde ne doit ni contacter ni signaler la ligne")
	}
}

func TestLocalAvailabilityProbe(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("OMLX_API_KEY", "env-ignore")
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
				if r.Header.Get("Authorization") != "" {
					t.Fatalf("clé d’environnement transmise : %q", r.Header.Get("Authorization"))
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
