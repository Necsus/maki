package ui

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func activityView(m *tui) ([]string, int) {
	lines := strings.Split(m.View(), "\n")
	return lines, len(lines) - m.editor.Height() - 3
}

func TestActivityBouncesAndResizes(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(0) // termenv.TrueColor
	m := newTUI(t.Context(), testAgent(t, func(context.Context, io.Writer) error { return nil }), SessionInfo{Model: "test"}, true)
	m.resize(8, 24)
	m.editor.SetValue("abc")
	m.editor.SetCursor(1)
	rest, top := activityView(m)
	if _, ok := m.startExchange("Question", false)().(tea.BatchMsg); !ok {
		t.Fatal("le départ doit programmer un événement de tour et un pas d’animation")
	}
	turn := m.turn
	m.viewport.GotoTop()
	baseline, _ := activityView(m)
	cursor := m.editor.LineInfo()
	for _, want := range []struct{ head, direction int }{
		{0, 1}, {1, 1}, {2, 1}, {3, 1}, {4, 1}, {5, 1}, {6, 1}, {7, 1},
		{6, -1}, {5, -1}, {4, -1}, {3, -1}, {2, -1}, {1, -1}, {0, -1}, {1, 1},
	} {
		lines, idx := activityView(m)
		if idx != top || ansi.Strip(lines[top]) != ansi.Strip(rest[top]) || lines[top] == rest[top] ||
			!slices.Equal(lines[:top], baseline[:top]) || !slices.Equal(lines[top+1:], baseline[top+1:]) ||
			lines[top+2] != rest[top+2] || m.editor.LineInfo() != cursor || m.viewport.YOffset != 0 {
			t.Fatalf("le pas %+v a modifié autre chose que la couleur du trait haut : %q", want, lines)
		}
		head := m.styles.sweep[0].paint("━")
		before, after, found := strings.Cut(lines[top], head)
		trail := before
		neighbor := want.head - want.direction
		if want.direction < 0 {
			trail = after
		}
		if !found || len([]rune(ansi.Strip(before))) != want.head || m.activity.direction != want.direction ||
			(neighbor >= 0 && neighbor < m.width && !strings.Contains(trail, m.styles.sweep[1].paint("━"))) {
			t.Fatalf("point ou traînée au pas %+v : %q", want, lines[top])
		}
		if _, cmd := m.Update(tickMsg{turn}); cmd == nil {
			t.Fatal("le tour actif doit programmer le pas suivant")
		}
	}
	m.resize(15, 24)
	if m.activity.head != 4 || m.editor.Value() != "abc" || m.editor.LineInfo().ColumnOffset != cursor.ColumnOffset || m.viewport.YOffset != 0 {
		t.Fatalf("redimensionnement : activité %+v, curseur %+v, fil %d", m.activity, m.editor.LineInfo(), m.viewport.YOffset)
	}
	lines, top := activityView(m)
	if ansi.Strip(lines[top]) != strings.Repeat("━", 15) || !strings.Contains(lines[top-1], "test") {
		t.Fatalf("barre ou modèle après redimensionnement : %q", lines)
	}
	m.resize(3, 2)
	if view := ansi.Strip(m.View()); strings.Count(view, "\n") != 1 || !strings.Contains(view, "abc") || strings.Contains(view, "━") {
		t.Fatalf("la saisie doit primer sur la bordure : %q", view)
	}
	m.resize(15, 24)
	m.Update(nextTranscriptFragment(m))
	checkActivityStopped(t, m, turn)
}

func TestActivityNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := newTUI(t.Context(), testAgent(t, func(context.Context, io.Writer) error { return nil }), SessionInfo{Model: "test"}, colorsEnabled(true))
	m.resize(6, 24)
	if _, ok := m.startExchange("Question", false)().(tea.BatchMsg); !ok {
		t.Fatal("le départ doit aussi programmer l’animation sans couleur")
	}
	turn := m.turn
	baseline, top := activityView(m)
	for _, start := range []int{0, 0, 1, 2, 3, 3, 3, 2, 1, 0, 0, 0, 1} {
		lines, idx := activityView(m)
		want := strings.Repeat("━", start) + "   " + strings.Repeat("━", 3-start)
		if idx != top || lines[top] != want || !slices.Equal(lines[:top], baseline[:top]) || !slices.Equal(lines[top+1:], baseline[top+1:]) {
			t.Fatalf("encoche attendue %q sur le seul trait haut : %q", want, lines)
		}
		if _, cmd := m.Update(tickMsg{turn}); cmd == nil {
			t.Fatal("le tour actif doit programmer le pas suivant sans couleur")
		}
	}
	m.resize(11, 24)
	if lines, top := activityView(m); lines[top] != "━━━━━   ━━━" {
		t.Fatalf("encoche après redimensionnement : %q", lines[top])
	}
	m.resize(1, 24)
	if lines, top := activityView(m); lines[top] != "━" {
		t.Fatalf("trait sur une seule colonne : %q", lines[top])
	}
	m.resize(11, 24)
	m.Update(nextTranscriptFragment(m))
	checkActivityStopped(t, m, turn)
}

func TestActivityStopsOnErrorOrEscape(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(0)
	for _, mode := range []string{"erreur", "interruption", "NO_COLOR"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "NO_COLOR" {
				t.Setenv("NO_COLOR", "")
			}
			m := newTUI(t.Context(), testAgent(t, func(ctx context.Context, w io.Writer) error {
				if _, err := io.WriteString(w, "Un fragment"); err != nil {
					return err
				}
				if mode == "erreur" {
					return errors.New("erreur fictive")
				}
				<-ctx.Done()
				return ctx.Err()
			}), SessionInfo{Model: "test"}, colorsEnabled(true))
			rest, top := activityView(m)
			cmd := submitModelTest(m, "Question")
			turn := m.turn
			if _, ok := cmd().(tea.BatchMsg); !ok {
				t.Fatal("pas d’animation au départ")
			}
			m.Update(turn.next())
			_, next := m.Update(tickMsg{turn})
			lines, _ := activityView(m)
			if lines[top] == rest[top] || next == nil || strings.ContainsRune(lines[top-1], '◉') ||
				strings.Contains(lines[top-1], "Cooking…") || strings.Contains(lines[top-1], "Esc") {
				t.Fatalf("rendu actif (%s) : %q", mode, lines[top-1:top+1])
			}
			if mode != "erreur" {
				key(m, tea.KeyEsc)
				if lines, top := activityView(m); turn.ctx.Err() == nil || lines[top] != rest[top] {
					t.Fatal("Échap doit interrompre le tour et rétablir le trait au repos")
				}
			}
			m.Update(nextTranscriptFragment(m))
			checkActivityStopped(t, m, turn)
		})
	}
}

func checkActivityStopped(t *testing.T, m *tui, turn *turn) {
	t.Helper()
	lines, top := activityView(m)
	if m.turn != nil || lines[top] != m.styles.rule.paint(strings.Repeat("━", m.width)) {
		t.Fatalf("bordure de repos attendue : %q", lines[top])
	}
	view := m.View()
	if _, cmd := m.Update(tickMsg{turn}); cmd != nil || m.View() != view {
		t.Fatal("un événement tardif a relancé l’animation")
	}
}
