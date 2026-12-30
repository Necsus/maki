package agent

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReadToolPaths(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"maki-read/Essai 1.MD", true}, {"maki-read/note.txt", true},
		{"note.txt", true}, {"/maki-read/note.txt", runtime.GOOS != "windows"}, {"maki-read/../note.txt", false},
		{"docs/sous-dossier/note.txt", true}, {"maki-read/.env.txt", true},
		{"docs/.cache/note.txt", true}, {"docs/Secrets/note.md", true}, {"../note.md", false},
		{"docs//note.txt", false}, {`docs\note.md`, true}, {"C:/docs/note.txt", true},
		{"maki-read/access-TOKEN.md", true}, {"maki-read/id_ed25519.txt", true},
		{"maki-read/main.go", true}, {"Makefile", true}, {"maki-read/café.txt", true},
		{".", false}, {"/", false}, {"docs/", false}, {"docs/\x00.txt", false},
	} {
		args := map[string]any{"path": tc.path, "start_line": 1, "line_count": 1}
		if ok := readRange(args) != (ReadRequest{}); ok != tc.want {
			t.Errorf("%q : autorisé = %v", tc.path, ok)
		}
	}
}

func TestReadExcerpt(t *testing.T) {
	for _, tc := range []struct {
		name, text, want string
		start, end       int
		wantError        bool
	}{
		{"plage exacte", "avant\nun\r\ndeux\naprès\n", "un\r\ndeux\n", 2, 3, false},
		{"limite atteinte", strings.Repeat("a\n", 200), strings.Repeat("a\n", 200), 1, 200, false},
		{"limite dépassée", strings.Repeat("a\n", 201), strings.Repeat("a\n", 200) + readTruncated, 1, 200, false},
		{"fin sans saut de ligne", "avant\nun", "un", 2, 5, false},
		{"ligne vide", "avant\n\naprès", "\n", 2, 2, false},
		{"hors fichier", "avant\n", "", 2, 2, true},
		{"fichier vide", "", "", 1, 1, true},
		{"UTF-8 invalide", "\xff\n", "", 1, 1, true},
		{"NUL", "binaire\x00", "", 1, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readExcerpt(t.Context(), strings.NewReader(tc.text), int64(len(tc.text)), ReadRequest{Start: tc.start, End: tc.end})
			if tc.wantError && (err == nil || got != "") || !tc.wantError && (err != nil || got != readHeader+tc.want) {
				t.Fatalf("extrait : %q, erreur : %v", got, err)
			}
		})
	}
}

func TestReadExcerptLimits(t *testing.T) {
	text := strings.Repeat("€", maxReadBytes) + "\nHORS PLAGE"
	r := strings.NewReader(text)
	got, err := readExcerpt(t.Context(), r, int64(len(text)), ReadRequest{Start: 1, End: 1})
	if err != nil || len(got) > maxReadBytes || !strings.HasSuffix(got, readTruncated) || !utf8.ValidString(got) ||
		strings.Contains(got, "HORS PLAGE") || r.Len() == 0 {
		t.Fatalf("limite de transmission : %d octets, %d octets non lus, %v", len(got), r.Len(), err)
	}
	for _, start := range []int{2, 3} {
		text := strings.Repeat("x", maxReadScan-3) + "\na\nb\n"
		r := strings.NewReader(text)
		got, err := readExcerpt(t.Context(), r, int64(len(text)), ReadRequest{Start: start, End: 3})
		if scanned := len(text) - r.Len(); scanned != maxReadScan {
			t.Fatalf("octets parcourus : %d", scanned)
		}
		if start == 2 && (err != nil || got != readHeader+"a\n"+readTruncated) || start == 3 && (err == nil || got != "") {
			t.Fatalf("limite de parcours depuis la ligne %d : %q, %v", start, got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r = strings.NewReader(text)
	if got, err := readExcerpt(ctx, r, int64(len(text)), ReadRequest{Start: 1, End: 1}); !errors.Is(err, context.Canceled) || got != "" || r.Len() != len(text) {
		t.Fatalf("annulation : %q, %v", got, err)
	}
}

type failedRead struct{}

func (failedRead) Read([]byte) (int, error) { return 0, errors.New("donnée interne") }

func TestReadExcerptError(t *testing.T) {
	if got, err := readExcerpt(t.Context(), failedRead{}, 16, ReadRequest{Start: 1, End: 2}); got != "" || err == nil || strings.Contains(err.Error(), "donnée interne") {
		t.Fatalf("fuite sur erreur : %q, %v", got, err)
	}
}
