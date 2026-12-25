package ui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	altScreenEnter = "\x1b[?1049h"
	altScreenExit  = "\x1b[?1049l"

	// Push Kitty keyboard disambiguation (flag 1) on the alternate screen so
	// terminals and multiplexers such as Ghostty and Herdr distinguish
	// Shift+Enter and Ctrl+Enter from plain Enter while keeping printable text
	// as plain UTF-8. Also request xterm modifyOtherKeys level 1 for terminals
	// that do not implement the Kitty protocol.
	enhancedKeysOn  = "\x1b[>1u\x1b[>4;1m"
	enhancedKeysOff = "\x1b[<u\x1b[>4;0m"
)

const (
	kittyShift    = 1
	kittyAlt      = 2
	kittyCtrl     = 4
	kittyCapsLock = 64
	kittyNumLock  = 128
)

// enhancedKeysOutput wraps stdout so extended key reporting is enabled only
// inside Bubble Tea's alternate screen and disabled immediately before leaving
// it on every exit path, without touching the main screen's Kitty key stack.
type enhancedKeysOutput struct {
	*os.File
	enabled bool
}

func newEnhancedKeysOutput(f *os.File) io.Writer {
	if runtime.GOOS == "windows" || f == nil {
		return f
	}
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return f
	}
	return &enhancedKeysOutput{File: f}
}

func (w *enhancedKeysOutput) Write(p []byte) (int, error) {
	return writeAltScreenEnhancedKeys(w.File, &w.enabled, p)
}

func (w *enhancedKeysOutput) WriteString(s string) (int, error) {
	return writeAltScreenEnhancedKeys(w.File, &w.enabled, []byte(s))
}

func writeAltScreenEnhancedKeys(dst io.Writer, enabled *bool, p []byte) (int, error) {
	switch {
	case bytes.Equal(p, []byte(altScreenEnter)):
		if _, err := io.WriteString(dst, altScreenEnter+enhancedKeysOn); err != nil {
			return 0, err
		}
		*enabled = true
		return len(p), nil
	case bytes.Equal(p, []byte(altScreenExit)) && *enabled:
		*enabled = false
		if _, err := io.WriteString(dst, enhancedKeysOff+altScreenExit); err != nil {
			return 0, err
		}
		return len(p), nil
	default:
		return dst.Write(p)
	}
}

// decodeExtendedKey translates Bubble Tea's unknown CSI messages for Kitty
// keyboard protocol (CSI-u) and xterm modifyOtherKeys sequences into standard
// tea.KeyMsg values. It returns nil for key-release events that should be
// ignored.
func decodeExtendedKey(msg tea.Msg) tea.Msg {
	if _, ok := msg.(tea.KeyMsg); ok {
		return msg
	}
	s, ok := msg.(fmt.Stringer)
	if !ok {
		return msg
	}
	seq, ok := parseUnknownCSI(s.String())
	if !ok {
		return msg
	}
	key, matched, drop := decodeCSIKey(seq)
	if drop {
		return nil
	}
	if matched {
		return key
	}
	return msg
}

func parseUnknownCSI(text string) (string, bool) {
	const prefix, suffix = "?CSI[", "]?"
	if !strings.HasPrefix(text, prefix) || !strings.HasSuffix(text, suffix) {
		return "", false
	}
	inner := strings.TrimSpace(text[len(prefix) : len(text)-len(suffix)])
	if inner == "" {
		return "", false
	}
	fields := strings.Fields(inner)
	if len(fields) == 0 || len(fields) > 64 {
		return "", false
	}
	buf := make([]byte, len(fields))
	for i, field := range fields {
		v, err := strconv.Atoi(field)
		if err != nil || v < 0 || v > 255 {
			return "", false
		}
		buf[i] = byte(v)
	}
	return string(buf), true
}

func decodeCSIKey(seq string) (tea.KeyMsg, bool, bool) {
	if len(seq) == 0 {
		return tea.KeyMsg{}, false, false
	}
	final := seq[len(seq)-1]
	body := seq[:len(seq)-1]
	switch final {
	case 'u':
		return decodeKittyCSIu(body)
	case '~':
		return decodeModifyOtherKeys(body)
	case 'P', 'Q', 'S':
		return decodeKittyFunctionKey(body, final)
	default:
		return tea.KeyMsg{}, false, false
	}
}

func decodeKittyCSIu(body string) (tea.KeyMsg, bool, bool) {
	parts := strings.Split(body, ";")
	if len(parts) < 1 || len(parts) > 3 {
		return tea.KeyMsg{}, false, false
	}
	code, ok := parseFirstSubparam(parts[0])
	if !ok {
		return tea.KeyMsg{}, false, false
	}
	mod, eventType := 1, 1
	if len(parts) >= 2 && parts[1] != "" {
		var ok bool
		mod, eventType, ok = parseModAndEvent(parts[1])
		if !ok {
			return tea.KeyMsg{}, false, false
		}
	}
	if eventType == 3 {
		return tea.KeyMsg{}, false, true
	}
	key, ok := keyFromCodeAndMod(code, mod)
	return key, ok, false
}

func decodeModifyOtherKeys(body string) (tea.KeyMsg, bool, bool) {
	parts := strings.Split(body, ";")
	if len(parts) != 3 || parts[0] != "27" {
		return tea.KeyMsg{}, false, false
	}
	mod, err := strconv.Atoi(parts[1])
	if err != nil || mod < 1 {
		return tea.KeyMsg{}, false, false
	}
	code, err := strconv.Atoi(parts[2])
	if err != nil || code < 0 {
		return tea.KeyMsg{}, false, false
	}
	key, ok := keyFromCodeAndMod(code, mod)
	return key, ok, false
}

func decodeKittyFunctionKey(body string, final byte) (tea.KeyMsg, bool, bool) {
	mod, eventType := 1, 1
	if body != "" && body != "1" {
		parts := strings.Split(body, ";")
		if len(parts) != 2 || (parts[0] != "" && parts[0] != "1") {
			return tea.KeyMsg{}, false, false
		}
		var ok bool
		mod, eventType, ok = parseModAndEvent(parts[1])
		if !ok {
			return tea.KeyMsg{}, false, false
		}
	}
	if eventType == 3 {
		return tea.KeyMsg{}, false, true
	}
	bits := (mod - 1) &^ (kittyCapsLock | kittyNumLock)
	if bits&^(kittyAlt) != 0 {
		return tea.KeyMsg{}, false, false
	}
	var kt tea.KeyType
	switch final {
	case 'P':
		kt = tea.KeyF1
	case 'Q':
		kt = tea.KeyF2
	case 'S':
		kt = tea.KeyF4
	default:
		return tea.KeyMsg{}, false, false
	}
	return tea.KeyMsg{Type: kt, Alt: bits&kittyAlt != 0}, true, false
}

func parseFirstSubparam(s string) (int, bool) {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func parseModAndEvent(s string) (int, int, bool) {
	modStr, evStr, hasEv := strings.Cut(s, ":")
	mod := 1
	if modStr != "" {
		var err error
		mod, err = strconv.Atoi(modStr)
		if err != nil || mod < 1 {
			return 0, 0, false
		}
	}
	eventType := 1
	if hasEv && evStr != "" {
		var err error
		eventType, err = strconv.Atoi(evStr)
		if err != nil || eventType < 1 {
			return 0, 0, false
		}
	}
	return mod, eventType, true
}

func keyFromCodeAndMod(code, mod int) (tea.KeyMsg, bool) {
	bits := (mod - 1) &^ (kittyCapsLock | kittyNumLock)
	alt := bits&kittyAlt != 0
	ctrl := bits&kittyCtrl != 0
	shift := bits&kittyShift != 0

	switch code {
	case 13, 57414: // Enter, numpad Enter
		if bits == 0 {
			return tea.KeyMsg{Type: tea.KeyEnter}, true
		}
		return tea.KeyMsg{Type: tea.KeyCtrlJ}, true
	case 27: // Escape
		return tea.KeyMsg{Type: tea.KeyEsc, Alt: alt}, true
	case 9: // Tab
		if shift && !ctrl {
			return tea.KeyMsg{Type: tea.KeyShiftTab, Alt: alt}, true
		}
		if !ctrl {
			return tea.KeyMsg{Type: tea.KeyTab, Alt: alt}, true
		}
	case 127: // Backspace
		if ctrl {
			return tea.KeyMsg{Type: tea.KeyCtrlH, Alt: alt}, true
		}
		return tea.KeyMsg{Type: tea.KeyBackspace, Alt: alt}, true
	case 32: // Space
		if ctrl {
			return tea.KeyMsg{Type: tea.KeyCtrlAt, Alt: alt}, true
		}
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}, Alt: alt}, true
	}

	if ctrl {
		if kt, ok := ctrlKeyType(code); ok {
			return tea.KeyMsg{Type: kt, Alt: alt}, true
		}
		return tea.KeyMsg{}, false
	}

	if code >= 32 && utf8.ValidRune(rune(code)) {
		if alt || bits == 0 || bits == kittyShift {
			return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{rune(code)}, Alt: alt}, true
		}
	}
	return tea.KeyMsg{}, false
}

func ctrlKeyType(code int) (tea.KeyType, bool) {
	switch {
	case code >= 'a' && code <= 'z':
		return tea.KeyType(code - 'a' + 1), true
	case code >= 'A' && code <= 'Z':
		return tea.KeyType(code - 'A' + 1), true
	case code == '@' || code == '2':
		return tea.KeyCtrlAt, true
	case code == '[':
		return tea.KeyCtrlOpenBracket, true
	case code == '\\':
		return tea.KeyCtrlBackslash, true
	case code == ']':
		return tea.KeyCtrlCloseBracket, true
	case code == '^' || code == '6':
		return tea.KeyCtrlCaret, true
	case code == '_' || code == '/':
		return tea.KeyCtrlUnderscore, true
	default:
		return 0, false
	}
}
