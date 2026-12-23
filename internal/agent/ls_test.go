package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestListOutputQuotesAndSortsNames(t *testing.T) {
	entries := []listEntry{
		{name: "z.txt", kind: "fichier"},
		{name: "a\n\x1b[2J\u202e\xff.txt", kind: "fichier"},
		{name: ".cache", kind: "répertoire"},
	}
	want := "répertoire\t\".cache\"\n" + `fichier	"a\n\x1b[2J\u202e\xff.txt"` + "\nfichier\t\"z.txt\"\n"
	if got := listOutput(entries, false); got != want {
		t.Fatalf("liste : %q, attendu : %q", got, want)
	}
}

func TestListOutputByteLimit(t *testing.T) {
	var entries []listEntry
	for range maxListEntries {
		entries = append(entries, listEntry{name: strings.Repeat("\x1b", 255), kind: "fichier"})
	}
	got := listOutput(entries, false)
	if len(got) > maxListBytes || strings.ContainsRune(got, '\x1b') || !strings.HasSuffix(got, "\n"+listTruncated) {
		t.Fatalf("borne ou fin incorrecte : %d octets", len(got))
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(got, "\n"+listTruncated), "\n") {
		if line != "fichier\t\""+strings.Repeat(`\x1b`, 255)+"\"" {
			t.Fatalf("nom partiel : %q", line)
		}
	}
}

func TestToolRequiringConsentFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		approve  func(context.CancelFunc) func(string) bool
		wantRuns int
	}{
		{name: "absence de décision"},
		{name: "refus", approve: func(context.CancelFunc) func(string) bool { return func(string) bool { return false } }},
		{name: "annulation", approve: func(cancel context.CancelFunc) func(string) bool {
			return func(string) bool { cancel(); return true }
		}},
		{name: "accord", approve: func(context.CancelFunc) func(string) bool { return func(string) bool { return true } }, wantRuns: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			tool := Tool{Consent: func(map[string]any) (string, error) { return "Accord requis", nil }}
			tool.Run = func(context.Context, map[string]any) (string, error) {
				calls++
				return "résultat fictif", nil
			}
			hooks := ToolHooks{}
			if tc.approve != nil {
				hooks.Approve = tc.approve(cancel)
			}
			_, err := runTool(ctx, tool, nil, "", hooks)
			if calls != tc.wantRuns || (err == nil) != (tc.wantRuns == 1) {
				t.Fatalf("traitement appelé %d fois, erreur : %v", calls, err)
			}
		})
	}
}

func TestListRejectsInvalidPathsWithoutConsent(t *testing.T) {
	tool := lsDefinition()
	if tool.Consent != nil {
		t.Fatal("ls ne doit pas demander de confirmation")
	}
	for _, path := range []string{"", "/tmp", "..", "a/../b", "a//b", "./a", "a/", "a\x00b", strings.Repeat("x", 256)} {
		_, err := runTool(t.Context(), tool, map[string]any{"path": path}, "", ToolHooks{})
		if !errors.Is(err, errListDenied) {
			t.Fatalf("%q : %v", path, err)
		}
	}
}
