package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

type previousProvider struct{}

func (previousProvider) CheckModel(context.Context, string) (agent.ModelCapabilities, error) {
	return agent.ModelCapabilities{Tools: agent.ToolsUnsupported}, nil
}

func (previousProvider) Chat(_ context.Context, _ string, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
	_, err := io.WriteString(out, "réponse locale")
	return agent.Usage{}, err
}

func TestChatDoesNotRedirectReadData(t *testing.T) {
	p := connectedProvider(t)
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != apiURL+"/responses" {
			t.Fatalf("requête redirigée : %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Body: http.NoBody,
			Header: http.Header{"Location": {"https://elsewhere.example/responses"}}}, nil
	})
	prompt := agent.Prompt{Messages: []agent.Message{{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{{Output: "extrait fictif"}}}}}}
	if _, err := p.Chat(t.Context(), "test", prompt, io.Discard); err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("redirection non refusée : %v", err)
	}
}

func TestConversationRequests(t *testing.T) {
	p := connectedProvider(t)
	var inputs [][]agent.Message
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/models" && len(inputs) == 0 {
			return reply(200, `{"models":[{"slug":"test","visibility":"list","max_context_window":65536}]}`)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" {
			t.Fatalf("requête inattendue : %s %s", r.Method, r.URL.Path)
		}
		var request struct {
			Model        string          `json:"model"`
			Instructions *string         `json:"instructions"`
			Input        []agent.Message `json:"input"`
			Stream       bool            `json:"stream"`
			Store        *bool           `json:"store"`
		}
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		if err := d.Decode(&request); err != nil || len(request.Input) == 0 || !request.Stream || request.Store == nil || *request.Store {
			t.Fatalf("requête Responses inattendue : %+v (%v)", request, err)
		}
		inputs = append(inputs, request.Input)
		question := request.Input[len(request.Input)-1].Content
		if question == "script" {
			if request.Instructions != nil {
				t.Fatal("instruction transmise en mode indépendant")
			}
		} else if request.Instructions == nil || *request.Instructions != agent.SystemInstructions {
			t.Fatal("instruction interactive absente ou modifiée")
		}
		switch question {
		case "coupure":
			return reply(200, fragment)
		case "refus":
			return reply(400, `{"error":{"code":"context_length_exceeded"}}`)
		}
		return reply(200, fragment+`data: {"type":"response.output_text.delta","delta":"jour  \n ! "}`+"\n\n"+
			`data: {"type":"response.completed","response":{"usage":{"input_tokens":12400,"output_tokens":842,"input_tokens_details":{"cached_tokens":10240}}}}`+"\n\n")
	})
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	current := &agent.Conversation{}
	var expected []agent.Message
	for i := range 11 {
		if i == 1 {
			for _, q := range []string{"coupure", "refus"} {
				calls := len(inputs)
				next, err := a.Ask(t.Context(), current, q, io.Discard)
				if err == nil || next != nil || len(inputs) != calls+1 || !slices.Equal(current.Messages, expected) {
					t.Fatalf("%s : tour conservé ou rejoué (%v)", q, err)
				}
				if want := append(slices.Clone(expected), agent.Message{Role: "user", Content: q}); !slices.Equal(inputs[calls], want) {
					t.Fatalf("tour interrompu : input = %#v, attendu %#v", inputs[calls], want)
				}
				if q == "refus" && !strings.Contains(err.Error(), "contexte") {
					t.Fatal(err)
				}
			}
		}
		q := fmt.Sprintf(" Q%d\n suite ", i+1)
		next, err := a.Ask(t.Context(), current, q, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		expected = append(expected, agent.Message{Role: "user", Content: q})
		if got := inputs[len(inputs)-1]; !slices.Equal(got, expected) {
			t.Fatalf("tour %d : input = %#v, attendu %#v", i+1, got, expected)
		}
		expected = append(expected, agent.Message{Role: "assistant", Content: "Bonjour  \n ! "})
		if e := next.Estimate; e == nil || e.Occupied == nil || *e.Occupied != 13242 || e.Window != nil {
			t.Fatalf("tour %d : estimation incorrecte sans fenêtre vérifiée : %+v", i+1, e)
		}
		u := next.Usage
		if !slices.Equal(next.Messages, expected) || u.Input == nil || *u.Input != 12400 || u.Output == nil || *u.Output != 842 || u.Cached == nil || *u.Cached != 10240 {
			t.Fatalf("tour %d : historique ou mesures incorrects", i+1)
		}
		current = next
	}
	local, err := agent.New(t.Context(), previousProvider{}, "local")
	if err != nil {
		t.Fatal(err)
	}
	fromLocal, err := local.Ask(t.Context(), &agent.Conversation{}, "question locale", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		question string
		current  *agent.Conversation
	}{
		{"après changement de fournisseur", fromLocal},
		{"après effacement", &agent.Conversation{}},
		{"script", nil},
	} {
		var want []agent.Message
		if tc.current != nil {
			want = slices.Clone(tc.current.Messages)
		}
		want = append(want, agent.Message{Role: "user", Content: tc.question})
		calls := len(inputs)
		if _, err := a.Ask(t.Context(), tc.current, tc.question, io.Discard); err != nil {
			t.Fatal(err)
		}
		if len(inputs) != calls+1 || !slices.Equal(inputs[calls], want) {
			t.Fatalf("requêtes pour %q : %#v, attendu %#v", tc.question, inputs[calls:], want)
		}
	}
}
