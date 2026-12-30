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

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLocalModelCatalogs(t *testing.T) {
	for _, tc := range []struct{ name, path, list, empty, invalid string }{
		{"ollama", "/api/tags", `{"models":[{"name":"a:1"},{"name":"b"}]}`, `{"models":[]}`, `{"models":[{}]}`},
		{"omlx", "/v1/models", `{"data":[{"id":"a:1"},{"id":"b"}]}`, `{"data":[]}`, `{"data":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, body := range []string{tc.list, tc.empty, tc.invalid} {
				api := localAPI{baseURL: "http://test", client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
					if r.Method != http.MethodGet || r.URL.Path != tc.path || r.Body != nil && r.Body != http.NoBody {
						t.Fatalf("unexpected catalogue request: %s %s", r.Method, r.URL)
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}}
				var p Catalog = ollama{api}
				if tc.name == "omlx" {
					p = omlx{api}
				}
				got, err := p.ListModels(t.Context())
				switch body {
				case tc.invalid:
					if err == nil {
						t.Fatal("accepted invalid catalogue")
					}
				case tc.empty:
					if err != nil || len(got) != 0 {
						t.Fatalf("empty catalogue: %v, %v", got, err)
					}
				default:
					if err != nil || !slices.Equal(got, []string{"a:1", "b"}) {
						t.Fatalf("catalogue: %v, %v", got, err)
					}
				}
			}
		})
	}
}

func TestInvalidContextWindow(t *testing.T) {
	for _, value := range []string{"null", "0", "-1", `"invalide"`, "1.5"} {
		t.Run(value, func(t *testing.T) {
			api := localAPI{baseURL: "http://test", client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				body := `{"models":[{"name":"test","context_length":` + value + `}]}`
				if r.URL.Path == "/v1/models" {
					body = `{"data":[{"id":"test","max_model_len":` + value + `}]}`
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			if _, err := (omlx{api}).CheckModel(t.Context(), "test"); err != nil {
				t.Fatal(err)
			}
			if (omlx{api}).ContextWindow(t.Context(), "test") != nil || (ollama{api}).ContextWindow(t.Context(), "test") != nil {
				t.Fatalf("fenêtre invalide acceptée : %s", value)
			}
		})
	}
}

func TestUnknownProvider(t *testing.T) {
	if _, err := New("autre", "", "", nil, nil); err == nil || !strings.Contains(err.Error(), "autre") {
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
		{0, "is Ollama running"},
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
		provider, err := New("ollama", "", "", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = provider.CheckModel(t.Context(), "test:1")
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "test:1") {
			t.Errorf("statut %d : obtenu %v, attendu %q et le nom du modèle", tc.status, err, tc.want)
		}
	}
}

func captureEncoded() (context.Context, func() *agent.EncodedRequest) {
	var captured *agent.EncodedRequest
	ctx := agent.ObserveEncodedRequest(context.Background(), func(request agent.EncodedRequest) {
		request.Segments = append([]agent.EncodedSegment(nil), request.Segments...)
		captured = &request
	})
	return ctx, func() *agent.EncodedRequest { return captured }
}

func segmentKinds(request *agent.EncodedRequest) string {
	if request == nil {
		return ""
	}
	parts := make([]string, len(request.Segments))
	for i, segment := range request.Segments {
		parts[i] = string(segment.Kind)
	}
	return strings.Join(parts, ",")
}

func TestFinalizedMetadataCapturedForResponsesAndChatCompletions(t *testing.T) {
	const responseStream = `data: {"type":"response.output_text.delta","delta":"ok"}` + "\n\n" +
		`data: {"type":"response.completed"}` + "\n\n"
	var bodies [][]byte
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.Path != "/v1/responses" {
			t.Fatalf("route inattendue : %s %s", req.Method, req.URL)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, body)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(responseStream))}, nil
	})}
	p, err := New("ollama", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	prompt := agent.Prompt{
		Instructions: "instructions secrètes",
		Messages:     []agent.Message{{Role: "user", Content: "question secrète"}},
		Tools:        []agent.ToolDefinition{{Name: "read", Description: "lire", Parameters: map[string]agent.ToolParameter{"path": {Type: "string"}}}},
	}
	ctx, captured := captureEncoded()
	if _, err := p.Chat(ctx, "m", prompt, io.Discard); err != nil {
		t.Fatal(err)
	}
	base := captured()
	if base == nil || base.Route != agent.RouteResponses || segmentKinds(base) != "instructions,tools,message" {
		t.Fatalf("métadonnées Responses par défaut : %+v", base)
	}
	prompt.Reasoning = agent.ReasoningHigh
	ctx, captured = captureEncoded()
	if _, err := p.Chat(ctx, "m", prompt, io.Discard); err != nil {
		t.Fatal(err)
	}
	high := captured()
	if high == nil || high.Route != agent.RouteResponses || segmentKinds(high) != "parameters,instructions,tools,message" {
		t.Fatalf("métadonnées Responses avec raisonnement : %+v", high)
	}
	if len(bodies) != 2 || !strings.Contains(string(bodies[1]), `"think":"high"`) {
		t.Fatalf("corps finalisés : %s", bodies)
	}
	if base.Segments[0].Fingerprint != high.Segments[1].Fingerprint ||
		base.Segments[1].Fingerprint != high.Segments[2].Fingerprint ||
		base.Segments[2].Fingerprint != high.Segments[3].Fingerprint {
		t.Fatal("le raisonnement a modifié les autres segments")
	}
	if strings.Contains(fmt.Sprintf("%+v", high), "secrète") || strings.Contains(fmt.Sprintf("%+v", high), "read") {
		t.Fatal("contenu exposé dans les métadonnées")
	}

	var chatBodies [][]byte
	chatClient := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.Path != "/v1/chat/completions" {
			t.Fatalf("route inattendue : %s %s", req.Method, req.URL)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		chatBodies = append(chatBodies, body)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(chatOK("ok")))}, nil
	})}
	llama, err := New("llama-cpp", "", "", chatClient, nil)
	if err != nil {
		t.Fatal(err)
	}
	chatPrompt := agent.Prompt{Instructions: "système", Messages: []agent.Message{{Role: "user", Content: "question"}}}
	ctx, captured = captureEncoded()
	if _, err := llama.Chat(ctx, "alias", chatPrompt, io.Discard); err != nil {
		t.Fatal(err)
	}
	chatBase := captured()
	if chatBase == nil || chatBase.Route != agent.RouteChatCompletions || segmentKinds(chatBase) != "instructions,message" {
		t.Fatalf("métadonnées Chat Completions par défaut : %+v", chatBase)
	}
	chatPrompt.Reasoning = agent.ReasoningHigh
	ctx, captured = captureEncoded()
	if _, err := llama.Chat(ctx, "alias", chatPrompt, io.Discard); err != nil {
		t.Fatal(err)
	}
	chatHigh := captured()
	if chatHigh == nil || chatHigh.Route != agent.RouteChatCompletions || segmentKinds(chatHigh) != "parameters,instructions,message" {
		t.Fatalf("métadonnées Chat Completions avec raisonnement : %+v", chatHigh)
	}
	if len(chatBodies) != 2 || !strings.Contains(string(chatBodies[1]), `"reasoning_effort":"high"`) {
		t.Fatalf("corps Chat Completions finalisés : %s", chatBodies)
	}
	if chatBase.Segments[0].Fingerprint != chatHigh.Segments[1].Fingerprint ||
		chatBase.Segments[1].Fingerprint != chatHigh.Segments[2].Fingerprint {
		t.Fatal("reasoning_effort a modifié les autres segments")
	}
}
