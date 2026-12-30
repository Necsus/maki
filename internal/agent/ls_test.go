package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestListOutputQuotesAndSortsNames(t *testing.T) {
	entries := []listEntry{
		{name: "z.txt", kind: "file"},
		{name: "a\n\x1b[2J\u202e\xff.txt", kind: "file"},
		{name: ".cache", kind: "directory"},
	}
	want := "directory\t\".cache\"\n" + `file	"a\n\x1b[2J\u202e\xff.txt"` + "\nfile\t\"z.txt\"\n"
	if got, truncated := listOutput(entries, false); got != want || truncated {
		t.Fatalf("liste : %q, tronquée=%v, attendu : %q", got, truncated, want)
	}
}

func TestListOutputByteLimit(t *testing.T) {
	var entries []listEntry
	for range maxListEntries {
		entries = append(entries, listEntry{name: strings.Repeat("\x1b", 255), kind: "file"})
	}
	got, truncated := listOutput(entries, false)
	if !truncated || len(got) > maxListBytes || strings.ContainsRune(got, '\x1b') || !strings.HasSuffix(got, "\n"+listTruncated) {
		t.Fatalf("borne ou fin incorrecte : %d octets, tronquée=%v", len(got), truncated)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(got, "\n"+listTruncated), "\n") {
		if line != "file\t\""+strings.Repeat(`\x1b`, 255)+"\"" {
			t.Fatalf("nom partiel : %q", line)
		}
	}
}

func TestToolRequiringConsentFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		approve  func(context.CancelFunc) func(ToolConsent) ToolDecision
		wantRuns int
	}{
		{name: "absence de décision"},
		{name: "refus", approve: func(context.CancelFunc) func(ToolConsent) ToolDecision {
			return func(ToolConsent) ToolDecision { return ToolRefused }
		}},
		{name: "annulation", approve: func(cancel context.CancelFunc) func(ToolConsent) ToolDecision {
			return func(ToolConsent) ToolDecision { cancel(); return ToolApproved }
		}},
		{name: "accord", approve: func(context.CancelFunc) func(ToolConsent) ToolDecision {
			return func(ToolConsent) ToolDecision { return ToolApproved }
		}, wantRuns: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			tool := Tool{Run: func(_ context.Context, _ map[string]any, authorize ToolAuthorize) (string, error) {
				if err := authorize(ToolConsent{Warning: "Accord requis"}); err != nil {
					return "", err
				}
				calls++
				return "résultat fictif", nil
			}}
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
	for _, path := range []string{"", "/tmp/", "..", "a/../b", "a//b", "./a", "a/", "a\x00b", strings.Repeat("x", 256)} {
		asked := false
		_, err := runTool(t.Context(), tool, map[string]any{"path": path}, "", ToolHooks{Approve: func(ToolConsent) ToolDecision {
			asked = true
			return ToolRefused
		}})
		if asked || !errors.Is(err, errListDenied) {
			t.Fatalf("%q : %v", path, err)
		}
	}
}
