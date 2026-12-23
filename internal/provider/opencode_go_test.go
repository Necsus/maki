package provider

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestOpenCodeGoFailures(t *testing.T) {
	const refused = `{"type":"error","error":{"type":"EntitlementError","message":"OpenCode Go subscription required.","details":"réponse brute"}}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"accès", 403, refused, "OpenCode Go subscription required."},
		{"limite temporaire", 429, `{"error":{"message":"Too many requests. Try again shortly."}}`, "Too many requests. Try again shortly."},
		{"quota", 429, `{"error":{"code":429,"message":"Monthly Go allowance exhausted."}}`, "Monthly Go allowance exhausted."},
		{"fenêtre dépassée", 400, `{"error":{"code":"context_length_exceeded","message":"réponse brute"}}`, "fenêtre de contexte dépassée (HTTP 400)"},
		{"sans motif", 429, `réponse brute`, "limite de requêtes atteinte (HTTP 429)"},
		{"clé et session", 403, `{"error":{"message":"Authorization: Bearer ` + fakeOpenCodeKey + ` / ` + fakeSession + `"}}`, "accès interdit (HTTP 403)"},
		{"contrôle terminal", 403, `{"error":{"message":"\u001b[0mréponse brute"}}`, "accès interdit (HTTP 403)"},
		{"corps trop long", 429, strings.Repeat(" ", 8<<10) + `{"error":{"message":"réponse brute"}}`, "limite de requêtes atteinte (HTTP 429)"},
		{"redirection", 307, refused, "redirection refusée (HTTP 307)"},
		{"erreur SSE", 200, "data: {\"type\":\"error\",\"message\":\"Weekly Go allowance exhausted.\",\"code\":\"réponse brute\"}\n\n", "Weekly Go allowance exhausted."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &streamBody{Reader: strings.NewReader(tc.body)}
			var trace, output strings.Builder
			calls := 0
			p := openCodeOfferForTest(t, "opencode-go", func(req *http.Request) (*http.Response, error) {
				calls++
				defer req.Body.Close()
				checkOpenCodeHTTP(t, req, "POST", "https://opencode.ai/inference/go/openai/v1/responses", fakeSession)
				return &http.Response{StatusCode: tc.status, Body: body, Header: http.Header{"Location": {"https://opencode.ai/inference/openai/v1/responses"}}}, nil
			}, &trace)
			_, err := p.Chat(t.Context(), "commun", agent.Prompt{SessionID: fakeSession}, &output)
			if calls != 1 || err == nil || !strings.Contains(err.Error(), tc.want) || output.Len() != 0 || !body.closed {
				t.Fatalf("appels %d, erreur %v, sortie %q, corps fermé %t", calls, err, output.String(), body.closed)
			}
			assertOpenCodeSafe(t, trace.String()+err.Error())
			if strings.Contains(err.Error(), "réponse brute") || strings.Contains(trace.String(), tc.want) {
				t.Fatal("le contenu de l’erreur ne doit pas être exposé brut ou tracé")
			}
		})
	}
}

func TestOpenCodeGoCatalogAccessDenied(t *testing.T) {
	calls := 0
	p := openCodeOfferForTest(t, "opencode-go", func(req *http.Request) (*http.Response, error) {
		calls++
		checkOpenCodeHTTP(t, req, "GET", "https://opencode.ai/inference/go/v1/models", "")
		body := `{"type":"error","error":{"type":"EntitlementError","message":"OpenCode Go subscription required."}}`
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader(body))}, nil
	}, nil)
	_, err := p.ListModels(t.Context())
	if calls != 1 || fmt.Sprint(err) != "OpenCode Go : OpenCode Go subscription required. (HTTP 403)" {
		t.Fatalf("appels %d, erreur %v", calls, err)
	}
}
