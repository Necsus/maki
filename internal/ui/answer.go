package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/necsus/maki/internal/agent"
)

func (out *terminalText) answer(ctx context.Context, a *agent.Agent, question string, buffered bool) error {
	reply := &answerWriter{out: out}
	if buffered {
		// Les traces occupent le même terminal : ne publier que la réponse validée.
		var buf bytes.Buffer
		if err := a.Ask(ctx, question, &buf); err != nil {
			return err
		}
		_, err := reply.Write(buf.Bytes())
		return reply.finish(err)
	}
	if out.interactive {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		reply.stop = startSpinner(ctx, out, cancel)
	}
	err := a.Ask(ctx, question, reply)
	return reply.finish(err)
}

type answerWriter struct {
	out     *terminalText
	stop    func() error
	started bool
	newline bool
}

func (w *answerWriter) stopSpinner() error {
	if w.stop == nil {
		return nil
	}
	stop := w.stop
	w.stop = nil
	return stop()
}

func (w *answerWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if err := w.stopSpinner(); err != nil {
		return 0, err
	}
	format := "%s"
	if !w.started {
		format = "Maki : %s"
	}
	if err := w.out.printf(format, data); err != nil {
		return 0, fmt.Errorf("afficher la réponse : %w", err)
	}
	w.started = true
	w.newline = data[len(data)-1] == '\n'
	return len(data), nil
}

func (w *answerWriter) finish(err error) error {
	if stopErr := w.stopSpinner(); stopErr != nil {
		return errors.Join(err, stopErr)
	}
	if w.started && !w.newline {
		err = errors.Join(err, w.out.printf("\n"))
	}
	if err != nil && w.started {
		return fmt.Errorf("réponse partielle : %w", err)
	}
	return err
}
