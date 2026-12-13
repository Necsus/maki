package ui

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func Run(ctx context.Context, a *agent.Agent, debug bool) error {
	output := newTerminalText(os.Stdout, "\x1b[32m")
	defer output.close()
	buffered := debug && sameTerminal(os.Stdout, os.Stderr)
	input := bufio.NewScanner(os.Stdin)
	for {
		if _, err := fmt.Print("Toi : "); err != nil {
			return fmt.Errorf("afficher l’invite : %w", err)
		}
		if !input.Scan() {
			if err := input.Err(); err != nil {
				return fmt.Errorf("lire le message : %w", err)
			}
			return nil
		}
		text := strings.TrimSpace(input.Text())
		if text == "/quit" {
			return nil
		}
		if text == "" {
			continue
		}
		turn, stop := signal.NotifyContext(ctx, os.Interrupt)
		err := output.answer(turn, a, text, buffered)
		stop()
		if err != nil {
			return err
		}
	}
}

func sameTerminal(stdout, stderr *os.File) bool {
	a, err := stdout.Stat()
	if err != nil || a.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	b, err := stderr.Stat()
	if err != nil || b.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	return runtime.GOOS == "windows" || os.SameFile(a, b)
}

func NewTrace() (printf func(string, ...any), closeTrace func()) {
	out := newTerminalText(os.Stderr, "\x1b[36m")
	return func(format string, args ...any) {
		if err := out.printf(format, args...); err != nil {
			fmt.Fprintln(os.Stderr, "maki : écrire la trace :", err)
		}
	}, out.close
}

type terminalText struct {
	file        io.Writer
	color       string
	interactive bool
	restore     func() error
}

func newTerminalText(file *os.File, color string) *terminalText {
	out := &terminalText{file: file}
	if os.Getenv("TERM") == "dumb" {
		return out
	}
	out.interactive, out.restore = enableANSI(file)
	if _, noColor := os.LookupEnv("NO_COLOR"); !noColor && out.interactive {
		out.color = color
	}
	return out
}

func (out *terminalText) close() {
	if out.restore != nil {
		if err := out.restore(); err != nil {
			fmt.Fprintln(os.Stderr, "maki : restaurer le mode de la console :", err)
		}
	}
}

func (out *terminalText) printf(format string, args ...any) error {
	if out.color != "" {
		format = out.color + format + "\x1b[39m"
	}
	_, err := fmt.Fprintf(out.file, format, args...)
	return err
}
