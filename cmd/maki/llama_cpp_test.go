package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/settings"
	"github.com/necsus/maki/internal/ui"
)

func TestLlamaCppParseOptionsAndUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-provider", "llama-cpp", "-model", "mon-alias"},
		{"-provider", "llama-cpp", "-model", "?"},
	} {
		opt, err := parseOptions(args)
		if err != nil || opt.session.Provider != "llama-cpp" || opt.session.Model != strings.TrimSpace(args[3]) {
			t.Fatalf("parseOptions(%q) = %+v, %v", args, opt, err)
		}
	}
	for _, args := range [][]string{
		{"-provider", "llama-cpp"},
		{"-provider", "llama-cpp", "-model", "   "},
	} {
		if _, err := parseOptions(args); !errors.Is(err, ui.ErrModelRequired) {
			t.Fatalf("parseOptions(%q) doit exiger -model : %v", args, err)
		}
	}
	var help strings.Builder
	usage(&help)
	for _, want := range []string{"llama-cpp", "http://127.0.0.1:8080", "llama.cpp"} {
		if !strings.Contains(help.String(), want) {
			t.Fatalf("aide sans %q :\n%s", want, help.String())
		}
	}
}

func TestLlamaCppListModelsKeyIsolationAndExactIDs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("LLAMA_CPP_API_KEY", "env-llama-interdite")
	t.Setenv("OPENAI_API_KEY", "env-openai-interdite")
	t.Setenv("OMLX_API_KEY", "env-omlx-interdite")
	t.Setenv("VLLM_API_KEY", "env-vllm-interdite")

	for _, other := range []string{"openai", "omlx", "vllm"} {
		if err := settings.SaveKey(settings.File(), other, "cle-autre-service-"+other); err != nil {
			t.Fatal(err)
		}
	}
	const storedKey = "cle-dediee-llama-stockee"
	authSeen := ""
	reject := false
	calls, posts := 0, 0
	client := &http.Client{Transport: openCodeCatalogTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodGet || req.URL.String() != "http://127.0.0.1:8080/v1/models" {
			posts++
			t.Fatalf("appel non autorisé : %s %s", req.Method, req.URL)
		}
		authSeen = req.Header.Get("Authorization")
		if reject {
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"mauvaise clé ` + storedKey + `"}}`))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`{"data":[{"id":"alias-serveur"},{"id":"/chemin/du/modele.gguf"}]}`,
		))}, nil
	})}
	actions := providerActions(client, "default", nil)
	var out strings.Builder

	if err := listProviderModels(t.Context(), actions, "llama-cpp", &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "alias-serveur\n/chemin/du/modele.gguf\n" || authSeen != "" || calls != 1 || posts != 0 {
		t.Fatalf("sortie=%q auth=%q calls=%d posts=%d", out.String(), authSeen, calls, posts)
	}

	if err := settings.SaveKey(settings.File(), "llama-cpp", storedKey); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := listProviderModels(t.Context(), actions, "llama-cpp", &out); err != nil {
		t.Fatal(err)
	}
	if authSeen != "Bearer "+storedKey || calls != 2 || out.String() != "alias-serveur\n/chemin/du/modele.gguf\n" {
		t.Fatalf("clé dédiée non utilisée : auth=%q calls=%d", authSeen, calls)
	}

	reject = true
	err := listProviderModels(t.Context(), actions, "llama-cpp", io.Discard)
	if err == nil || !errors.Is(err, provider.ErrKeyRejected) || !strings.Contains(err.Error(), settings.File()) || strings.Contains(err.Error(), storedKey) {
		t.Fatalf("rejet de clé mal présenté : %v", err)
	}
}

func TestLlamaCppLaunchRefusals(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("TERM", "dumb")
	gets, others := 0, 0
	client := &http.Client{Transport: openCodeCatalogTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet && req.URL.String() == "http://127.0.0.1:8080/v1/models" {
			gets++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"present"}]}`))}, nil
		}
		others++
		return nil, errors.New("appel interdit")
	})}
	actions := providerActions(client, "default", nil)
	if err := ui.Run(t.Context(), ui.SessionInfo{Provider: "llama-cpp", Profile: "default"}, false, actions); !errors.Is(err, ui.ErrModelRequired) || gets != 0 {
		t.Fatalf("-model absent : err=%v gets=%d", err, gets)
	}
	err := ui.Run(t.Context(), ui.SessionInfo{Provider: "llama-cpp", Model: "absent", Profile: "default"}, false, actions)
	if !errors.Is(err, agent.ErrModelUnavailable) || gets != 1 || others != 0 {
		t.Fatalf("modèle inconnu accepté ou repli déclenché : err=%v gets=%d others=%d", err, gets, others)
	}
}
