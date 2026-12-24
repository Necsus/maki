package ui

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/necsus/maki/internal/agent"
)

type chatFunc func(context.Context, io.Writer) error

func (chatFunc) CheckModel(context.Context, string) (agent.ModelCapabilities, error) {
	return agent.ModelCapabilities{}, nil
}

func (f chatFunc) Chat(ctx context.Context, _ string, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
	return agent.Usage{}, f(ctx, out)
}

func testAgent(t *testing.T, f chatFunc) *agent.Agent {
	t.Helper()
	a, err := agent.New(t.Context(), f, "test")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAnswer(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		var buf strings.Builder
		out := &terminalText{file: &buf, interactive: buffered}
		a := testAgent(t, func(_ context.Context, w io.Writer) error {
			if _, err := io.WriteString(w, " Bon"); err != nil {
				return err
			}
			if buffered && buf.Len() != 0 {
				t.Fatal("le texte ou le spinner se mélange aux traces")
			}
			if !buffered && buf.String() != "Agent:  Bon" {
				t.Fatal("premier fragment non affiché immédiatement")
			}
			_, err := io.WriteString(w, "jour !\nSuite\n")
			return err
		})
		if err := out.answer(t.Context(), a, "question", buffered); err != nil {
			t.Fatal(err)
		}
		if buf.String() != "Agent:  Bonjour !\nSuite\n" {
			t.Errorf("sortie inattendue : %q", buf.String())
		}
	}
}

func TestAnswerErrors(t *testing.T) {
	failure := errors.New("flux interrompu")
	for _, tc := range []struct {
		fragment string
		buffered bool
		want     string
	}{
		{"", false, ""},
		{"début", false, "Agent: début\n"},
		{"début", true, ""},
	} {
		var buf strings.Builder
		out := &terminalText{file: &buf}
		a := testAgent(t, func(_ context.Context, w io.Writer) error {
			if _, err := io.WriteString(w, tc.fragment); err != nil {
				return err
			}
			return failure
		})
		err := out.answer(t.Context(), a, "question", tc.buffered)
		if !errors.Is(err, failure) || strings.Contains(err.Error(), "partial response") != (tc.want != "") || buf.String() != tc.want {
			t.Errorf("sortie %q, erreur %v", buf.String(), err)
		}
	}
}

func TestRedirectedOutput(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := newTerminalText(f, "vert")
	defer out.close()
	if out.interactive || out.color != "" || sameTerminal(f, f) || sameTerminal(os.Stdout, f) {
		t.Fatal("une redirection ne doit ni animer ni bloquer le rendu progressif")
	}
}

type frameWriter func([]byte) (int, error)

func (f frameWriter) Write(b []byte) (int, error) { return f(b) }

func TestMakiRotation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var frames []string
	out := &terminalText{file: frameWriter(func(b []byte) (int, error) {
		frames = append(frames, string(b))
		if len(frames) == 4 {
			cancel()
		}
		return len(b), nil
	})}
	if err := animate(ctx, out); err != nil {
		t.Fatal(err)
	}
	want := "\r◜◉  Working…\r ◉◝ Working…\r ◉◞ Working…\r◟◉  Working…\r            \r"
	if got := strings.Join(frames, ""); got != want {
		t.Errorf("rotation ou effacement incorrect : %q", got)
	}
}

func TestSpinnerStops(t *testing.T) {
	for _, mode := range []string{"réponse", "annulation", "erreur"} {
		t.Run(mode, func(t *testing.T) {
			var buf strings.Builder
			out := &terminalText{file: &buf, interactive: true}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			a := testAgent(t, func(ctx context.Context, w io.Writer) error {
				switch mode {
				case "annulation":
					cancel()
					return ctx.Err()
				case "erreur":
					return io.ErrUnexpectedEOF
				default:
					_, err := io.WriteString(w, "texte")
					return err
				}
			})
			err := out.answer(ctx, a, "question", false)
			want := "\r            \r"
			if mode == "réponse" {
				want += "Agent: texte\n"
			}
			if (err == nil) != (mode == "réponse") || !strings.HasPrefix(buf.String(), "\r◜◉  Working…") || !strings.HasSuffix(buf.String(), want) {
				t.Fatalf("sortie %q, erreur %v", buf.String(), err)
			}
		})
	}
}

func TestWriteFailure(t *testing.T) {
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	for _, interactive := range []bool{false, true} {
		out := &terminalText{file: w, interactive: interactive}
		a := testAgent(t, func(_ context.Context, dst io.Writer) error {
			_, err := io.WriteString(dst, "texte")
			return err
		})
		if err := out.answer(t.Context(), a, "question", false); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("erreur d’écriture perdue : %v", err)
		}
	}
}
