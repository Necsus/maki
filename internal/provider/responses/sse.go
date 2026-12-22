package responses

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
)

const (
	maxAnswer = 1 << 20
	maxEvent  = 4 << 20
	maxStream = 32 << 20
)

var errAnswerTooLarge = errors.New("réponse trop volumineuse")

// SSEStream borne le flux, les événements et le texte. Chaque protocole
// décide quels fragments écrire et quel événement confirme la fin du tour.
type SSEStream struct {
	ctx     context.Context
	scanner *bufio.Scanner
	out     io.Writer
	written int
	hasText bool
}

func NewSSEStream(ctx context.Context, r io.Reader, out io.Writer) *SSEStream {
	scanner := bufio.NewScanner(io.LimitReader(r, maxStream))
	scanner.Buffer(make([]byte, 4096), maxEvent)
	return &SSEStream{ctx: ctx, scanner: scanner, out: out}
}

// Next réunit les lignes data: d’un événement terminé par une ligne vide.
func (s *SSEStream) Next() ([]byte, error) {
	var data bytes.Buffer
	for s.ctx.Err() == nil && s.scanner.Scan() {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		line := s.scanner.Text()
		if value, ok := strings.CutPrefix(line, "data:"); ok {
			if data.Len()+len(value)+1 > maxEvent {
				return nil, errors.New("événement SSE trop volumineux")
			}
			data.WriteString(strings.TrimPrefix(value, " "))
			data.WriteByte('\n')
		}
		if line == "" && data.Len() != 0 {
			return data.Bytes()[:data.Len()-1], nil
		}
	}
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if s.scanner.Err() != nil {
		return nil, errors.New("lecture du flux SSE impossible")
	}
	return nil, errors.New("flux interrompu avant confirmation")
}

func (s *SSEStream) WriteText(delta string) error {
	if delta == "" {
		return nil
	}
	if s.written+len(delta) > maxAnswer {
		return errAnswerTooLarge
	}
	n, err := io.WriteString(s.out, delta)
	if err != nil {
		return err
	}
	if n != len(delta) {
		return io.ErrShortWrite
	}
	s.written += n
	s.hasText = s.hasText || strings.TrimSpace(delta) != ""
	return nil
}

func (s *SSEStream) HasText() bool { return s.hasText }
