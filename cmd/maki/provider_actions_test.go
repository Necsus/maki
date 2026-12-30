package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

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
