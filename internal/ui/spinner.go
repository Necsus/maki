package ui

import (
	"context"
	"fmt"
	"time"
)

// Le premier fragment attend l’arrêt et l’effacement de l’animation avant de
// prendre la main sur stdout. Aucune écriture concurrente sur la même ligne.
func startSpinner(ctx context.Context, out *terminalText, abort context.CancelFunc) func() error {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		err := animate(ctx, out)
		if err != nil {
			abort()
		}
		done <- err
	}()
	return func() error {
		stop()
		return <-done
	}
}

var frames = [...]string{"◜◉ ", " ◉◝", " ◉◞", "◟◉ "}

const frameInterval = 120 * time.Millisecond

func animate(ctx context.Context, out *terminalText) error {
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()
	for i := 0; ; i = (i + 1) % len(frames) {
		frame := frames[i]
		var err error
		if out.color == "" {
			_, err = fmt.Fprintf(out.file, "\r%s Working…", frame)
		} else {
			parts := []rune(frame)
			_, err = fmt.Fprintf(out.file, "\r\x1b[32m%c\x1b[38;2;250;128;114m◉\x1b[32m%c\x1b[37m Working…\x1b[39m", parts[0], parts[2])
		}
		if err != nil {
			return fmt.Errorf("afficher l’attente : %w", err)
		}
		select {
		case <-ctx.Done():
			_, err = fmt.Fprint(out.file, "\r            \r")
			return err
		case <-ticker.C:
		}
	}
}
