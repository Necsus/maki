package agent

import (
	"slices"
	"testing"
)

func TestTrimHistory(t *testing.T) {
	history := []Message{
		{"user", "Q1"}, {"assistant", "R1"},
		{"user", "Q2"}, {"assistant", "R2"},
		{"user", "Q3"}, {"assistant", "R3"},
	}
	for _, tc := range []struct {
		limit int
		want  []Message
	}{
		{0, nil},
		{2, history[2:]},
		{3, history},
		{10, history},
	} {
		got := trimHistory(slices.Clone(history), tc.limit)
		if !slices.Equal(got, tc.want) {
			t.Errorf("-history %d : obtenu %v, attendu %v", tc.limit, got, tc.want)
		}
	}
}
