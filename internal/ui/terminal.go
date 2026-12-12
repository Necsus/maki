package ui

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func Run(ctx context.Context, a *agent.Agent) error {
	output := newTerminalText(os.Stdout, "\x1b[32m")
	defer output.close()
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
		answer, err := a.Ask(ctx, text)
		if err != nil {
			return err
		}
		if err := output.printf("Maki : %s\n", answer); err != nil {
			return fmt.Errorf("afficher la réponse : %w", err)
		}
	}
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
	file    *os.File
	color   string
	restore func() error
}

func newTerminalText(file *os.File, color string) *terminalText {
	out := &terminalText{file: file}
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor || os.Getenv("TERM") == "dumb" {
		return out
	}
	if enabled, restore := enableANSI(file); enabled {
		out.color, out.restore = color, restore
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
