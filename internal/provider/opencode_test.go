package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/version"
)

const (
	fakeOpenCodeKey = "oc_sk_fictive-ne-pas-afficher"
	fakeSession     = "session-fictive-ne-pas-tracer"
	paidChatFields  = `"type":"chat","modalities":{"input":["text","image/png"],"output":["text"]},"cost":{"text":{"input":{"price":1},"output":{"price":2}}}`
)

func openCodeForTest(t *testing.T, roundTrip transportFunc, trace io.Writer) Catalog {
	t.Helper()
	return openCodeOfferForTest(t, "opencode", roundTrip, trace)
}

func openCodeOfferForTest(t *testing.T, name string, roundTrip transportFunc, trace io.Writer) Catalog {
	t.Helper()
	var log func(string, ...any)
	if trace != nil {
		log = func(format string, args ...any) { fmt.Fprintf(trace, format, args...) }
	}
	p, err := New(name, "", fakeOpenCodeKey, &http.Client{Transport: roundTrip}, log)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func checkOpenCodeHTTP(t *testing.T, req *http.Request, method, url, session string) {
	t.Helper()
	if req.Method != method || req.URL.String() != url || req.Header.Get("Authorization") != "Bearer "+fakeOpenCodeKey ||
		req.Header.Get("User-Agent") != "Maki/"+version.Tag || req.Header.Get("x-opencode-session") != session || req.Header.Get("x-api-key") != "" {
		t.Fatalf("destination, méthode ou en-têtes incorrects : %s %s", req.Method, req.URL)
	}
	if method == http.MethodPost {
		if req.GetBody != nil || req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "text/event-stream" {
			t.Fatal("requête Responses incorrecte ou rejouable")
		}
	} else if req.Body != nil && req.Body != http.NoBody {
		t.Fatal("le catalogue ne reçoit pas de corps")
	}
}

func TestOpenCodeMissingOrInvalidKey(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("appel réseau sans clé valide")
		return nil, nil
	})}
	for _, tc := range []struct{ key, want string }{
		{"", "missing"}, {"\t ", "missing"}, {"invalide\nconfidentiel", "invalid"},
	} {
		t.Setenv("OPENCODE_API_KEY", fakeOpenCodeKey)
		p, err := New("opencode", "", tc.key, client, nil)
		if p != nil || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "confidentiel") ||
			strings.Contains(err.Error(), "OPENCODE_API_KEY") {
			t.Fatalf("fournisseur créé ou erreur incorrecte : %T, %v", p, err)
		}
	}
}

func TestOpenCodeCatalog(t *testing.T) {
	const mixed = `{"object":"list","data":[
		{"id":"zeta-free","limit":{"context":65536},"capabilities":{"tools":{"supported":false}},"api":{"messages":{"base_url":"https://ignore.example/"}},` + paidChatFields + `},
		{"id":"alpha","limit":{"context":"inconnue"},"capabilities":{"tools":{"supported":true}},` + paidChatFields + `},
		{"id":"inconnu",` + paidChatFields + `},
		{"id":"nom-ordinaire","type":"chat","modalities":{"input":["text"],"output":["text"]},"cost":{"text":{"input":{"price":0},"output":{"price":0}}}},
		{"id":"unknown-price","type":"chat","modalities":{"input":["text"],"output":["text"]},"cost":{"text":{"input":{"price":1}}}},
		{"id":"embedding","type":"embedding","modalities":{"input":["text"],"output":["text"]},"cost":{"text":{"input":{"price":1},"output":{"price":2}}}},
		{"id":"image-only","type":"chat","modalities":{"input":["text"],"output":["image/png"]},"cost":{"text":{"input":{"price":1},"output":{"price":2}}}},
		{"id":"no-metadata","object":"model"},
		{"id":"dup",` + paidChatFields + `}, {"id":"dup","type":7},
		{"id":"bad\nline",` + paidChatFields + `}, {"id":"` + fakeOpenCodeKey + `",` + paidChatFields + `}, null
	]}`
	var trace strings.Builder
	calls := 0
	p := openCodeForTest(t, func(req *http.Request) (*http.Response, error) {
		calls++
		checkOpenCodeHTTP(t, req, "GET", "https://opencode.ai/inference/v1/models", "")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(mixed))}, nil
	}, &trace)
	if ids, err := p.ListModels(t.Context()); !slices.Equal(ids, []string{"alpha", "inconnu", "zeta-free"}) || err != nil {
		t.Fatalf("catalogue = %v, erreur = %v", ids, err)
	}
	if caps, err := p.CheckModel(t.Context(), "alpha"); err != nil || caps.Tools != agent.ToolsSupported || caps.StaticWindow != 0 {
		t.Fatalf("capacités alpha : %+v (%v)", caps, err)
	}
	if caps, err := p.CheckModel(t.Context(), "zeta-free"); err != nil || caps.Tools != agent.ToolsUnsupported || caps.StaticWindow != 65536 {
		t.Fatalf("capacités zeta-free : %+v (%v)", caps, err)
	}
	if caps, err := p.CheckModel(t.Context(), "inconnu"); err != nil || caps.Tools != agent.ToolsUnknown {
		t.Fatalf("capacités inconnu : %+v (%v)", caps, err)
	}
	if _, err := p.CheckModel(t.Context(), "Zeta-free"); !errors.Is(err, agent.ErrModelUnavailable) {
		t.Fatalf("l’identifiant exact n’a pas été vérifié : %v", err)
	}
	if calls != 5 || strings.Contains(trace.String(), "ignore.example") || strings.Contains(trace.String(), fakeOpenCodeKey) || strings.Contains(trace.String(), "Authorization") {
		t.Fatal("appel ou trace de catalogue inattendu")
	}
}

func TestOpenCodeUnusableCatalog(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"data":[{"id":"metadata-absente","object":"model"}]}`, "no verifiable"},
		{`{"data":[]}`, "no verifiable"},
		{`{"data":null}`, "invalid catalog"},
		{`<html>` + fakeOpenCodeKey, "invalid catalog"},
	} {
		p := openCodeForTest(t, func(req *http.Request) (*http.Response, error) {
			checkOpenCodeHTTP(t, req, "GET", "https://opencode.ai/inference/v1/models", "")
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}, nil)
		if ids, err := p.ListModels(t.Context()); len(ids) != 0 || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), fakeOpenCodeKey) {
			t.Fatalf("catalogue invalide non signalé : %v, %v", ids, err)
		}
	}
}

func TestOpenCodeHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{
		{0, "could not reach"}, {401, "API key rejected"}, {402, "insufficient credits"},
		{403, "forbidden"}, {429, "rate limit reached"}, {307, "redirect refused"},
	} {
		for _, post := range []bool{false, true} {
			t.Run(fmt.Sprintf("HTTP_%d/post_%t", tc.status, post), func(t *testing.T) {
				var trace, output strings.Builder
				calls := 0
				body := &streamBody{Reader: strings.NewReader("Erreur brute avec " + fakeOpenCodeKey)}
				p := openCodeForTest(t, func(req *http.Request) (*http.Response, error) {
					calls++
					if post {
						defer req.Body.Close()
						checkOpenCodeHTTP(t, req, "POST", "https://opencode.ai/inference/openai/v1/responses", fakeSession)
					} else {
						checkOpenCodeHTTP(t, req, "GET", "https://opencode.ai/inference/v1/models", "")
					}
					if tc.status == 0 {
						return nil, errors.New("Authorization: Bearer " + fakeOpenCodeKey)
					}
					return &http.Response{StatusCode: tc.status, Body: body, Header: http.Header{"Location": {"https://elsewhere.example/" + fakeOpenCodeKey}}}, nil
				}, &trace)
				var err error
				if post {
					_, err = p.Chat(t.Context(), "exact", agent.Prompt{SessionID: fakeSession}, &output)
				} else {
					_, err = p.ListModels(t.Context())
				}
				if calls != 1 || err == nil || !strings.Contains(err.Error(), tc.want) || output.Len() != 0 || (tc.status != 0 && !body.closed) {
					t.Fatalf("appels %d, erreur %v, sortie %q, corps fermé %t", calls, err, output.String(), body.closed)
				}
				assertOpenCodeSafe(t, trace.String()+err.Error())
			})
		}
	}
}

func assertOpenCodeSafe(t *testing.T, text string) {
	t.Helper()
	for _, hidden := range []string{fakeOpenCodeKey, fakeSession, "Authorization", "Bearer", "x-opencode-session", "elsewhere.example"} {
		if strings.Contains(text, hidden) {
			t.Fatal("donnée confidentielle dans une sortie")
		}
	}
}

func TestOpenCodeRefusesKeyInPayload(t *testing.T) {
	var trace strings.Builder
	p := openCodeForTest(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("envoi d’un corps contenant la clé")
		return nil, nil
	}, &trace)
	prompt := agent.Prompt{SessionID: fakeSession, Messages: []agent.Message{{Role: "user", Content: fakeOpenCodeKey}}}
	if _, err := p.Chat(t.Context(), "exact", prompt, io.Discard); err == nil || trace.Len() != 0 {
		t.Fatal("une question contenant la clé doit être refusée sans trace")
	}
}

func TestOpenCodeUnexpectedTool(t *testing.T) {
	const call = `data: {"type":"response.completed","response":{"output":[{"type":"function_call","id":"item","call_id":"call","name":"read","arguments":"` + fakeOpenCodeKey + `"}]}}` + "\n\n"
	var trace strings.Builder
	p := openCodeForTest(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(first + call))}, nil
	}, &trace)
	_, err := p.Chat(t.Context(), "exact", agent.Prompt{SessionID: fakeSession}, io.Discard)
	var requests *agent.ToolRequests
	if err == nil || !strings.Contains(err.Error(), "not executed") || errors.As(err, &requests) {
		t.Fatal("un appel d’outil inattendu ne doit pas transmettre ses arguments à la vue")
	}
	assertOpenCodeSafe(t, trace.String()+err.Error())
}

func TestOpenCodeToolRoundTripAndSecretFilter(t *testing.T) {
	const call = `data: {"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3},"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"echo","status":"completed","arguments":"{\"word\":\"abricot\"}"}]}}` + "\n\n"
	const leak = `data: {"type":"response.completed","response":{"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"echo","status":"completed","arguments":"{\"word\":\"` + fakeOpenCodeKey + `\"}"}]}}` + "\n\n"
	tool := agent.ToolDefinition{Name: "echo", Description: "Répète un mot.", Parameters: map[string]agent.ToolParameter{"word": {Type: "string"}}}
	for _, offer := range []string{"opencode", "opencode-go"} {
		t.Run(offer, func(t *testing.T) {
			stream := call
			p := openCodeOfferForTest(t, offer, func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(stream))}, nil
			}, nil)
			prompt := agent.Prompt{SessionID: fakeSession, Tools: []agent.ToolDefinition{tool}}
			usage, err := p.Chat(t.Context(), "exact", prompt, io.Discard)
			var requests *agent.ToolRequests
			if !errors.As(err, &requests) || len(requests.Calls) != 1 || requests.Calls[0].CallID != "call_1" || requests.Calls[0].Incomplete ||
				usage.Input == nil || *usage.Input != 10 || usage.Output == nil || *usage.Output != 3 {
				t.Fatalf("appel ou mesures OpenCode : %+v, %v", usage, err)
			}
			stream = leak
			_, err = p.Chat(t.Context(), "exact", prompt, io.Discard)
			if err == nil || errors.As(err, &requests) {
				t.Fatalf("fuite de clé dans un appel d’outil non bloquée : %v", err)
			}
			assertOpenCodeSafe(t, err.Error())
		})
	}
	var trace strings.Builder
	p := openCodeForTest(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		checkOpenCodeHTTP(t, req, "POST", "https://opencode.ai/inference/openai/v1/responses", fakeSession)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`data: {"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3},"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"echo","status":"completed","arguments":"{\"word\":\"abricot\"}"}]}}` + "\n\n"))}, nil
	}, &trace)
	_, err := p.Chat(t.Context(), "exact", agent.Prompt{SessionID: fakeSession, Tools: []agent.ToolDefinition{tool}}, io.Discard)
	var requests *agent.ToolRequests
	if !errors.As(err, &requests) || len(requests.Calls) != 1 || !strings.Contains(trace.String(), `"tools"`) || !strings.Contains(trace.String(), `<<< SSE "response.completed"`) {
		t.Fatalf("outils OpenCode non tracés en mode debug : err=%v trace=%q", err, trace.String())
	}
	assertOpenCodeSafe(t, trace.String())
}

func TestOpenCodeStream(t *testing.T) {
	var answer, trace strings.Builder
	const completed = `data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":8,"output_tokens":2,"input_tokens_details":{"cached_tokens":0},"opencode":{"tokens":{"input":1000,"output":2000,"cache_read":500}}}}}` + "\n\n"
	body := &streamBody{Reader: strings.NewReader(first), next: func() io.Reader {
		if answer.String() != " Bon" || !strings.Contains(trace.String(), `delta=" Bon"`) {
			t.Fatal("premier fragment non livré avant la suite")
		}
		return strings.NewReader(completed)
	}}
	p := openCodeForTest(t, func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		checkOpenCodeHTTP(t, req, "POST", "https://opencode.ai/inference/openai/v1/responses", fakeSession)
		return &http.Response{StatusCode: 200, Body: body}, nil
	}, &trace)
	prompt := agent.Prompt{SessionID: fakeSession, Instructions: "Consigne de test", Messages: []agent.Message{{Role: "user", Content: "Question"}}}
	usage, err := p.Chat(t.Context(), "exact", prompt, &answer)
	if err != nil || answer.String() != " Bon" || !body.closed || usage.Input == nil || *usage.Input != 8 ||
		usage.Output == nil || *usage.Output != 2 || usage.Cached == nil || *usage.Cached != 0 {
		t.Fatalf("flux = %q, usage = %+v, erreur = %v", answer.String(), usage, err)
	}
	if !strings.Contains(trace.String(), "Consigne de test") || !strings.Contains(trace.String(), "response.completed") {
		t.Fatal("trace de requête ou de complétion manquante")
	}
	assertOpenCodeSafe(t, trace.String())
}

type failedOpenCodeWriter struct{ err error }

func (w failedOpenCodeWriter) Write([]byte) (int, error) { return 0, w.err }

func TestOpenCodeStreamFailures(t *testing.T) {
	writeErr := errors.New("écriture impossible")
	for _, tc := range []struct {
		name, end string
		cause     error
	}{
		{name: "coupure"},
		{name: "annulation", end: last, cause: context.Canceled},
		{name: "écriture", end: last, cause: writeErr},
		{name: "erreur brute", end: `data: {"type":"error","code":"` + fakeOpenCodeKey + `","message":"Authorization: Bearer ` + fakeOpenCodeKey + `"}` + "\n\n"},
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
			p := openCodeForTest(t, func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				calls++
				return &http.Response{StatusCode: 200, Body: body}, nil
			}, &trace)
			var out io.Writer = &answer
			if tc.cause == writeErr {
				out = failedOpenCodeWriter{writeErr}
			}
			usage, err := p.Chat(ctx, "exact", agent.Prompt{SessionID: fakeSession}, out)
			if err == nil || !strings.Contains(err.Error(), "stream error") || (tc.cause != nil && !errors.Is(err, tc.cause)) ||
				usage != (agent.Usage{}) || !body.closed || calls != 1 || (tc.cause != writeErr && answer.String() != " Bon") {
				t.Fatalf("texte %q, usage %+v, erreur %v, appels %d, fermé %t", answer.String(), usage, err, calls, body.closed)
			}
			assertOpenCodeSafe(t, trace.String()+err.Error())
		})
	}
}
