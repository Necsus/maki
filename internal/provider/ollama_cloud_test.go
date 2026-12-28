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

const fakeOllamaCloudKey = "ollama_fictive-ne-pas-afficher"

func ollamaCloudForTest(t *testing.T, roundTrip transportFunc, trace io.Writer) Catalog {
	t.Helper()
	var log func(string, ...any)
	if trace != nil {
		log = func(format string, args ...any) { fmt.Fprintf(trace, format, args...) }
	}
	p, err := New("ollama-cloud", "", fakeOllamaCloudKey, &http.Client{Transport: roundTrip}, log)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func assertOllamaCloudSafe(t *testing.T, text string) {
	t.Helper()
	for _, hidden := range []string{fakeOllamaCloudKey, "OLLAMA_API_KEY", "Authorization", "Bearer", "ailleurs.example", "ollama serve", "ollama pull"} {
		if strings.Contains(text, hidden) {
			t.Fatalf("donnée interdite dans une sortie : %q", hidden)
		}
	}
}

func checkOllamaCloudRequest(t *testing.T, req *http.Request, method, url string) {
	t.Helper()
	if req.Method != method || req.URL.String() != url || req.Header.Get("Authorization") != "Bearer "+fakeOllamaCloudKey {
		t.Fatalf("destination, méthode ou autorisation incorrectes : %s %s", req.Method, req.URL)
	}
	if method == http.MethodPost {
		if req.GetBody != nil || req.Header.Get("Content-Type") != "application/json" {
			t.Fatal("requête POST incorrecte ou rejouable")
		}
		if req.URL.Path == "/v1/responses" && req.Header.Get("Accept") != "text/event-stream" {
			t.Fatal("requête Responses sans Accept text/event-stream")
		}
	} else if req.Body != nil && req.Body != http.NoBody {
		t.Fatal("le catalogue ne reçoit pas de corps")
	}
}

func TestOllamaCloudUsesProvidedKeyOnly(t *testing.T) {
	t.Setenv("OLLAMA_API_KEY", "env-ignoree-ne-pas-utiliser")
	client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("appel réseau sans clé valide")
		return nil, nil
	})}
	for _, tc := range []struct{ key, want string }{
		{"", "missing"},
		{" \t ", "missing"},
		{"invalide\nconfidentiel", "invalid"},
	} {
		p, err := New("ollama-cloud", "", tc.key, client, nil)
		if p != nil || err == nil || !strings.Contains(err.Error(), tc.want) ||
			strings.Contains(err.Error(), "confidentiel") || strings.Contains(err.Error(), "OLLAMA_API_KEY") {
			t.Fatalf("clé %q : fournisseur %T, erreur %v", tc.key, p, err)
		}
		assertOllamaCloudSafe(t, err.Error())
	}
}

func TestLocalOllamaIgnoresCloudKey(t *testing.T) {
	t.Setenv("OLLAMA_API_KEY", fakeOllamaCloudKey)
	calls := 0
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodGet || req.URL.String() != "http://127.0.0.1:11434/api/tags" || req.Header.Get("Authorization") != "" {
			t.Fatalf("Ollama local ne doit ni utiliser la clé Cloud ni contacter %s", req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"models":[{"name":"local"}]}`))}, nil
	})}
	for _, key := range []string{"", fakeOllamaCloudKey} {
		p, err := New("ollama", "", key, client, nil)
		if err != nil {
			t.Fatal(err)
		}
		if ids, err := p.ListModels(t.Context()); err != nil || !slices.Equal(ids, []string{"local"}) {
			t.Fatalf("catalogue local : %v, %v", ids, err)
		}
	}
	if calls != 2 {
		t.Fatalf("appels locaux inattendus : %d", calls)
	}
}

func TestOllamaCloudCatalog(t *testing.T) {
	const tagsBody = `{"models":[
		{"name":"alpha"},
		{"name":"beta"},
		{"name":"gamma"}
	]}`
	showBodies := map[string]struct {
		status int
		body   string
	}{
		"alpha":   {http.StatusOK, `{"capabilities":["completion","tools","thinking"],"thinking":{"values":["low","medium","high"],"default":"medium"}}`},
		"beta":    {http.StatusOK, `{"capabilities":["completion","thinking"],"thinking":{"values":[false,true],"default":false}}`},
		"gamma":   {http.StatusOK, `{"capabilities":["completion"]}`},
		"delta":   {http.StatusOK, `{}`},
		"invalid": {http.StatusOK, `<html>` + fakeOllamaCloudKey},
		"Zeta":    {http.StatusNotFound, `{"error":"model 'Zeta' not found. Try glm-5.3-flash:cloud. ` + fakeOllamaCloudKey + `"}`},
	}
	tagsCalls, showCalls := 0, 0
	var trace strings.Builder
	p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/tags":
			tagsCalls++
			checkOllamaCloudRequest(t, req, http.MethodGet, "https://ollama.com/api/tags")
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tagsBody))}, nil
		case "/api/show":
			showCalls++
			defer req.Body.Close()
			checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/api/show")
			var payload map[string]string
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || payload["model"] == "" {
				t.Fatalf("corps /api/show invalide : %v (%v)", payload, err)
			}
			entry := showBodies[payload["model"]]
			return &http.Response{StatusCode: entry.status, Body: io.NopCloser(strings.NewReader(entry.body))}, nil
		default:
			t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
			return nil, nil
		}
	}, &trace)
	checker, ok := p.(agent.ModelPickerChecker)
	if !ok || !checker.CheckModelOnPick() {
		t.Fatal("Ollama Cloud doit vérifier le modèle à la sélection pour lire thinking.values")
	}
	ids, err := p.ListModels(t.Context())
	if err != nil || !slices.Equal(ids, []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("catalogue = %v, erreur %v", ids, err)
	}
	wantAlpha := []agent.ReasoningEffort{agent.ReasoningLow, agent.ReasoningMedium, agent.ReasoningHigh}
	if caps, err := p.CheckModel(t.Context(), "alpha"); err != nil || caps.Tools != agent.ToolsSupported || caps.Local || caps.StaticWindow != 0 ||
		!slices.Equal(caps.ReasoningEfforts, wantAlpha) {
		t.Fatalf("capacités alpha : %+v, %v", caps, err)
	}
	wantBeta := []agent.ReasoningEffort{agent.ReasoningOff, agent.ReasoningOn}
	if caps, err := p.CheckModel(t.Context(), "beta"); err != nil || caps.Tools != agent.ToolsUnsupported || caps.Local ||
		!slices.Equal(caps.ReasoningEfforts, wantBeta) {
		t.Fatalf("capacités beta : %+v, %v", caps, err)
	}
	if caps, err := p.CheckModel(t.Context(), "gamma"); err != nil || caps.Tools != agent.ToolsUnsupported || caps.Local || len(caps.ReasoningEfforts) != 0 {
		t.Fatalf("capacités gamma : %+v, %v", caps, err)
	}
	if caps, err := p.CheckModel(t.Context(), "delta"); err != nil || caps.Tools != agent.ToolsUnknown || caps.Local || len(caps.ReasoningEfforts) != 0 {
		t.Fatalf("capacités delta : %+v, %v", caps, err)
	}
	if _, err := p.CheckModel(t.Context(), "invalid"); err == nil || strings.Contains(err.Error(), fakeOllamaCloudKey) {
		t.Fatalf("/api/show invalide accepté ou fuyant : %v", err)
	}
	if _, err := p.CheckModel(t.Context(), "Zeta"); !errors.Is(err, agent.ErrModelUnavailable) ||
		!strings.Contains(err.Error(), "-model '?'") || strings.Contains(err.Error(), ":cloud") || strings.Contains(err.Error(), fakeOllamaCloudKey) {
		t.Fatalf("modèle absent : %v", err)
	}
	if tagsCalls != 1 || showCalls != 6 || !strings.Contains(trace.String(), ">>> GET https://ollama.com/api/tags") ||
		!strings.Contains(trace.String(), ">>> POST https://ollama.com/api/show") {
		t.Fatalf("appels tags=%d show=%d, trace %q", tagsCalls, showCalls, trace.String())
	}
	assertOllamaCloudSafe(t, trace.String())
}

func TestOllamaCloudShowHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{
		{0, "could not reach"}, {401, "API key rejected"}, {402, "insufficient credits"},
		{403, "access forbidden"}, {404, "not found"}, {429, "rate limit reached"}, {307, "redirect refused"},
	} {
		t.Run(fmt.Sprintf("HTTP_%d", tc.status), func(t *testing.T) {
			var trace strings.Builder
			calls := 0
			body := &streamBody{Reader: strings.NewReader("Erreur brute :cloud avec " + fakeOllamaCloudKey)}
			p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
				calls++
				defer req.Body.Close()
				checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/api/show")
				if tc.status == 0 {
					return nil, errors.New("Authorization: Bearer " + fakeOllamaCloudKey)
				}
				return &http.Response{
					StatusCode: tc.status,
					Body:       body,
					Header:     http.Header{"Location": {"https://ailleurs.example/" + fakeOllamaCloudKey}},
				}, nil
			}, &trace)
			_, err := p.CheckModel(t.Context(), "exact")
			if calls != 1 || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), ":cloud") || (tc.status != 0 && !body.closed) {
				t.Fatalf("appels %d, erreur %v, corps fermé %t", calls, err, body.closed)
			}
			if tc.status == 401 && !errors.Is(err, ErrKeyRejected) {
				t.Fatalf("401 sans ErrKeyRejected : %v", err)
			}
			assertOllamaCloudSafe(t, trace.String()+err.Error())
		})
	}
}

func TestOllamaCloudCatalogEmptyOrInvalid(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		wantErr    bool
	}{
		{"vide", `{"models":[]}`, false},
		{"invalide", `<html>` + fakeOllamaCloudKey, true},
		{"nul", `{"models":null}`, true},
		{"sans nom", `{"models":[{}]}`, true},
		{"tronqué", `{"models":[{"name":"a"}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
				checkOllamaCloudRequest(t, req, http.MethodGet, "https://ollama.com/api/tags")
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			}, nil)
			ids, err := p.ListModels(t.Context())
			if tc.wantErr && (err == nil || strings.Contains(err.Error(), fakeOllamaCloudKey)) {
				t.Fatalf("catalogue invalide accepté : %v, %v", ids, err)
			}
			if !tc.wantErr && (err != nil || len(ids) != 0) {
				t.Fatalf("catalogue vide : %v, %v", ids, err)
			}
		})
	}
}

func TestOllamaCloudHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{
		{0, "could not reach"}, {401, "API key rejected"}, {402, "insufficient credits"},
		{403, "access forbidden"}, {404, "not found"}, {429, "rate limit reached"}, {307, "redirect refused"},
	} {
		for _, post := range []bool{false, true} {
			t.Run(fmt.Sprintf("HTTP_%d/post_%t", tc.status, post), func(t *testing.T) {
				var trace, output strings.Builder
				calls := 0
				body := &streamBody{Reader: strings.NewReader("Erreur brute avec " + fakeOllamaCloudKey)}
				p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
					calls++
					if post {
						defer req.Body.Close()
						checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/v1/responses")
					} else {
						checkOllamaCloudRequest(t, req, http.MethodGet, "https://ollama.com/api/tags")
					}
					if tc.status == 0 {
						return nil, errors.New("Authorization: Bearer " + fakeOllamaCloudKey)
					}
					return &http.Response{
						StatusCode: tc.status,
						Body:       body,
						Header:     http.Header{"Location": {"https://ailleurs.example/" + fakeOllamaCloudKey}},
					}, nil
				}, &trace)
				var err error
				if post {
					_, err = p.Chat(t.Context(), "exact", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, &output)
				} else {
					_, err = p.ListModels(t.Context())
				}
				if calls != 1 || err == nil || !strings.Contains(err.Error(), tc.want) || output.Len() != 0 || (tc.status != 0 && !body.closed) {
					t.Fatalf("appels %d, erreur %v, sortie %q, corps fermé %t", calls, err, output.String(), body.closed)
				}
				if tc.status == 401 && !errors.Is(err, ErrKeyRejected) {
					t.Fatalf("401 sans ErrKeyRejected : %v", err)
				}
				assertOllamaCloudSafe(t, trace.String()+err.Error())
			})
		}
	}
}

func TestOllamaCloudChat(t *testing.T) {
	for _, tc := range []struct {
		name, completed string
		wantUsage       bool
	}{
		{"avec mesures", `data: {"type":"response.output_text.delta","delta":" jour\n"}` + "\n\n" +
			`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":8,"output_tokens":2,"input_tokens_details":{"cached_tokens":0}}}}` + "\n\n", true},
		{"sans mesures", `data: {"type":"response.output_text.delta","delta":" jour\n"}` + "\n\n" +
			`data: {"type":"response.completed","response":{"status":"completed"}}` + "\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var answer, trace strings.Builder
			body := &streamBody{Reader: strings.NewReader(first), next: func() io.Reader {
				if answer.String() != " Bon" || !strings.Contains(trace.String(), `delta=" Bon"`) {
					t.Fatal("premier fragment non transmis avant la suite")
				}
				return strings.NewReader(tc.completed)
			}}
			p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/v1/responses")
				var payload struct {
					Model  string          `json:"model"`
					Input  []agent.Message `json:"input"`
					Stream bool            `json:"stream"`
				}
				decoder := json.NewDecoder(req.Body)
				decoder.DisallowUnknownFields()
				if err := decoder.Decode(&payload); err != nil || payload.Model != "exact" || !payload.Stream ||
					!slices.Equal(payload.Input, []agent.Message{{Role: "user", Content: "Q"}}) {
					t.Fatalf("requête Responses invalide : %+v (%v)", payload, err)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
			}, &trace)
			usage, err := p.Chat(t.Context(), "exact", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, &answer)
			if err != nil || !body.closed || answer.String() != " Bon jour\n" {
				t.Fatalf("texte %q, corps fermé %t, erreur %v", answer.String(), body.closed, err)
			}
			if tc.wantUsage {
				if usage.Input == nil || *usage.Input != 8 || usage.Output == nil || *usage.Output != 2 || usage.Cached == nil || *usage.Cached != 0 {
					t.Fatalf("mesures inattendues : %+v", usage)
				}
			} else if usage != (agent.Usage{}) {
				t.Fatalf("mesures absentes attendues, reçu %+v", usage)
			}
			if !strings.Contains(trace.String(), `<<< SSE "response.completed"`) {
				t.Fatal("trace de complétion manquante")
			}
			assertOllamaCloudSafe(t, trace.String())
		})
	}
}

func TestOllamaCloudChatReasoning(t *testing.T) {
	for _, tc := range []struct {
		effort agent.ReasoningEffort
		want   string
		hasKey bool
	}{
		{agent.ReasoningDefault, "", false},
		{agent.ReasoningLow, `"low"`, true},
		{agent.ReasoningOn, "true", true},
		{agent.ReasoningOff, "false", true},
	} {
		t.Run(string(tc.effort), func(t *testing.T) {
			p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/v1/responses")
				var raw map[string]json.RawMessage
				if err := json.NewDecoder(req.Body).Decode(&raw); err != nil {
					t.Fatal(err)
				}
				got, exists := raw["think"]
				if exists != tc.hasKey || (tc.hasKey && string(got) != tc.want) {
					t.Fatalf("think=%s (present=%t), attendu %s (present=%t)", got, exists, tc.want, tc.hasKey)
				}
				body := first + `data: {"type":"response.completed","response":{"status":"completed"}}` + "\n\n"
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			}, nil)
			if _, err := p.Chat(t.Context(), "exact", agent.Prompt{Reasoning: tc.effort}, io.Discard); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOllamaCloudRefusesKeyInArgumentsOrPayload(t *testing.T) {
	var trace strings.Builder
	p := ollamaCloudForTest(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("appel réseau avec une clé dans les données")
		return nil, nil
	}, &trace)
	if _, err := p.CheckModel(t.Context(), fakeOllamaCloudKey); err == nil {
		t.Fatal("clé acceptée dans -model")
	}
	if _, err := p.Chat(t.Context(), fakeOllamaCloudKey, agent.Prompt{}, io.Discard); err == nil {
		t.Fatal("clé acceptée comme modèle")
	}
	prompt := agent.Prompt{Messages: []agent.Message{{Role: "user", Content: fakeOllamaCloudKey}}}
	if _, err := p.Chat(t.Context(), "exact", prompt, io.Discard); err == nil {
		t.Fatal("requête contenant la clé acceptée")
	}
	if trace.Len() != 0 {
		t.Fatalf("trace émise avant blocage : %q", trace.String())
	}
}

type failedOllamaCloudWriter struct{ err error }

func (w failedOllamaCloudWriter) Write([]byte) (int, error) { return 0, w.err }

func TestOllamaCloudStreamFailures(t *testing.T) {
	writeErr := errors.New("écriture impossible")
	for _, tc := range []struct {
		name, end string
		cause     error
	}{
		{name: "coupure"},
		{name: "incomplète", end: `data: {"type":"response.incomplete"}` + "\n\n"},
		{name: "annulation", end: last, cause: context.Canceled},
		{name: "écriture", end: last, cause: writeErr},
		{name: "erreur brute", end: `data: {"type":"error","code":"` + fakeOllamaCloudKey + `","message":"Authorization: Bearer ` + fakeOllamaCloudKey + `"}` + "\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			var trace, answer strings.Builder
			body := &streamBody{Reader: strings.NewReader(first), next: func() io.Reader {
				if tc.cause == context.Canceled {
					cancel()
				}
				return strings.NewReader(tc.end)
			}}
			p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				calls++
				checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/v1/responses")
				return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
			}, &trace)
			var out io.Writer = &answer
			if tc.cause == writeErr {
				out = failedOllamaCloudWriter{writeErr}
			}
			usage, err := p.Chat(ctx, "exact", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, out)
			if err == nil || !strings.Contains(err.Error(), "stream error") || (tc.cause != nil && !errors.Is(err, tc.cause)) ||
				usage != (agent.Usage{}) || !body.closed || calls != 1 || (tc.cause != writeErr && answer.String() != " Bon") {
				t.Fatalf("texte %q, usage %+v, erreur %v, appels %d, fermé %t", answer.String(), usage, err, calls, body.closed)
			}
			assertOllamaCloudSafe(t, trace.String()+err.Error())
		})
	}
}

func TestOllamaCloudContextWindowError(t *testing.T) {
	stream := `data: {"type":"response.failed","response":{"error":{"code":"context_length_exceeded","message":"` + fakeOllamaCloudKey + `"}}}` + "\n\n"
	p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/v1/responses")
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(stream))}, nil
	}, nil)
	_, err := p.Chat(t.Context(), "exact", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard)
	if !errors.Is(err, agent.ErrContextWindowExceeded) || strings.Contains(err.Error(), fakeOllamaCloudKey) {
		t.Fatalf("dépassement de contexte non reconnu ou fuyant : %v", err)
	}
	body := &streamBody{Reader: strings.NewReader(`{"error":{"code":"context_length_exceeded","message":"` + fakeOllamaCloudKey + `"}}`)}
	bad := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/v1/responses")
		return &http.Response{StatusCode: http.StatusBadRequest, Body: body}, nil
	}, nil)
	_, err = bad.Chat(t.Context(), "exact", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, io.Discard)
	if !errors.Is(err, agent.ErrContextWindowExceeded) || strings.Contains(err.Error(), fakeOllamaCloudKey) || !body.closed {
		t.Fatalf("dépassement HTTP non reconnu ou fuyant : %v", err)
	}
}

func TestOllamaCloudToolRequestNeedsOfferedTools(t *testing.T) {
	const call = `data: {"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3},"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"echo","status":"completed","arguments":"{\"word\":\"abricot\"}"}]}}` + "\n\n"
	tool := agent.ToolDefinition{Name: "echo", Description: "Répète un mot.", Parameters: map[string]agent.ToolParameter{"word": {Type: "string"}}}
	var trace strings.Builder
	p := ollamaCloudForTest(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		checkOllamaCloudRequest(t, req, http.MethodPost, "https://ollama.com/v1/responses")
		var raw struct {
			Tools []json.RawMessage `json:"tools"`
		}
		if err := json.NewDecoder(req.Body).Decode(&raw); err != nil || len(raw.Tools) != 1 ||
			!strings.Contains(string(raw.Tools[0]), `"name":"echo"`) || strings.Contains(string(raw.Tools[0]), "web_search") {
			t.Fatalf("outils transmis inattendus : %s (%v)", raw.Tools, err)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(call))}, nil
	}, &trace)
	usage, err := p.Chat(t.Context(), "exact", agent.Prompt{Tools: []agent.ToolDefinition{tool}}, io.Discard)
	var requests *agent.ToolRequests
	if !errors.As(err, &requests) || len(requests.Calls) != 1 || requests.Calls[0].CallID != "call_1" || requests.Calls[0].Incomplete ||
		usage.Input == nil || *usage.Input != 10 || usage.Output == nil || *usage.Output != 3 {
		t.Fatalf("appel d’outil ou mesures : %+v, %v", usage, err)
	}
	assertOllamaCloudSafe(t, trace.String())
}
