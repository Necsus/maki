package agent

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

const (
	maxShellOutputLines  = 2000
	maxShellOutputBytes  = 50 << 10
	maxShellPreviewLines = 8
	maxShellPreviewBytes = 2 << 10
)

// Un seul lecteur consomme le tube commun à stdout et stderr. Le résultat
// n’est consulté qu’après son arrêt, sans recopier la sortie intégrale.
type shellOutputBuffer struct {
	buf         []byte
	totalBytes  int64
	newlines    int
	partialLine bool
	onChunk     func(string)
}

func newShellOutputBuffer(onChunk func(string)) *shellOutputBuffer {
	return &shellOutputBuffer{onChunk: onChunk}
}

func (b *shellOutputBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if n == 0 {
		return 0, nil
	}
	b.totalBytes += int64(n)
	b.newlines += bytes.Count(p, []byte{'\n'})
	// Amortir les copies lors de nombreuses petites écritures.
	if n > maxShellOutputBytes {
		cut := n - maxShellOutputBytes
		b.partialLine = p[cut-1] != '\n'
		b.buf = append(b.buf[:0], p[cut:]...)
	} else {
		if len(b.buf)+n > 2*maxShellOutputBytes {
			cut := len(b.buf) - maxShellOutputBytes
			b.partialLine = b.buf[cut-1] != '\n'
			b.buf = append(b.buf[:0], b.buf[cut:]...)
		}
		b.buf = append(b.buf, p...)
	}
	if b.onChunk != nil {
		tail := b.buf[max(0, len(b.buf)-maxShellPreviewBytes):]
		b.onChunk(shellPreview(sanitizeShellText(tail)))
	}
	return n, nil
}

func (b *shellOutputBuffer) snapshot() ShellResult {
	r := ShellResult{TotalBytes: b.totalBytes, TotalLines: b.newlines, PartialLine: b.partialLine}
	data := b.buf
	if len(data) != 0 && data[len(data)-1] != '\n' {
		r.TotalLines++
	}
	if cut := len(data) - maxShellOutputBytes; cut > 0 {
		r.PartialLine = data[cut-1] != '\n'
		data = data[cut:]
	}
	r.Truncated = int64(len(data)) < r.TotalBytes
	if r.Truncated {
		for len(data) > 0 && !utf8.RuneStart(data[0]) {
			data = data[1:]
		}
	}
	// Un NUL ou un octet invalide peut devenir trois octets UTF-8.
	text := sanitizeShellText(data)
	if len(text) > maxShellOutputBytes {
		text, r.PartialLine = utf8Tail(text, maxShellOutputBytes)
		r.Truncated = true
	}
	r.KeptLines = strings.Count(text, "\n")
	if text != "" && text[len(text)-1] != '\n' {
		r.KeptLines++
	}
	for r.KeptLines > maxShellOutputLines {
		_, text, _ = strings.Cut(text, "\n")
		r.KeptLines--
		r.Truncated, r.PartialLine = true, false
	}
	r.Output = text
	r.KeptBytes = len(text)
	return r
}

func sanitizeShellText(p []byte) string {
	s := strings.ToValidUTF8(string(p), "\ufffd")
	return strings.ReplaceAll(s, "\x00", "\ufffd")
}

func utf8Tail(text string, limit int) (string, bool) {
	cut := len(text) - limit
	if cut <= 0 {
		return text, false
	}
	for cut < len(text) && !utf8.RuneStart(text[cut]) {
		cut++
	}
	return text[cut:], text[cut-1] != '\n'
}

func shellPreview(text string) string {
	text, _ = utf8Tail(strings.TrimRight(text, "\r\n"), maxShellPreviewBytes)
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-maxShellPreviewLines):], "\n")
}
