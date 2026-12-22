package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/necsus/maki/internal/agent"
)

func (out *terminalText) answer(ctx context.Context, a *agent.Agent, question string, buffered bool) error {
	reply := &answerWriter{out: out}
	var dst io.Writer = reply
	var buf bytes.Buffer
	if buffered {
		// Les traces occupent le même terminal : ne publier que la réponse validée.
		dst = &buf
	} else if out.interactive {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		reply.stop = startSpinner(ctx, out, cancel)
	}
	next, err := a.AskWithTools(ctx, out.conversation, question, dst, out.session.Tools, nil)
	var requests *agent.ToolRequests
	if out.conversation != nil && errors.As(err, &requests) {
		err = nil // Un statut local, pas une erreur à afficher comme réponse du modèle.
	}
	if err == nil && buffered && (requests == nil || requests.Cause == nil) {
		_, err = reply.Write(buf.Bytes())
	}
	if err := reply.finish(err); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if requests != nil {
		return out.printf("%s\n", toolNotice(requests))
	}
	out.conversation = next
	return out.maybeAutoCompact(ctx, a)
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
		format = "Agent : %s"
	}
	text := string(data)
	if w.out.conversation != nil {
		text = terminalSafe(text)
	}
	if err := w.out.printf(format, text); err != nil {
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
