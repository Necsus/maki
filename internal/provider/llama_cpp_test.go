package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/chatcompletions"
)

func chatOK(text string) string {
	return `data: {"choices":[{"index":0,"delta":{"content":"` + text + `"},"finish_reason":null}]}` + "\n\n" +
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
		"data: [DONE]\n\n"
}

func TestLlamaCppCatalogAndExactModel(t *testing.T) {
	models, props, posts := 0, 0, 0
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodPost {
			posts++
		} else if req.Method == http.MethodGet && req.URL.Path == "/v1/models" {
			models++
		} else if req.Method == http.MethodGet && req.URL.Path == "/props" {
			props++
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`{"object":"list","data":[{"id":"mon-alias"},{"id":"../models/Meta-Llama.gguf"},{"id":"org/model"}]}`,
		))}, nil
	})}
	p, err := New("llama-cpp", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := p.ListModels(t.Context())
	if err != nil || strings.Join(ids, "|") != "mon-alias|../models/Meta-Llama.gguf|org/model" {
		t.Fatalf("identifiants exacts non conservés : %v, %v", ids, err)
	}
	caps, err := p.CheckModel(t.Context(), "mon-alias")
	if err != nil || !caps.Local || caps.Tools != agent.ToolsUnsupported || caps.StaticWindow != 0 || len(caps.ReasoningEfforts) != 0 {
		t.Fatalf("capacités inattendues : %+v, %v", caps, err)
	}
	if _, ok := p.(interface {
		ContextWindow(context.Context, string) *int
	}); ok {
		t.Fatal("llama.cpp ne doit pas déduire de fenêtre fiable du catalogue")
	}
	if checker, ok := p.(agent.ModelPickerChecker); !ok || !checker.CheckModelOnPick() {
		t.Fatal("llama.cpp doit vérifier les capacités à la sélection")
	}
	if _, err := p.CheckModel(t.Context(), "alias"); !errors.Is(err, agent.ErrModelUnavailable) {
		t.Fatalf("identifiant partiel accepté : %v", err)
	}
	if posts != 0 || models != 3 || props != 1 {
		t.Fatalf("vérification inattendue : modèles=%d, props=%d, POST=%d", models, props, posts)
	}

	for _, body := range []string{`{"data":[]}`} {
		empty := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		p, err := New("llama-cpp", "", "", empty, nil)
		if err != nil {
			t.Fatal(err)
		}
		ids, err := p.ListModels(t.Context())
		if err != nil || ids == nil || len(ids) != 0 {
			t.Fatalf("catalogue vide mal géré : %v, %v", ids, err)
		}
		if _, err := p.CheckModel(t.Context(), "mon-alias"); !errors.Is(err, agent.ErrModelUnavailable) {
			t.Fatalf("modèle absent accepté sur catalogue vide : %v", err)
		}
	}

	for _, body := range []string{`{}`, `{"data":null}`, `{"data":[{"id":""}]}`, `not json`} {
		bad := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		p, err := New("llama-cpp", "", "", bad, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.ListModels(t.Context()); err == nil {
			t.Fatalf("catalogue invalide accepté : %s", body)
		}
	}
}

func TestLlamaCppKeyPolicyAndHeaders(t *testing.T) {
	policy := KeyPolicyFor("llama-cpp")
	if policy.Mode != KeyOptional || !policy.Validate("cle-locale") || policy.Validate("avec espace") || policy.Validate("a\nb") {
		t.Fatalf("politique de clé llama.cpp inattendue : %+v", policy)
	}
	t.Setenv("LLAMA_CPP_API_KEY", "env-llama-key")
	t.Setenv("OPENAI_API_KEY", "env-openai-key")
	t.Setenv("OMLX_API_KEY", "env-omlx-key")
	t.Setenv("VLLM_API_KEY", "env-vllm-key")
	if _, err := New("llama-cpp", "", "mauvaise clé", nil, nil); err == nil {
		t.Fatal("format de clé invalide accepté")
	}
	for _, key := range []string{"", "cle-dediee-locale"} {
		wantAuth := ""
		if key != "" {
			wantAuth = "Bearer " + key
		}
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("Authorization") != wantAuth {
				t.Fatalf("Authorization = %q, attendu %q", req.Header.Get("Authorization"), wantAuth)
			}
			switch {
			case req.Method == http.MethodGet && req.URL.String() == "http://127.0.0.1:8080/v1/models":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"local"}]}`))}, nil
			case req.Method == http.MethodPost && req.URL.String() == "http://127.0.0.1:8080/v1/chat/completions":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(chatOK("ok")))}, nil
			default:
				t.Fatalf("route inattendue : %s %s", req.Method, req.URL)
				return nil, nil
			}
		})}
		p, err := New("llama-cpp", "", key, client, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.ListModels(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Chat(t.Context(), "local", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLlamaCppRefusesRedirects(t *testing.T) {
	const key = "llama-key-redirection"
	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		for _, target := range []string{"models", "chat"} {
			foreign, calls := 0, 0
			var bodies []bool
			transport := transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "127.0.0.1:8080" {
					foreign++
					return nil, errors.New("redirection suivie")
				}
				calls++
				bodies = append(bodies, false)
				return &http.Response{
					StatusCode: status,
					Header:     http.Header{"Location": []string{"http://evil.example/v1/models"}},
					Body:       &closeTrackReader{Reader: strings.NewReader("redirect"), closed: &bodies[len(bodies)-1]},
				}, nil
			})
			// Le client fourni autorise les redirections : l'adaptateur doit imposer le refus.
			allow := &http.Client{Transport: transport}
			p, err := New("llama-cpp", "", key, allow, nil)
			if err != nil {
				t.Fatal(err)
			}
			var err1 error
			if target == "models" {
				_, err1 = p.ListModels(t.Context())
			} else {
				_, err1 = p.Chat(t.Context(), "local", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard)
			}
			if err1 == nil || !strings.Contains(err1.Error(), "redirect refused") || strings.Contains(err1.Error(), key) ||
				foreign != 0 || calls != 1 || !bodies[0] {
				t.Fatalf("%d %s : err=%v foreign=%d calls=%d closed=%v", status, target, err1, foreign, calls, bodies[0])
			}
		}
	}
}

type closeTrackReader struct {
	io.Reader
	closed *bool
}

func (r *closeTrackReader) Close() error { *r.closed = true; return nil }

func TestLlamaCppDiagnostics(t *testing.T) {
	const key = "llama-cle-secrete-diag"
	for _, tc := range []struct {
		name         string
		stage        string // catalog ou chat
		status       int
		body         string
		transportErr error
		want         string
		notWant      []string
		sentinel     error
	}{
		{"inaccessible", "catalog", 0, "", errors.New("dial tcp: refusé " + key), "could not connect", []string{key, "dial tcp"}, nil},
		{"chargement catalogue", "catalog", 503, `{"error":{"code":503,"type":"unavailable_error","message":"Loading model"}}`, nil, "still loading", nil, nil},
		{"indisponible autre", "catalog", 503, `{"error":{"code":503,"message":"Service overloaded"}}`, nil, "unavailable", []string{"still loading", "overloaded"}, nil},
		{"chargement chat", "chat", 503, `{"error":{"code":503,"type":"unavailable_error","message":"Loading model"}}`, nil, "still loading", nil, nil},
		{"clé refusée 401 sans corps", "catalog", 401, `{"error":{"message":"bad key ` + key + `"}}`, nil, "HTTP 401", []string{key}, ErrKeyRejected},
		{"clé refusée 403", "chat", 403, `forbidden ` + key, nil, "HTTP 403", []string{key}, ErrKeyRejected},
		{"gabarit chat template", "chat", 400, `{"error":{"code":400,"type":"invalid_request_error","message":"failed to apply chat template: SECRET_TEMPLATE_DETAIL"}}`, nil, "chat template", []string{"SECRET_TEMPLATE_DETAIL", key}, nil},
		{"gabarit format input", "chat", 400, `{"error":{"code":400,"type":"invalid_request_error","message":"Failed to format input: jinja error SECRET"}}`, nil, "chat template", []string{"SECRET"}, nil},
		{"modèle absent au chat 404", "chat", 404, `{"error":{"code":404,"type":"not_found_error","message":"model not found: SECRET"}}`, nil, "not found", []string{"SECRET"}, agent.ErrModelUnavailable},
		{"dépassement contexte", "chat", 400, `{"error":{"code":400,"type":"exceed_context_size_error","message":"input exceeds context window SECRET"}}`, nil, "context window exceeded", []string{"SECRET"}, agent.ErrContextWindowExceeded},
		{"effort refusé", "chat", 400, `{"error":{"code":400,"type":"invalid_request_error","message":"reasoning_effort \"medium\" is not supported by the chat template, supported levels: low, high, xhigh"}}`, nil, "reasoning effort rejected", []string{"medium", "supported levels"}, nil},
		{"erreur 400 non classée", "chat", 400, `{"error":{"message":"invalid field SECRET"}}`, nil, "HTTP 400", []string{"SECRET"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, posts := 0, 0
			closed := false
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method == http.MethodPost {
					posts++
				}
				if tc.transportErr != nil {
					return nil, tc.transportErr
				}
				return &http.Response{StatusCode: tc.status, Body: &closeTrackReader{Reader: strings.NewReader(tc.body), closed: &closed}}, nil
			})}
			p, err := New("llama-cpp", "", key, client, nil)
			if err != nil {
				t.Fatal(err)
			}
			var err2 error
			if tc.stage == "catalog" {
				_, err2 = p.CheckModel(t.Context(), "alias")
			} else {
				_, err2 = p.Chat(t.Context(), "alias", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard)
			}
			if err2 == nil || !strings.Contains(err2.Error(), tc.want) {
				t.Fatalf("erreur = %v, attendu contenant %q", err2, tc.want)
			}
			for _, forbidden := range tc.notWant {
				if strings.Contains(err2.Error(), forbidden) {
					t.Fatalf("fuite %q dans %q", forbidden, err2.Error())
				}
			}
			if tc.sentinel != nil && !errors.Is(err2, tc.sentinel) {
				t.Fatalf("sentinelle %v absente : %v", tc.sentinel, err2)
			}
			if tc.sentinel == nil && errors.Is(err2, agent.ErrModelUnavailable) {
				t.Fatalf("confondu avec modèle absent : %v", err2)
			}
			if tc.stage == "catalog" && posts != 0 {
				t.Fatalf("génération pendant la vérification : %d", posts)
			}
			if calls != 1 || (!closed && tc.transportErr == nil) {
				t.Fatalf("appels=%d (renvoi interdit), corps fermé=%t", calls, closed)
			}
		})
	}
}

func TestLlamaCppReasoningEffortsAndEncoding(t *testing.T) {
	const key = "cle-raisonnement-llama"
	var propsQueries []url.Values
	var payloads []map[string]json.RawMessage
	var trace strings.Builder
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "Bearer "+key {
			t.Fatalf("autorisation absente sur %s", req.URL.Path)
		}
		switch req.URL.Path {
		case "/v1/models":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"modele/raison"}]}`))}, nil
		case "/props":
			propsQueries = append(propsQueries, req.URL.Query())
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{
				"model_path":"C:/secret/modele.gguf",
				"chat_template":"GABARIT_SECRET",
				"chat_template_caps":{
					"supports_reasoning_effort":true,
					"reasoning_effort_levels":["high","low","xhigh","inconnu","none"],
					"reasoning_effort_rejected":["minimal","medium","max"]
				}
			}`))}, nil
		case "/v1/chat/completions":
			raw, _ := io.ReadAll(req.Body)
			_ = req.Body.Close()
			var payload map[string]json.RawMessage
			if json.Unmarshal(raw, &payload) != nil {
				t.Fatalf("corps invalide : %s", raw)
			}
			payloads = append(payloads, payload)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(chatOK("ok")))}, nil
		default:
			t.Fatalf("route inattendue : %s %s", req.Method, req.URL)
			return nil, nil
		}
	})}
	p, err := New("llama-cpp", "", key, client, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
	if err != nil {
		t.Fatal(err)
	}
	caps, err := p.CheckModel(t.Context(), "modele/raison")
	want := []agent.ReasoningEffort{agent.ReasoningNone, agent.ReasoningLow, agent.ReasoningHigh, agent.ReasoningXHigh}
	if err != nil || !slices.Equal(caps.ReasoningEfforts, want) || !caps.Local || caps.Tools != agent.ToolsUnsupported {
		t.Fatalf("capacités de raisonnement : %+v, %v", caps, err)
	}
	if len(propsQueries) != 1 || propsQueries[0].Get("model") != "modele/raison" || propsQueries[0].Get("autoload") != "false" {
		t.Fatalf("requête /props inattendue : %v", propsQueries)
	}
	if trace.String() == "" || strings.Contains(trace.String(), key) || strings.Contains(trace.String(), "GABARIT_SECRET") || strings.Contains(trace.String(), "modele.gguf") {
		t.Fatalf("trace /props absente ou sensible : %q", trace.String())
	}

	for _, tc := range []struct {
		effort agent.ReasoningEffort
		want   string
	}{
		{agent.ReasoningDefault, ""},
		{agent.ReasoningNone, `"none"`},
		{agent.ReasoningLow, `"low"`},
		{agent.ReasoningHigh, `"high"`},
		{agent.ReasoningXHigh, `"xhigh"`},
	} {
		_, err := p.Chat(t.Context(), "modele/raison", agent.Prompt{
			Messages:  []agent.Message{{Role: "user", Content: "Q"}},
			Reasoning: tc.effort,
		}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		payload := payloads[len(payloads)-1]
		got, has := payload["reasoning_effort"]
		if tc.want == "" && has {
			t.Fatalf("effort par défaut transmet reasoning_effort=%s", got)
		}
		if tc.want != "" && (!has || string(got) != tc.want) {
			t.Fatalf("effort %q : reasoning_effort=%s (présent=%t), attendu %s", tc.effort, got, has, tc.want)
		}
		wantKeys := 4
		if tc.want != "" {
			wantKeys = 5
		}
		if len(payload) != wantKeys {
			t.Fatalf("champs inattendus pour %q : %s", tc.effort, payload)
		}
	}
}

func TestLlamaCppReasoningUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		body         string
		transportErr error
	}{
		{"métadonnées absentes", http.StatusOK, `{}`, nil},
		{"capacité désactivée", http.StatusOK, `{"chat_template_caps":{"supports_reasoning_effort":false,"reasoning_effort_levels":["high"]}}`, nil},
		{"niveaux vides", http.StatusOK, `{"chat_template_caps":{"supports_reasoning_effort":true,"reasoning_effort_levels":[]}}`, nil},
		{"niveaux inconnus", http.StatusOK, `{"chat_template_caps":{"supports_reasoning_effort":true,"reasoning_effort_levels":["custom","bogus"]}}`, nil},
		{"json invalide", http.StatusOK, `{"chat_template_caps":`, nil},
		{"modèle routeur non chargé", http.StatusBadRequest, `{"error":{"code":400,"message":"model is not loaded"}}`, nil},
		{"endpoint absent", http.StatusNotFound, `not found`, nil},
		{"coupure props", 0, ``, io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			props, posts := 0, 0
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Path {
				case "/v1/models":
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"alias"}]}`))}, nil
				case "/props":
					props++
					if req.URL.Query().Get("model") != "alias" || req.URL.Query().Get("autoload") != "false" {
						t.Fatalf("requête /props inattendue : %s", req.URL)
					}
					if tc.transportErr != nil {
						return nil, tc.transportErr
					}
					return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				case "/v1/chat/completions":
					posts++
				}
				t.Fatalf("route inattendue : %s %s", req.Method, req.URL)
				return nil, nil
			})}
			p, err := New("llama-cpp", "", "", client, nil)
			if err != nil {
				t.Fatal(err)
			}
			caps, err := p.CheckModel(t.Context(), "alias")
			if err != nil || caps.ReasoningEfforts != nil || !caps.Local || caps.Tools != agent.ToolsUnsupported || props != 1 || posts != 0 {
				t.Fatalf("repli inattendu : caps=%+v err=%v props=%d posts=%d", caps, err, props, posts)
			}
		})
	}
}

func TestLlamaCppGenerationIsNotCutByClientTotalTimeout(t *testing.T) {
	const first = `data: {"choices":[{"index":0,"delta":{"content":"premier"}}]}` + "\n\n"
	const rest = `data: {"choices":[{"index":0,"delta":{"content":" suite"},"finish_reason":"stop"}]}` + "\n\n" + "data: [DONE]\n\n"
	client := &http.Client{
		Timeout: 20 * time.Millisecond,
		Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: &slowBody{ctx: req.Context(), first: []byte(first), rest: []byte(rest)}}, nil
		}),
	}
	p, err := New("llama-cpp", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	usage, err := p.Chat(t.Context(), "local", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, &out)
	if err != nil || out.String() != "premier suite" || usage != (agent.Usage{}) {
		t.Fatalf("génération coupée par le délai du client : sortie %q, usage %+v, erreur %v", out.String(), usage, err)
	}
}

type slowBody struct {
	ctx         context.Context
	first, rest []byte
}

func (b *slowBody) Read(p []byte) (int, error) {
	if len(b.first) != 0 {
		n := copy(p, b.first)
		b.first = b.first[n:]
		return n, nil
	}
	if len(b.rest) == 0 {
		return 0, io.EOF
	}
	select {
	case <-time.After(80 * time.Millisecond):
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	}
	n := copy(p, b.rest)
	b.rest = b.rest[n:]
	return n, nil
}

func (b *slowBody) Close() error { return nil }

func TestLlamaCppChatStreamAndTrace(t *testing.T) {
	const key = "cle-unique-llama-a-ne-pas-fuiter"
	first := `data: {"id":"meta-interne","choices":[{"index":0,"delta":{"role":"assistant","content":"Bon","reasoning_content":"PENSEE_SECRETE"}}]}` + "\n\n"
	second := `data: {"choices":[{"index":0,"delta":{"content":"jour"},"finish_reason":"stop"}]}` + "\n\n" +
		`data: {"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":2}}` + "\n\n" + "data: [DONE]\n\n"

	t.Run("succès progressif et trace filtrée", func(t *testing.T) {
		var out, trace strings.Builder
		body := &streamBody{Reader: strings.NewReader(first), next: func() io.Reader {
			if out.String() != "Bon" || !strings.Contains(trace.String(), `delta="Bon"`) {
				t.Errorf("premier fragment non livré avant le second : %q", out.String())
			}
			return strings.NewReader(second)
		}}
		var inferences []agent.Inference
		var reasoning strings.Builder
		ctx := agent.ObserveInferences(t.Context(), func(in agent.Inference) { inferences = append(inferences, in) })
		ctx = agent.ObserveReasoning(ctx, func(fragment string) error {
			reasoning.WriteString(fragment)
			return nil
		})
		failPost := false
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method == http.MethodGet {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"mon-alias"}]}`))}, nil
			}
			if req.Method != http.MethodPost || req.URL.String() != "http://127.0.0.1:8080/v1/chat/completions" ||
				req.Header.Get("Authorization") != "Bearer "+key || req.Header.Get("Content-Type") != "application/json" ||
				req.Header.Get("Accept") != "text/event-stream" {
				t.Fatalf("requête de chat incorrecte : %s %s, auth=%q", req.Method, req.URL, req.Header.Get("Authorization"))
			}
			if failPost {
				return &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(strings.NewReader("panne " + key))}, nil
			}
			raw, _ := io.ReadAll(req.Body)
			_ = req.Body.Close()
			var payload map[string]json.RawMessage
			if json.Unmarshal(raw, &payload) != nil || len(payload) != 4 {
				t.Fatalf("corps non conforme : %s", raw)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
		})}
		p, err := New("llama-cpp", "", key, client, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
		if err != nil {
			t.Fatal(err)
		}
		a, err := agent.New(ctx, p, "mon-alias")
		if err != nil {
			t.Fatal(err)
		}
		conv, err := a.Ask(ctx, agent.NewConversation(), "Dis bonjour", &out)
		if err != nil || out.String() != "Bonjour" || reasoning.String() != "PENSEE_SECRETE" || !body.closed || conv == nil {
			t.Fatalf("sortie %q, réflexion %q, fermé %t, erreur %v", out.String(), reasoning.String(), body.closed, err)
		}
		if len(inferences) != 1 || inferences[0].Usage.Input == nil || *inferences[0].Usage.Input != 7 || !inferences[0].Local {
			t.Fatalf("inférence observée incorrecte : %+v", inferences)
		}
		// Même un HTTP 500 avant tout fragment doit être marqué comme dispatché, sans fuite de clé.
		failPost = true
		if _, err := a.Ask(ctx, conv, "Deuxième essai", io.Discard); err == nil || len(inferences) != 2 ||
			inferences[1].Usage != (agent.Usage{}) || strings.Contains(err.Error(), key) {
			t.Fatalf("dispatch sur erreur HTTP ou fuite : inferences=%+v, err=%v", inferences, err)
		}
		log := trace.String()
		for _, want := range []string{"POST http://127.0.0.1:8080/v1/chat/completions", `"messages"`, `"system"`, `delta="Bon"`, `finish_reason="stop"`, "<<< SSE usage"} {
			if !strings.Contains(log, want) {
				t.Fatalf("trace sans %q : %s", want, log)
			}
		}
		for _, forbidden := range []string{key, "Authorization", "PENSEE_SECRETE", "meta-interne"} {
			if strings.Contains(log, forbidden) {
				t.Fatalf("trace contient %q : %s", forbidden, log)
			}
		}
	})

	t.Run("erreur HTTP sans fuite dans la trace debug", func(t *testing.T) {
		var trace strings.Builder
		client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(
				`{"error":{"message":"failed to apply chat template: ` + key + `","type":"invalid_request_error"}}`,
			))}, nil
		})}
		p, err := New("llama-cpp", "", key, client, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Chat(t.Context(), "local", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard)
		if err == nil || strings.Contains(err.Error(), key) || strings.Contains(trace.String(), key) || strings.Contains(trace.String(), "chat template:") {
			t.Fatalf("fuite dans l'erreur ou la trace : err=%v trace=%q", err, trace.String())
		}
	})

	errWrite := errors.New("sortie refusée")
	for _, tc := range []struct {
		name      string
		stream    string
		failWrite bool
		want      error
		text      string
	}{
		{"écriture", chatOK("abc"), true, errWrite, ""},
		{"coupure", first + `data: {"choices":[{"index":0,"delta":{"content":"cou`, false, nil, "Bon"},
		{"appel outil refusé", `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"name":"bash","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n" + "data: [DONE]\n\n", false, chatcompletions.ErrToolCall, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			closed := false
			client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: &closeTrackReader{Reader: strings.NewReader(tc.stream), closed: &closed}}, nil
			})}
			p, err := New("llama-cpp", "", "", client, nil)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			var dst io.Writer = &out
			if tc.failWrite {
				dst = writerFunc(func([]byte) (int, error) { return 0, errWrite })
			}
			_, err = p.Chat(t.Context(), "local", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, dst)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) || !closed || out.String() != tc.text {
				t.Fatalf("err=%v, closed=%t, texte=%q", err, closed, out.String())
			}
		})
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestLlamaCppConversationsClearRedirectedAndInterrupted(t *testing.T) {
	var requests [][]string
	var nextStream string
	var onEOF func()
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"alias"}]}`))}, nil
		}
		var payload chatRequestProbe
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		var contents []string
		for _, m := range payload.Messages {
			contents = append(contents, m.Role+":"+m.Content)
		}
		requests = append(requests, contents)
		var reader io.Reader = strings.NewReader(nextStream)
		if onEOF != nil {
			reader = &cancelAfterReader{Reader: reader, onDone: onEOF}
		}
		return &http.Response{StatusCode: http.StatusOK, Body: &closeTrackReader{Reader: reader, closed: new(bool)}}, nil
	})}
	p, err := New("llama-cpp", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "alias")
	if err != nil {
		t.Fatal(err)
	}

	// Deux tours interactifs : le second conserve system puis l'ordre user/assistant.
	nextStream = chatOK("R1")
	conv1, err := a.Ask(t.Context(), agent.NewConversation(), "Q1", io.Discard)
	if err != nil || conv1 == nil || len(conv1.Messages) != 2 {
		t.Fatalf("tour 1 : %+v, %v", conv1, err)
	}
	nextStream = `data: {"choices":[{"index":0,"delta":{"content":"R2"},"finish_reason":null}]}` + "\n\n" +
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
		`data: {"choices":[],"usage":{"prompt_tokens":11,"completion_tokens":2}}` + "\n\n" + "data: [DONE]\n\n"
	conv2, err := a.Ask(t.Context(), conv1, "Q2", io.Discard)
	if err != nil || conv2 == nil || len(conv2.Messages) != 4 || conv2.Usage.Input == nil || *conv2.Usage.Input != 11 || conv2.Estimate.Window != nil {
		t.Fatalf("tour 2, usage ou fenêtre inconnue : %+v, %v", conv2, err)
	}
	base2 := []string{"system:" + agent.SystemInstructions, "user:Q1", "assistant:R1", "user:Q2", "assistant:R2"}
	if strings.Join(nonSystemOrAll(requests[1], true), "|") != strings.Join(base2[:4], "|") {
		t.Fatalf("deux tours mal ordonnés : %v", requests[1])
	}

	// Après /clear (nouveau contexte), un seul user repart ; en mode redirigé (nil), chaque ligne est indépendante.
	nextStream = chatOK("ok")
	if _, err := a.Ask(t.Context(), agent.NewConversation(), "après clear", io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Ask(t.Context(), nil, "ligne 1", io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Ask(t.Context(), nil, "ligne 2", io.Discard); err != nil {
		t.Fatal(err)
	}
	last3 := requests[len(requests)-3:]
	if got := nonSystemOrAll(last3[0], false); strings.Join(got, "|") != "user:après clear" {
		t.Fatalf("contexte après clear incorrect : %v", last3[0])
	}
	if strings.Join(last3[1], "|") != "user:ligne 1" || strings.Join(last3[2], "|") != "user:ligne 2" {
		t.Fatalf("lignes redirigées non indépendantes : %v, %v", last3[1], last3[2])
	}

	// Annulation et coupure : le contexte précédent reste intact et le tour suivant ne renvoie pas le fragment perdu.
	for _, mode := range []string{"annulation", "coupure"} {
		ctx, cancel := context.WithCancel(t.Context())
		nextStream = `data: {"choices":[{"index":0,"delta":{"content":"PARTIEL"}}]}` + "\n\n"
		if mode == "annulation" {
			onEOF = cancel
		} else {
			onEOF = nil
		}
		var partial strings.Builder
		next, err := a.Ask(ctx, conv2, "question "+mode, &partial)
		cancel()
		onEOF = nil
		if err == nil || next != nil || !strings.Contains(partial.String(), "PARTIEL") ||
			(mode == "annulation" && !errors.Is(err, context.Canceled)) {
			t.Fatalf("%s : next=%v partial=%q err=%v", mode, next != nil, partial.String(), err)
		}
		nextStream = chatOK("R-suivante")
		after, err := a.Ask(t.Context(), conv2, "question suivante", io.Discard)
		if err != nil || after == nil {
			t.Fatalf("tour suivant %s impossible : %v", mode, err)
		}
		wantAfter := append(append([]string{}, base2...), "user:question suivante")
		if got := nonSystemOrAll(requests[len(requests)-1], true); strings.Join(got, "|") != strings.Join(wantAfter, "|") {
			t.Fatalf("tour incomplet mémorisé après %s : %v", mode, got)
		}
		// Après validation, la référence de comparaison avance.
		base2 = append(wantAfter, "assistant:R-suivante")
		conv2 = after
	}
}

type chatRequestProbe struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

func nonSystemOrAll(items []string, keepSystem bool) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if keepSystem || !strings.HasPrefix(item, "system:") {
			out = append(out, item)
		}
	}
	return out
}

type cancelAfterReader struct {
	io.Reader
	done   bool
	onDone func()
}

func (r *cancelAfterReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF && !r.done {
		r.done = true
		r.onDone()
	}
	return n, err
}
