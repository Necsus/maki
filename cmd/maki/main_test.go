package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/settings"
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
		{"OpenCode picker", []string{"-provider", "opencode"}, options{session: ui.SessionInfo{Provider: "opencode", Profile: "default"}}},
		{"OpenCode catalogue", []string{"-provider", "opencode", "-model", "?", "-debug"}, options{session: ui.SessionInfo{Provider: "opencode", Model: "?", Profile: "default"}, debug: true}},
		{"OpenCode direct", []string{"-provider", "opencode", "-model", "exact"}, options{session: ui.SessionInfo{Provider: "opencode", Model: "exact", Profile: "default"}}},
		{"OpenCode Go picker", []string{"-provider", "opencode-go", "-model", " "}, options{session: ui.SessionInfo{Provider: "opencode-go", Profile: "default"}}},
		{"OpenCode Go catalogue", []string{"-provider", "opencode-go", "-model", "?"}, options{session: ui.SessionInfo{Provider: "opencode-go", Model: "?", Profile: "default"}}},
		{"OpenCode Go direct", []string{"-provider", "opencode-go", "-model", "exact"}, options{session: ui.SessionInfo{Provider: "opencode-go", Model: "exact", Profile: "default"}}},
		{"Ollama Cloud", []string{"-provider", "ollama-cloud", "-model", "?"}, options{session: ui.SessionInfo{Provider: "ollama-cloud", Model: "?", Profile: "default"}}},
		{"default Ollama", []string{"-model", "test"}, options{session: ui.SessionInfo{Provider: "ollama", Model: "test", Profile: "default"}}},
		{"logout", []string{"-provider", "openai", "-logout"}, options{session: ui.SessionInfo{Provider: "openai", Profile: "default"}, logout: true}},
		{"record", []string{"-record"}, options{session: ui.SessionInfo{Profile: "default", Record: true}}},
		{"record with provider", []string{"-provider", "omlx", "-model", "m", "-record"}, options{session: ui.SessionInfo{Provider: "omlx", Model: "m", Profile: "default", Record: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseOptions(tc.args)
			got.session.Tools = nil // La sélection est vérifiée séparément.
			if err != nil || got != tc.want {
				t.Fatalf("parseOptions(%q) = %+v, %v; want %+v", tc.args, got, err, tc.want)
			}
		})
	}
	for _, args := range [][]string{{"-provider", "bad"}, {"-provider", "copilot", "-model", "m", "-account", "work"}, {"-provider", "copilot", "-logout", "-model", "m"}, {"-provider="}, {"-account", "work"}, {"-logout"}, {"-provider", "openai", "-logout", "-model", "test"}, {"-provider", "openai", "-logout", "-record"}, {"positional"}, {"-unknown"}} {
		if _, err := parseOptions(args); err == nil {
			t.Errorf("unexpectedly accepted %q", args)
		}
	}
}

func TestParseToolOptions(t *testing.T) {
	shellTool := "bash"
	if runtime.GOOS == "windows" {
		shellTool = "powershell"
	}
	for _, tc := range []struct {
		args                                                                                             []string
		readDisabled, shellDisabled, lsDisabled, findDisabled, grepDisabled, editDisabled, writeDisabled bool
	}{
		{nil, false, false, true, true, true, false, false},
		{[]string{"-tools=read"}, false, true, true, true, true, true, true},
		{[]string{"-tools", "read,read"}, false, true, true, true, true, true, true},
		{[]string{"-tools=" + shellTool}, true, false, true, true, true, true, true},
		{[]string{"-tools=ls"}, true, true, false, true, true, true, true},
		{[]string{"-tools=find"}, true, true, true, false, true, true, true},
		{[]string{"-tools=grep"}, true, true, true, true, false, true, true},
		{[]string{"-tools=edit"}, true, true, true, true, true, false, true},
		{[]string{"-tools=write"}, true, true, true, true, true, true, false},
		{[]string{"-tools="}, true, true, true, true, true, true, true},
	} {
		opt, err := parseOptions(tc.args)
		if err != nil {
			t.Fatalf("%q : %v", tc.args, err)
		}
		status := opt.session.Tools.Status(nil, "")
		if len(status) != 7 || strings.HasPrefix(status[0], "read: disabled") != tc.readDisabled ||
			strings.HasPrefix(status[1], shellTool+": disabled") != tc.shellDisabled ||
			strings.HasPrefix(status[2], "ls: disabled") != tc.lsDisabled ||
			strings.HasPrefix(status[3], "find: disabled") != tc.findDisabled ||
			strings.HasPrefix(status[4], "grep: disabled") != tc.grepDisabled ||
			strings.HasPrefix(status[5], "edit: disabled") != tc.editDisabled ||
			strings.HasPrefix(status[6], "write: disabled") != tc.writeDisabled {
			t.Fatalf("%q : état initial inattendu : %v", tc.args, status)
		}
	}
	for _, arg := range []string{"-tools=inconnu", "-tools=read,inconnu", "-tools=read,"} {
		// main ne lance run et ses requêtes que si parseOptions a réussi.
		if _, err := parseOptions([]string{"-provider", "ollama", "-model", "test", arg}); err == nil || !strings.Contains(err.Error(), "-tools") {
			t.Errorf("%q : erreur de démarrage attendue, obtenu %v", arg, err)
		}
	}
}

func TestMissingModelOutsideTUI(t *testing.T) {
	t.Setenv("TERM", "dumb")
	for _, name := range []string{"ollama-cloud", "omlx", "copilot", "opencode", "opencode-go"} {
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
	const chat = `"type":"chat","modalities":{"input":["text"],"output":["text"]}`
	const paid = chat + `,"cost":{"text":{"input":{"price":1},"output":{"price":2}}}`
	const free = chat + `,"cost":{"text":{"input":{"price":0},"output":{"price":0}}}`
	for _, tc := range []struct{ offer, url, list, absent, want string }{
		{"opencode", "https://opencode.ai/inference/v1/models",
			`{"data":[{"id":"commun",` + paid + `},{"id":"usage",` + paid + `},{"id":"gratuit",` + free + `}]}`, "forfait", "commun\nusage\n"},
		{"opencode-go", "https://opencode.ai/inference/go/v1/models",
			`{"data":[{"id":"commun",` + free + `},{"id":"forfait",` + chat + `},{"id":"vecteur","type":"embedding","modalities":{"input":["text"],"output":["text"]}},{"id":"decision","type":"decision","modalities":{"input":["text"],"output":["text"]}},{"id":"image","type":"chat","modalities":{"input":["text"],"output":["image/png"]}}]}`,
			"usage", "commun\nforfait\n"},
	} {
		t.Run(tc.offer, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			t.Setenv("USERPROFILE", dir)
			t.Setenv("OPENCODE_API_KEY", "env-ignore-"+key)
			calls := 0
			client := &http.Client{Transport: openCodeCatalogTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != "GET" || req.URL.String() != tc.url || req.Header.Get("Authorization") != "Bearer "+key {
					t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.list))}, nil
			})}
			actions := providerActions(client, "", nil)
			var out strings.Builder
			if err := listProviderModels(t.Context(), actions, tc.offer, &out); err == nil || !strings.Contains(err.Error(), settings.File()) ||
				strings.Contains(err.Error(), "OPENCODE_API_KEY") || out.Len() != 0 || calls != 0 {
				t.Fatalf("sans clé : sortie %q, appels %d, erreur %v", out.String(), calls, err)
			}
			if err := settings.SaveKey(settings.File(), tc.offer, key); err != nil {
				t.Fatal(err)
			}
			if err := listProviderModels(t.Context(), actions, tc.offer, &out); err != nil || out.String() != tc.want || calls != 1 {
				t.Fatalf("avec clé : sortie %q, appels %d, erreur %v", out.String(), calls, err)
			}
			chosen, err := actions.Connect(t.Context(), tc.offer, key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := chosen.Open(t.Context(), tc.absent); !errors.Is(err, agent.ErrModelUnavailable) || calls != 2 {
				t.Fatalf("modèle de l’autre offre : appels %d, erreur %v", calls, err)
			}
		})
	}
}

func TestListOllamaCloudModels(t *testing.T) {
	const key = "ollama_fictive-pour-catalogue"
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("TERM", "dumb")
	t.Setenv("OLLAMA_API_KEY", "env-ignore-"+key)
	calls := 0
	client := &http.Client{Transport: openCodeCatalogTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		switch req.Method + " " + req.URL.String() {
		case "GET https://ollama.com/api/tags":
			if req.Header.Get("Authorization") != "Bearer "+key {
				t.Fatal("clé stockée absente du catalogue")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"models":[{"name":"z"},{"name":"a"}]}`))}, nil
		case "POST http://127.0.0.1:11434/api/show":
			if req.Header.Get("Authorization") != "" {
				t.Fatal("clé Cloud transmise au serveur local")
			}
			return nil, errors.New("connexion refusée")
		default:
			t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
			return nil, nil
		}
	})}
	actions := providerActions(client, "", nil)
	var out strings.Builder
	if err := listProviderModels(t.Context(), actions, "ollama-cloud", &out); err == nil ||
		!strings.Contains(err.Error(), settings.File()) || strings.Contains(err.Error(), "OLLAMA_API_KEY") ||
		strings.Contains(err.Error(), "env-ignore") || strings.Contains(err.Error(), "ollama serve") ||
		strings.Contains(err.Error(), "ollama pull") || out.Len() != 0 || calls != 0 {
		t.Fatalf("sans clé : sortie %q, appels %d, erreur %v", out.String(), calls, err)
	}
	if err := settings.SaveKey(settings.File(), "ollama-cloud", key); err != nil {
		t.Fatal(err)
	}
	if err := listProviderModels(t.Context(), actions, "ollama-cloud", &out); err != nil || out.String() != "z\na\n" || calls != 1 {
		t.Fatalf("avec clé : sortie %q, appels %d, erreur %v", out.String(), calls, err)
	}
	if err := ui.Run(t.Context(), ui.SessionInfo{Provider: "ollama-cloud", Profile: "default"}, false, actions); !errors.Is(err, ui.ErrModelRequired) || calls != 1 {
		t.Fatalf("-provider ollama-cloud sans modèle hors plein écran : appels %d, erreur %v", calls, err)
	}
	if err := ui.Run(t.Context(), ui.SessionInfo{Provider: "ollama", Model: "local", Profile: "default"}, false, actions); err == nil ||
		!strings.Contains(err.Error(), "is Ollama running") || !strings.Contains(err.Error(), "local") || calls != 2 {
		t.Fatalf("-model seul doit rester local : appels %d, erreur %v", calls, err)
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

func (p deadlineCatalog) CheckModel(ctx context.Context, _ string) (agent.ModelCapabilities, error) {
	p.check(ctx)
	return agent.ModelCapabilities{}, context.DeadlineExceeded
}

func (deadlineCatalog) Chat(context.Context, string, agent.Prompt, io.Writer) (agent.Usage, error) {
	panic("unexpected generation")
}

func TestNonInteractiveKeysNameSettingsFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("TERM", "dumb")
	t.Setenv("OPENCODE_API_KEY", "env-ignore-opencode")
	t.Setenv("OMLX_API_KEY", "env-ignore-omlx")
	calls := 0
	client := &http.Client{Transport: probeTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host == "127.0.0.1:8000" {
			if req.Header.Get("Authorization") != "" {
				t.Fatalf("clé d’environnement utilisée pour oMLX : %q", req.Header.Get("Authorization"))
			}
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
		}
		t.Fatalf("appel réseau inattendu : %s %s", req.Method, req.URL)
		return nil, nil
	})}
	actions := providerActions(client, "", nil)
	for _, offer := range []string{"opencode", "opencode-go"} {
		err := ui.Run(t.Context(), ui.SessionInfo{Provider: offer}, false, actions)
		if err == nil || !strings.Contains(err.Error(), settings.File()) || strings.Contains(err.Error(), "OPENCODE_API_KEY") ||
			strings.Contains(err.Error(), "env-ignore") || calls != 0 {
			t.Fatalf("%s sans clé : %v, appels %d", offer, err, calls)
		}
		if err := settings.SaveKey(settings.File(), offer, "stored-key"); err != nil {
			t.Fatal(err)
		}
		err = ui.Run(t.Context(), ui.SessionInfo{Provider: offer}, false, actions)
		if !errors.Is(err, ui.ErrModelRequired) || calls != 0 {
			t.Fatalf("%s avec clé et sans modèle : %v, appels %d", offer, err, calls)
		}
	}
	err := ui.Run(t.Context(), ui.SessionInfo{Provider: "omlx", Model: "local"}, false, actions)
	if err == nil || !strings.Contains(err.Error(), settings.File()) || !strings.Contains(err.Error(), "access denied") ||
		strings.Contains(err.Error(), "OMLX_API_KEY") || calls != 1 {
		t.Fatalf("oMLX refusé : %v, appels %d", err, calls)
	}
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

func TestRecordRefusedWhenListingModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	err := run(options{session: ui.SessionInfo{Provider: "opencode", Model: "?", Profile: "default", Record: true}})
	if !errors.Is(err, ui.ErrRecordRequiresFullScreen) {
		t.Fatalf("liste de modèles avec -record : %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".maki", "sessions")); !os.IsNotExist(statErr) {
		t.Fatalf("répertoire créé malgré le refus : %v", statErr)
	}
}
