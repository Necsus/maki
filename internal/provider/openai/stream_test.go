package openai

import (
	"errors"
	"io"
	"strings"
	"testing"
)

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
	p := &Provider{}
	if err := p.readStream(stream, &text); err != nil {
		t.Fatal(err)
	}
	if text.String() != "Bon jour\nà toi !\n" {
		t.Errorf("texte final inattendu : %q", text.String())
	}
}

func TestStreamRejectsEmptyAnswer(t *testing.T) {
	p := &Provider{}
	var text strings.Builder
	stream := "data: {\"type\":\"response.completed\"}\n\n"
	if err := p.readStream(strings.NewReader(stream), &text); err == nil || text.Len() != 0 {
		t.Fatal("réponse vide acceptée")
	}
}

func TestStreamStopsOnWriteError(t *testing.T) {
	p := &Provider{}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if err := p.readStream(strings.NewReader(fragment), w); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("erreur d’écriture perdue : %v", err)
	}
}
