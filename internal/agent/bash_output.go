package agent

import (
	"bytes"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	maxBashOutputLines   = 2000
	maxBashOutputBytes   = 50 << 10
	maxBashPreviewLines  = 8
	maxBashPreviewBytes  = 2 << 10
	bashBufferCompactCap = 2 * maxBashOutputBytes
)

// bashOutputBuffer combine stdout et stderr avec une mémoire bornée, en
// conservant les dernières lignes dans la limite de 2 000 lignes ou 50 Kio.
type bashOutputBuffer struct {
	mu          sync.Mutex
	buf         []byte
	totalBytes  int64
	totalLines  int
	truncated   bool
	partialLine bool
	onChunk     func(string)
}

func newBashOutputBuffer(onChunk func(string)) *bashOutputBuffer {
	return &bashOutputBuffer{onChunk: onChunk}
}

func (b *bashOutputBuffer) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b.mu.Lock()
	b.totalBytes += int64(len(p))
	b.totalLines += bytes.Count(p, []byte{'\n'})
	// Ne jamais conserver plus que le double de la fenêtre en mémoire.
	if len(p) > maxBashOutputBytes {
		b.truncated = true
		b.partialLine = true
		b.buf = append(b.buf[:0], p[len(p)-maxBashOutputBytes:]...)
	} else {
		b.buf = append(b.buf, p...)
		if len(b.buf) > bashBufferCompactCap {
			b.trimLocked()
		}
	}
	onChunk := b.onChunk
	var preview string
	if onChunk != nil {
		preview = b.previewLocked()
	}
	b.mu.Unlock()
	if onChunk != nil {
		onChunk(preview)
	}
	return len(p), nil
}

func (b *bashOutputBuffer) trimLocked() {
	if len(b.buf) > maxBashOutputBytes {
		cut := len(b.buf) - maxBashOutputBytes
		prevNewline := cut > 0 && b.buf[cut-1] == '\n'
		b.buf = append(b.buf[:0], b.buf[cut:]...)
		b.truncated = true
		if !prevNewline {
			b.partialLine = true
		}
	}
	// Borner le nombre de lignes conservées dans le tampon roulant.
	if kept := countBufferLines(b.buf); kept > maxBashOutputLines {
		drop := kept - maxBashOutputLines
		idx := 0
		for drop > 0 {
			nl := bytes.IndexByte(b.buf[idx:], '\n')
			if nl < 0 {
				break
			}
			idx += nl + 1
			drop--
		}
		if idx > 0 {
			b.buf = append(b.buf[:0], b.buf[idx:]...)
			b.truncated = true
			b.partialLine = false
		}
	}
}

func (b *bashOutputBuffer) snapshot() BashResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.trimLocked()
	data := b.buf
	if b.truncated {
		trimmed := trimLeadingPartialRuneBytes(data)
		if len(trimmed) != len(data) {
			b.partialLine = true
			data = trimmed
		}
	}
	text := sanitizeBashText(data)
	totalLines := b.totalLines
	if b.totalBytes > 0 && (len(b.buf) == 0 || b.buf[len(b.buf)-1] != '\n') {
		totalLines++
	}
	keptLines := countBufferLines([]byte(text))
	return BashResult{
		Output:      text,
		Truncated:   b.truncated,
		PartialLine: b.partialLine,
		TotalLines:  totalLines,
		KeptLines:   keptLines,
		TotalBytes:  b.totalBytes,
		KeptBytes:   len(text),
	}
}

func (b *bashOutputBuffer) previewLocked() string {
	data := b.buf
	if len(data) > maxBashPreviewBytes {
		data = trimLeadingPartialRuneBytes(data[len(data)-maxBashPreviewBytes:])
	}
	text := sanitizeBashText(data)
	return tailPreviewLines(text, maxBashPreviewLines)
}

func countBufferLines(p []byte) int {
	if len(p) == 0 {
		return 0
	}
	n := bytes.Count(p, []byte{'\n'})
	if p[len(p)-1] != '\n' {
		n++
	}
	return n
}

// trimLeadingPartialRuneBytes retire les octets de continuation UTF-8 en tête
// après une coupe par taille, sans couper un caractère valide.
func trimLeadingPartialRuneBytes(p []byte) []byte {
	i := 0
	for i < len(p) && i < utf8.UTFMax && !utf8.RuneStart(p[i]) {
		i++
	}
	if i < len(p) {
		if r, size := utf8.DecodeRune(p[i:]); r == utf8.RuneError && size == 1 {
			return p[i:]
		}
	}
	return p[i:]
}

func sanitizeBashText(p []byte) string {
	if len(p) == 0 {
		return ""
	}
	s := strings.ToValidUTF8(string(p), "\ufffd")
	return strings.ReplaceAll(s, "\x00", "\ufffd")
}

func tailPreviewLines(text string, maxLines int) string {
	text = strings.TrimRight(text, "\r\n")
	if text == "" || maxLines <= 0 {
		return ""
	}
	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n")
}
