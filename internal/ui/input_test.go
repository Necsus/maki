package ui

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestEnhancedKeysOutputAltScreen(t *testing.T) {
	var buf bytes.Buffer
	var enabled bool

	// Exit before enter does not emit spurious disable sequences.
	n, err := writeAltScreenEnhancedKeys(&buf, &enabled, []byte(altScreenExit))
	if err != nil || n != len(altScreenExit) || buf.String() != altScreenExit || enabled {
		t.Fatalf("unexpected pre-enter exit: n=%d err=%v enabled=%v buf=%q", n, err, enabled, buf.String())
	}
	buf.Reset()

	// Enter alt screen appends enhanced keys activation.
	n, err = writeAltScreenEnhancedKeys(&buf, &enabled, []byte(altScreenEnter))
	if err != nil || n != len(altScreenEnter) || buf.String() != altScreenEnter+enhancedKeysOn || !enabled {
		t.Fatalf("unexpected enter: n=%d err=%v enabled=%v buf=%q", n, err, enabled, buf.String())
	}
	buf.Reset()

	// Regular output passes through unchanged.
	n, err = writeAltScreenEnhancedKeys(&buf, &enabled, []byte("hello"))
	if err != nil || n != 5 || buf.String() != "hello" || !enabled {
		t.Fatalf("unexpected regular write: n=%d err=%v enabled=%v buf=%q", n, err, enabled, buf.String())
	}
	buf.Reset()

	// Exit alt screen prepends enhanced keys reset before leaving alt screen.
	n, err = writeAltScreenEnhancedKeys(&buf, &enabled, []byte(altScreenExit))
	if err != nil || n != len(altScreenExit) || buf.String() != enhancedKeysOff+altScreenExit || enabled {
		t.Fatalf("unexpected exit: n=%d err=%v enabled=%v buf=%q", n, err, enabled, buf.String())
	}
}

func TestDecodeCSIKey(t *testing.T) {
	for _, tc := range []struct {
		name  string
		seq   string
		want  tea.KeyMsg
		match bool
		drop  bool
	}{
		{"kitty shift+enter", "13;2u", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"kitty ctrl+enter", "13;5u", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"kitty alt+enter", "13;3u", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"kitty shift+enter with numlock", "13;130u", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"kitty shift+enter press event", "13;2:1u", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"kitty shift+enter release ignored", "13;2:3u", tea.KeyMsg{}, false, true},
		{"kitty plain enter", "13u", tea.KeyMsg{Type: tea.KeyEnter}, true, false},
		{"kitty plain enter mod 1", "13;1u", tea.KeyMsg{Type: tea.KeyEnter}, true, false},
		{"kitty numpad shift+enter", "57414;2u", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"kitty numpad plain enter", "57414u", tea.KeyMsg{Type: tea.KeyEnter}, true, false},
		{"mok shift+enter", "27;2;13~", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"mok ctrl+enter", "27;5;13~", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"mok alt+enter", "27;3;13~", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"mok plain enter", "27;1;13~", tea.KeyMsg{Type: tea.KeyEnter}, true, false},
		{"kitty escape", "27u", tea.KeyMsg{Type: tea.KeyEsc}, true, false},
		{"kitty ctrl+c", "99;5u", tea.KeyMsg{Type: tea.KeyCtrlC}, true, false},
		{"kitty ctrl+c capslock", "99;69u", tea.KeyMsg{Type: tea.KeyCtrlC}, true, false},
		{"kitty ctrl+j", "106;5u", tea.KeyMsg{Type: tea.KeyCtrlJ}, true, false},
		{"kitty ctrl+y", "121;5u", tea.KeyMsg{Type: tea.KeyCtrlY}, true, false},
		{"kitty shift+tab", "9;2u", tea.KeyMsg{Type: tea.KeyShiftTab}, true, false},
		{"kitty alt+backspace", "127;3u", tea.KeyMsg{Type: tea.KeyBackspace, Alt: true}, true, false},
		{"kitty alt+b", "98;3u", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}, Alt: true}, true, false},
		{"kitty f1", "P", tea.KeyMsg{Type: tea.KeyF1}, true, false},
		{"kitty f1 mod 1", "1;1P", tea.KeyMsg{Type: tea.KeyF1}, true, false},
		{"unknown sequence", "999;1x", tea.KeyMsg{}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, match, drop := decodeCSIKey(tc.seq)
			if match != tc.match || drop != tc.drop || got.String() != tc.want.String() || got.Type != tc.want.Type || got.Alt != tc.want.Alt {
				t.Fatalf("decodeCSIKey(%q) = (%+v, match=%v, drop=%v), want (%+v, match=%v, drop=%v)",
					tc.seq, got, match, drop, tc.want, tc.match, tc.drop)
			}
		})
	}
}

type keyCaptureModel struct {
	keys  []tea.KeyMsg
	count int
}

func (m *keyCaptureModel) Init() tea.Cmd { return nil }

func (m *keyCaptureModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	msg = decodeExtendedKey(msg)
	if msg == nil {
		return m, nil
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		m.keys = append(m.keys, key)
		if len(m.keys) >= m.count {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *keyCaptureModel) View() string { return "" }

func TestBubbleTeaUnknownCSIDecodingEndToEnd(t *testing.T) {
	raw := strings.Join([]string{
		"\x1b[13;2u",    // Kitty Shift+Enter -> Ctrl+J
		"\x1b[13;5u",    // Kitty Ctrl+Enter -> Ctrl+J
		"\x1b[27;2;13~", // ModifyOtherKeys Shift+Enter -> Ctrl+J
		"\x1b[27;5;13~", // ModifyOtherKeys Ctrl+Enter -> Ctrl+J
		"\x1b[13;2:3u",  // Kitty Shift+Enter release -> dropped
		"\x1b[27u",      // Kitty Esc -> Esc
		"\x1b[99;5u",    // Kitty Ctrl+C -> Ctrl+C
		"\x1b[P",        // Kitty F1 -> F1
		"\x1b[200~paste\x1b[13;2u\x1b[201~",
	}, "")
	want := []tea.KeyType{
		tea.KeyCtrlJ,
		tea.KeyCtrlJ,
		tea.KeyCtrlJ,
		tea.KeyCtrlJ,
		tea.KeyEsc,
		tea.KeyCtrlC,
		tea.KeyF1,
		tea.KeyRunes,
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	capModel := &keyCaptureModel{count: len(want)}
	p := tea.NewProgram(
		capModel,
		tea.WithContext(ctx),
		tea.WithInput(strings.NewReader(raw)),
		tea.WithOutput(io.Discard),
		tea.WithoutSignalHandler(),
		tea.WithoutRenderer(),
	)
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if len(capModel.keys) != len(want) {
		t.Fatalf("got %d keys (%+v), want %d", len(capModel.keys), capModel.keys, len(want))
	}
	for i, w := range want {
		if capModel.keys[i].Type != w {
			t.Fatalf("key[%d] = %+v, want type %v", i, capModel.keys[i], w)
		}
	}
	pasted := capModel.keys[len(want)-1]
	if !pasted.Paste || string(pasted.Runes) != "paste\x1b[13;2u" {
		t.Fatalf("bracketed paste altered: %+v", pasted)
	}
}
