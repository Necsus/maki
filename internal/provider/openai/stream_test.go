package openai

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func connectedProvider(t *testing.T) *Provider {
	t.Helper()
	p := testProvider(t)
	simulateLogin(t, p, nil, testScopes)
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	return p
}

type streamBody struct {
	io.Reader
	closed bool
}

func (b *streamBody) Close() error {
	b.closed = true
	return nil
}

func chatStream(t *testing.T, p *Provider, r io.Reader, out io.Writer) error {
	t.Helper()
	body := &streamBody{Reader: r}
	p.client.Transport = transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})
	_, err := p.Chat(t.Context(), "test", agent.Prompt{Messages: []agent.Message{{Role: "user", Content: "Q"}}}, out)
	if !body.closed {
		t.Fatal("corps de réponse non fermé")
	}
	return err
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(b []byte) (int, error) { return f(b) }

func TestStreamWritesBeforeNextEvent(t *testing.T) {
	var text strings.Builder
	// Chaque barrière retient la suite du flux jusqu’à l’inspection de la sortie.
	checkpoint := func(want string) io.Reader {
		return readFunc(func([]byte) (int, error) {
			if text.String() != want {
				t.Fatalf("avant la suite du flux : obtenu %q, attendu %q", text.String(), want)
			}
			return 0, io.EOF
		})
	}
	stream := io.MultiReader(
		strings.NewReader("data: {\"type\":\"response.created\"}\n\n"),
		checkpoint(""),
		strings.NewReader(fragment),
		checkpoint("Bon"),
		strings.NewReader(`data: {"type":"response.output_text.delta","delta":" "}

data: {"type":"response.output_text.delta","delta":"jour\nà toi !\n"}

`),
		checkpoint("Bon jour\nà toi !\n"),
		strings.NewReader("data: {\"type\":\"response.completed\"}\n\n"),
	)
	if err := chatStream(t, connectedProvider(t), stream, &text); err != nil {
		t.Fatal(err)
	}
	if text.String() != "Bon jour\nà toi !\n" {
		t.Errorf("texte final inattendu : %q", text.String())
	}
}

func TestStreamRejectsEmptyAnswer(t *testing.T) {
	var text strings.Builder
	stream := "data: {\"type\":\"response.completed\"}\n\n"
	if err := chatStream(t, connectedProvider(t), strings.NewReader(stream), &text); err == nil || text.Len() != 0 {
		t.Fatal("réponse vide acceptée")
	}
}

func TestStreamStopsOnWriteError(t *testing.T) {
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if err := chatStream(t, connectedProvider(t), strings.NewReader(fragment), w); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("erreur d’écriture perdue : %v", err)
	}
}
