package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/ui"
)

func TestParseOptions(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want options
	}{
		{"choose both", nil, options{session: ui.SessionInfo{Profile: "default"}}},
		{"choose model", []string{"-provider", "omlx"}, options{session: ui.SessionInfo{Provider: "omlx", Profile: "default"}}},
		{"direct", []string{"-provider", "openai", "-model", "test", "-account", "work", "-debug"}, options{session: ui.SessionInfo{Provider: "openai", Model: "test", Profile: "work"}, debug: true}},
		{"Copilot picker", []string{"-provider", "copilot"}, options{session: ui.SessionInfo{Provider: "copilot", Profile: "default"}}},
		{"Copilot", []string{"-provider", "copilot", "-model", "?"}, options{session: ui.SessionInfo{Provider: "copilot", Model: "?", Profile: "default"}}},
		{"Copilot logout", []string{"-provider", "copilot", "-logout"}, options{session: ui.SessionInfo{Provider: "copilot", Profile: "default"}, logout: true}},
		{"OpenCode catalogue", []string{"-provider", "opencode", "-model", "?", "-debug"}, options{session: ui.SessionInfo{Provider: "opencode", Model: "?", Profile: "default"}, debug: true}},
		{"OpenCode direct", []string{"-provider", "opencode", "-model", "exact"}, options{session: ui.SessionInfo{Provider: "opencode", Model: "exact", Profile: "default"}}},
		{"default Ollama", []string{"-model", "test"}, options{session: ui.SessionInfo{Provider: "ollama", Model: "test", Profile: "default"}}},
		{"logout", []string{"-provider", "openai", "-logout"}, options{session: ui.SessionInfo{Provider: "openai", Profile: "default"}, logout: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := parseOptions(tc.args); err != nil || got != tc.want {
				t.Fatalf("parseOptions(%q) = %+v, %v; want %+v", tc.args, got, err, tc.want)
			}
		})
	}
	for _, args := range [][]string{{"-provider", "bad"}, {"-provider", "copilot", "-model", "m", "-account", "work"}, {"-provider", "copilot", "-logout", "-model", "m"}, {"-provider", "opencode"}, {"-provider", "opencode", "-model", " "}, {"-provider="}, {"-account", "work"}, {"-logout"}, {"-provider", "openai", "-logout", "-model", "test"}, {"positional"}, {"-unknown"}} {
		if _, err := parseOptions(args); err == nil {
			t.Errorf("unexpectedly accepted %q", args)
		}
	}
}

func TestMissingModelOutsideTUI(t *testing.T) {
	t.Setenv("TERM", "dumb")
	for _, name := range []string{"omlx", "copilot"} {
		for _, debug := range []bool{false, true} {
			err := ui.Run(t.Context(), ui.SessionInfo{Provider: name}, debug, ui.ProviderActions{})
			if !errors.Is(err, ui.ErrModelRequired) {
				t.Fatalf("%s: unexpected error: %v", name, err)
			}
		}
	}
}

type openCodeCatalogTransport func(*http.Request) (*http.Response, error)

func (f openCodeCatalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestListOpenCodeModels(t *testing.T) {
	const key = "oc_sk_fictive-pour-catalogue"
	const list = `{"data":[{"id":"exact","type":"chat","modalities":{"input":["text"],"output":["text"]},"cost":{"text":{"input":{"price":1},"output":{"price":2}}}}]}`
	calls := 0
	client := &http.Client{Transport: openCodeCatalogTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.String() != "https://opencode.ai/inference/v1/models" || req.Header.Get("Authorization") != "Bearer "+key {
			t.Fatal("requête de catalogue authentifiée attendue")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(list))}, nil
	})}
	actions := providerActions(client, "", nil)
	var out strings.Builder
	t.Setenv("OPENCODE_API_KEY", "")
	if err := listOpenCodeModels(t.Context(), actions, &out); err == nil || !strings.Contains(err.Error(), "OPENCODE_API_KEY") || out.Len() != 0 || calls != 0 {
		t.Fatalf("sans clé : sortie %q, appels %d, erreur %v", out.String(), calls, err)
	}
	t.Setenv("OPENCODE_API_KEY", key)
	if err := listOpenCodeModels(t.Context(), actions, &out); err != nil || out.String() != "exact\n" || calls != 1 {
		t.Fatalf("avec clé : sortie %q, appels %d, erreur %v", out.String(), calls, err)
	}
}

type deadlineCatalog struct{ t *testing.T }

func (p deadlineCatalog) check(ctx context.Context) {
	p.t.Helper()
	deadline, ok := ctx.Deadline()
	if remaining := time.Until(deadline); !ok || remaining <= 0 || remaining > 5*time.Second {
		p.t.Fatalf("unexpected deadline: %v", deadline)
	}
}

func (p deadlineCatalog) ListModels(ctx context.Context) ([]string, error) {
	p.check(ctx)
	return nil, context.DeadlineExceeded
}

func (p deadlineCatalog) CheckModel(ctx context.Context, _ string) error {
	p.check(ctx)
	return context.DeadlineExceeded
}

func (deadlineCatalog) Chat(context.Context, string, agent.Prompt, io.Writer) (agent.Usage, error) {
	panic("unexpected generation")
}

func TestCatalogOperationsHaveSeparateDeadlines(t *testing.T) {
	c := catalog(deadlineCatalog{t})
	if _, err := c.List(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if a, err := c.Open(t.Context(), "test"); a != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("agent = %v, error = %v", a, err)
	}
	a := c.Pick("test")
	if !a.NeedsModelCheck() {
		t.Fatal("le modèle ne doit pas être vérifié à sa validation dans le menu")
	}
	if _, err := a.Ask(t.Context(), &agent.Conversation{}, "essai", io.Discard); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("premier envoi : %v", err)
	}
}
