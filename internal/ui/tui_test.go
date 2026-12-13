package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestTUIMode(t *testing.T) {
	if !useTUI(true, true, false) || useTUI(false, true, false) || useTUI(true, false, false) || useTUI(true, true, true) {
		t.Fatal("le mode TUI exige deux terminaux interactifs sans traces partagées")
	}
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if interactiveDevice(f) {
		t.Fatal("le périphérique nul ne doit pas activer la TUI")
	}
	t.Setenv("NO_COLOR", "")
	if colorsEnabled(true) || !useTUI(true, true, false) {
		t.Fatal("NO_COLOR doit désactiver les couleurs sans désactiver l’éditeur")
	}
	t.Setenv("TERM", "dumb")
	if newTerminalText(os.Stdout, "vert").interactive {
		t.Fatal("terminal incompatible accepté")
	}
}

func TestTUIEditor(t *testing.T) {
	m := newTUI(t.Context(), nil, "local", "modèle", false)
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.turn != nil {
		t.Fatal("question vide envoyée")
	}
	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("Un")},
		{Type: tea.KeyCtrlJ},
		{Type: tea.KeyRunes, Runes: []rune("Deux")},
		{Type: tea.KeyUp}, {Type: tea.KeyEnd},
		{Type: tea.KeyRunes, Runes: []rune(" !")},
	} {
		m.Update(key)
	}
	for _, width := range []int{20, 72} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 10})
		view := m.View()
		if m.editor.Value() != "Un !\nDeux" || lipgloss.Width(view) > width || strings.Count(view, "❯") != 1 || !strings.Contains(view, "local · modèle") {
			t.Fatalf("brouillon %q, rendu %q", m.editor.Value(), view)
		}
	}
	m.editor.SetValue("/quit")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if _, ok := cmd().(tea.QuitMsg); !ok || m.View() != "" {
		t.Fatal("/quit n’a pas fermé l’éditeur")
	}
}

func newConversation(t *testing.T, f chatFunc) *tui {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	t.Cleanup(cancel)
	m := newTUI(ctx, testAgent(t, f), "local", "test", false)
	m.editor.SetValue("Question")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return m
}

func checkFinalText(t *testing.T, m *tui, want string) {
	t.Helper()
	turn := m.turn
	end := turn.next().(fragmentMsg)
	if !end.done {
		t.Fatal("fragment supplémentaire inattendu")
	}
	if got := m.finalText(); got != want {
		t.Fatalf("texte final %q, attendu %q", got, want)
	}
	m.Update(end)
	if m.turn == nil {
		t.Fatal("éditeur réactivé avant la publication du texte")
	}
	m.Update(publishedMsg{turn})
	if m.turn != nil || m.quitting {
		t.Fatal("l’éditeur doit reprendre la main")
	}
}

func TestTUIStream(t *testing.T) {
	m := newConversation(t, func(_ context.Context, w io.Writer) error {
		for _, s := range []string{"", " Bon", "  jour"} {
			if _, err := io.WriteString(w, s); err != nil {
				return err
			}
		}
		return nil
	})
	turn := m.turn
	m.Update(tickMsg{turn})
	if !strings.Contains(m.View(), " ◉◝ Working…") || !strings.Contains(m.View(), "Échap : interrompre") {
		t.Fatalf("attente : %q", m.View())
	}
	m.Update(turn.next())
	m.Update(tickMsg{turn})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.turn != turn || !strings.Contains(m.View(), "◉  Bon") || strings.Contains(m.View(), "Working…") {
		t.Fatalf("premier fragment : %q", m.View())
	}
	m.Update(turn.next())
	checkFinalText(t, m, "◉  Bon  jour")
	if strings.Contains(m.View(), "jour") {
		t.Fatal("texte final modifié ou affiché deux fois")
	}
}

func TestTUIInterrupt(t *testing.T) {
	for _, text := range []string{"", "début"} {
		m := newConversation(t, func(ctx context.Context, w io.Writer) error {
			if _, err := io.WriteString(w, text); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		})
		old := m.turn
		want := "Génération interrompue."
		if text != "" {
			m.Update(old.next())
			want = "◉ début\n" + want
		}
		m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		checkFinalText(t, m, want)
		m.agent = testAgent(t, func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, "suite")
			return err
		})
		m.editor.SetValue("question suivante")
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m.Update(fragmentMsg{turn: old, text: "retard"})
		m.Update(tickMsg{old})
		m.Update(m.turn.next())
		checkFinalText(t, m, "◉ suite")
	}
}

func TestTUIErrors(t *testing.T) {
	for _, text := range []string{"", "début"} {
		m := newConversation(t, func(_ context.Context, w io.Writer) error {
			if _, err := io.WriteString(w, text); err != nil {
				return err
			}
			return errors.New("flux interrompu")
		})
		want := "flux interrompu"
		if text != "" {
			m.Update(m.turn.next())
			want = "◉ début\nRéponse partielle : " + want
		}
		checkFinalText(t, m, want)
	}
}

// Ce scénario exécute la vraie boucle Bubble Tea sans clavier ni terminal réel.
type scenario struct {
	*tui
	interrupt bool
}

func (s scenario) Init() tea.Cmd {
	s.editor.SetValue("Question")
	return tea.Sequence(func() tea.Msg { return tea.WindowSizeMsg{Width: 50, Height: 8} }, func() tea.Msg { return tea.KeyMsg{Type: tea.KeyEnter} })
}

func (s scenario) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := s.tui.Update(msg)
	if part, ok := msg.(fragmentMsg); ok {
		if s.interrupt && !part.done {
			return s, tea.Batch(cmd, func() tea.Msg { return tea.KeyMsg{Type: tea.KeyCtrlC} })
		}
		if !s.interrupt && part.done {
			return s, tea.Sequence(cmd, tea.Quit)
		}
	}
	return s, cmd
}

func TestTUIWrapBeforePublication(t *testing.T) {
	// À 50 colonnes, le terminal couperait « passage » après « pass ».
	// L’aperçu reporte le mot entier. Un retour implicite à la publication
	// laisserait donc les quatre derniers caractères de l’aperçu à l’écran.
	prefix := strings.Repeat("a", 43)
	end := "passage qui vous intéresse."
	for _, tc := range []struct {
		name      string
		newline   string
		interrupt bool
	}{
		{"fin", "", false},
		{"ligne", "\n", false},
		{"interruption", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			a := testAgent(t, func(ctx context.Context, w io.Writer) error {
				_, err := io.WriteString(w, prefix+" "+end+tc.newline)
				if tc.interrupt && err == nil {
					<-ctx.Done()
					return ctx.Err()
				}
				return err
			})
			var output bytes.Buffer
			m := newTUI(ctx, a, "local", "test", false)
			p := tea.NewProgram(scenario{m, tc.interrupt}, tea.WithContext(ctx), tea.WithInput(nil), tea.WithOutput(&output), tea.WithoutSignalHandler())
			if _, err := p.Run(); err != nil {
				t.Fatal(err)
			}
			log := output.String()
			start := strings.LastIndex(log, "◉ "+prefix)
			if start < 0 || !strings.Contains(log[start:], "\r\n"+end) {
				t.Fatalf("le dernier rendu ne revient pas à la ligne avant « passage » : %q", log)
			}
		})
	}
}

func TestTUIInline(t *testing.T) {
	for _, interrupt := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		a := testAgent(t, func(ctx context.Context, w io.Writer) error {
			if interrupt {
				if _, err := io.WriteString(w, "inachevé"); err != nil {
					return err
				}
				<-ctx.Done()
				return ctx.Err()
			}
			for i := range 40 {
				if _, err := fmt.Fprintf(w, "ligne %02d\n", i); err != nil {
					return err
				}
			}
			return nil
		})
		var output bytes.Buffer
		m := newTUI(ctx, a, "local", "test", false)
		p := tea.NewProgram(scenario{m, interrupt}, tea.WithContext(ctx), tea.WithInput(nil), tea.WithOutput(&output), tea.WithoutSignalHandler())
		_, err := p.Run()
		cancel()
		if err != nil || m.turn != nil {
			t.Fatalf("boucle non terminée : %v", err)
		}
		log := output.String()
		if !strings.Contains(log, "❯ Question") || strings.Contains(log, "\x1b[?1049h") {
			t.Fatalf("rendu inline incorrect : %q", log)
		}
		if interrupt {
			if !m.quitting || !strings.Contains(log, "◉ inachevé") || !strings.Contains(log, "interrompue") {
				t.Fatalf("Ctrl+C : %q", log)
			}
			continue
		}
		for i := range 40 {
			line := fmt.Sprintf("ligne %02d", i)
			if strings.Count(log, line) != 1 {
				t.Fatalf("ligne absente ou répétée : %s", line)
			}
		}
	}
}
