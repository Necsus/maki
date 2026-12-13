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

func Run(ctx context.Context, a *agent.Agent, provider, model string, debug bool) error {
	output := newTerminalText(os.Stdout, "\x1b[32m")
	defer output.close()
	buffered := debug && sameTerminal(os.Stdout, os.Stderr)
	interactive := interactiveDevice(os.Stdin)
	if useTUI(interactive, output.interactive, buffered) {
		return runTUI(ctx, a, provider, model, output.color != "")
	}
	output.conversation = initialContext(provider, interactive)
	return output.runText(ctx, a, os.Stdin, buffered)
}

func useTUI(input, output, sharedDebug bool) bool {
	return input && output && !sharedDebug
}

func interactiveDevice(file *os.File) bool {
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	// Le périphérique nul est aussi un périphérique caractère.
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

func (output *terminalText) runText(ctx context.Context, a *agent.Agent, r io.Reader, buffered bool) error {
	input := bufio.NewScanner(r)
	for {
		if _, err := fmt.Fprint(output.file, "Toi : "); err != nil {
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
		if local := contextCommand(output.conversation, text); local != "" {
			if err := output.printf("%s\n", local); err != nil {
				return err
			}
			continue
		}
		if output.conversation != nil {
			text = input.Text()
		}
		turn, stop := signal.NotifyContext(ctx, os.Interrupt)
		err := output.answer(turn, a, text, buffered)
		stop()
		if err != nil {
			if output.conversation == nil || ctx.Err() != nil {
				return err
			}
			if writeErr := output.printf("Erreur : %s\n", terminalSafe(err.Error())); writeErr != nil {
				return writeErr
			}
		}
	}
}

func sameTerminal(stdout, stderr *os.File) bool {
	if !interactiveDevice(stdout) || !interactiveDevice(stderr) {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	a, errA := stdout.Stat()
	b, errB := stderr.Stat()
	return errA == nil && errB == nil && os.SameFile(a, b)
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
	file         io.Writer
	color        string
	interactive  bool
	restore      func() error
	conversation *agent.Conversation
}

func newTerminalText(file *os.File, color string) *terminalText {
	out := &terminalText{file: file}
	if os.Getenv("TERM") == "dumb" {
		return out
	}
	out.interactive, out.restore = enableANSI(file)
	if colorsEnabled(out.interactive) {
		out.color = color
	}
	return out
}

func colorsEnabled(interactive bool) bool {
	_, disabled := os.LookupEnv("NO_COLOR")
	return interactive && !disabled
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
