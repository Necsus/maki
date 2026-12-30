package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
)

func setTestSettings(t *testing.T, content string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".maki")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func setTestNoColor(t *testing.T, disabled bool) {
	t.Helper()
	content := `{}`
	if disabled {
		content = `{"no_color":true}`
	}
	setTestSettings(t, content)
}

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
	setTestNoColor(t, true)
	if colorsEnabled(true) || !useTUI(true, true, false) {
		t.Fatal("no_color doit désactiver les couleurs sans désactiver l’éditeur")
	}
	setTestNoColor(t, false)
	t.Setenv("NO_COLOR", "1")
	if !colorsEnabled(true) {
		t.Fatal("NO_COLOR dans l’environnement ne doit plus désactiver les couleurs")
	}
	t.Setenv("TERM", "dumb")
	if newTerminalText(os.Stdout, "vert").interactive {
		t.Fatal("terminal incompatible accepté")
	}
}

func TestTUIEditor(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "local", Model: "modèle"}, false)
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
		if m.editor.Value() != "Un !\nDeux" || lipgloss.Width(view) > width || strings.Contains(view, "❯") || !strings.Contains(view, "local · modèle") {
			t.Fatalf("brouillon %q, rendu %q", m.editor.Value(), view)
		}
	}
	m.editor.SetValue("/quit")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if _, ok := cmd().(tea.QuitMsg); !ok || m.View() != "" {
		t.Fatal("/quit n’a pas fermé l’éditeur")
	}
}

func TestTUICtrlCClearsInput(t *testing.T) {
	a, p := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{}, false)
	const question = "un\ndeux"
	finishModelTurn(t, m, question)
	before := slices.Clone(m.conversation.Messages)
	typeKeys(m, "brouillon")
	checkRecall(t, m, tea.KeyUp, question)
	if cmd := key(m, tea.KeyCtrlC); cmd != nil || m.quitting || m.editor.Value() != "" {
		t.Fatal("le premier Ctrl+C doit vider l’éditeur sans quitter")
	}
	checkLayout(t, m, 1)
	checkRecall(t, m, tea.KeyDown, "")
	checkRecall(t, m, tea.KeyUp, question)
	checkRecall(t, m, tea.KeyDown, "")
	if len(p.inputs) != 1 || !slices.Equal(m.conversation.Messages, before) {
		t.Fatal("Ctrl+C a envoyé une requête ou changé le contexte")
	}
}

func TestTUIQuitDelay(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	start := time.Now()
	if cmd := m.clearOrQuit(start); cmd != nil || m.quitting {
		t.Fatal("un éditeur déjà vide demande aussi deux pressions")
	}
	typeKeys(m, "/")
	if rows, _ := m.commandMenuSize(); rows == 0 {
		t.Fatal("menu de commandes absent")
	}
	if cmd := m.clearOrQuit(start.Add(500 * time.Millisecond)); cmd != nil || m.quitting || m.editor.Value() != "" {
		t.Fatal("une pression à 500 ms doit vider la saisie sans quitter")
	}
	if rows, _ := m.commandMenuSize(); rows != 0 {
		t.Fatal("le menu ne doit pas survivre à l’effacement")
	}
	cmd := m.clearOrQuit(start.Add(999 * time.Millisecond))
	if cmd == nil || !m.quitting {
		t.Fatal("une seconde pression à 499 ms doit quitter")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("commande de sortie absente")
	}
}

func TestTUICtrlCDoesNotInterrupt(t *testing.T) {
	m := newConversation(t, func(ctx context.Context, _ io.Writer) error {
		<-ctx.Done()
		return ctx.Err()
	})
	turn := m.turn
	if cmd := key(m, tea.KeyCtrlC); cmd != nil || m.quitting || m.turn != turn || turn.ctx.Err() != nil {
		t.Fatal("une seule pression ne doit pas interrompre le tour")
	}
	key(m, tea.KeyEsc)
	checkFinalText(t, m, "Generation interrupted.")
}

func newConversation(t *testing.T, f chatFunc) *tui {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	t.Cleanup(cancel)
	m := newTUI(ctx, testAgent(t, f), SessionInfo{Provider: "local", Model: "test"}, false)
	m.editor.SetValue("Question")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return m
}

// Les scénarios du fil traitent les mesures sans les confondre avec du texte ou un outil.
func nextTranscriptFragment(m *tui) fragmentMsg {
	for {
		msg := m.turn.next().(fragmentMsg)
		if msg.inference == nil {
			return msg
		}
		m.Update(msg)
	}
}

func checkFinalText(t *testing.T, m *tui, want string) {
	t.Helper()
	end := nextTranscriptFragment(m)
	if !end.done {
		t.Fatal("fragment supplémentaire inattendu")
	}
	m.Update(end)
	if got := transcript(m); !strings.HasSuffix(got, want) || strings.Contains(got, "retard") {
		t.Fatalf("texte final %q, fin attendue %q", got, want)
	}
	if strings.Contains(m.View(), "Cooking…") || strings.Contains(m.View(), "Esc for interrupt") || strings.Contains(m.View(), "◉") || strings.Contains(transcript(m), "◉") {
		t.Fatalf("animation ou préfixe après la fin du flux : %q", m.View())
	}
	if m.turn != nil || m.quitting || !m.editor.Focused() {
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
	m.dir = "~/dev/maki"
	m.resize(48, 7)
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m.Update(tickMsg{turn})
	checkLayout(t, m, 1)
	checkInitialFooter(t, m, filepath.Join("…", "maki"))
	if m.viewport.AtBottom() {
		t.Fatal("le rafraîchissement ne doit pas recaler le fil en bas")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m.Update(turn.next())
	checkLayout(t, m, 1)
	m.Update(tickMsg{turn})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.turn != turn || !strings.Contains(transcript(m), "   Bon") {
		t.Fatalf("premier fragment : %q", m.View())
	}
	m.Update(turn.next())
	for _, width := range []int{8, 19, 20, 32, 48} {
		m.resize(width, 7)
		if view := m.View(); lipgloss.Width(view) != width || lipgloss.Height(view) != 7 || strings.Contains(view, "◉") || strings.Contains(m.header(), "Esc") {
			t.Fatalf("barres pendant le redimensionnement : %q", view)
		}
	}
	checkFinalText(t, m, "   Bon  jour")
	if strings.Count(m.View(), "jour") != 1 {
		t.Fatal("texte final modifié ou affiché deux fois")
	}
}

func TestTUIResponseSpacing(t *testing.T) {
	m := newConversation(t, func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "premier paragraphe\n\nseconde ligne")
		return err
	})
	m.resize(24, 13)
	m.Update(m.turn.next())
	checkFinalText(t, m, "  premier paragraphe\n\n  seconde ligne")
	lines := strings.Split(m.View(), "\n")
	if strings.TrimSpace(lines[3]) != "" || lines[4] != "  premier paragraphe    " ||
		strings.TrimRight(lines[6], " ") != "  seconde ligne" || strings.TrimSpace(lines[7]) != "" {
		t.Fatalf("marges de la réponse : %q", lines)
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
		want := "Generation interrupted."
		if text != "" {
			m.Update(old.next())
			want = "  début\n  " + want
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
		checkFinalText(t, m, "  suite")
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
			want = "  début\n  Partial response: " + want
		}
		checkFinalText(t, m, want)
	}
}

func (m *tui) response(x *exchange) string {
	return m.renderResponse(x, &textRows{})
}

func transcript(m *tui) string {
	v := m.viewport
	v.Height = v.TotalLineCount()
	v.GotoTop()
	lines := strings.Split(v.View(), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func checkLayout(t *testing.T, m *tui, rows int) {
	t.Helper()
	// La vidéo inverse du curseur reste active sans couleur.
	view := strings.NewReplacer("\x1b[7m", "", "\x1b[0m", "").Replace(m.View())
	lines := strings.Split(view, "\n")
	if len(lines) != m.height {
		t.Fatalf("hauteur incorrecte : %q", view)
	}
	rule := strings.Repeat("━", m.width)
	top := lines[m.height-rows-3]
	gap := 0
	if m.turn != nil && m.turn.ctx.Err() == nil {
		gap = min(3, m.width-1)
	}
	if lipgloss.Width(view) != m.width || strings.ContainsAny(view, "❯\x1b") ||
		strings.Count(top, " ") != gap || strings.ReplaceAll(top, " ", "━") != rule || lines[m.height-2] != rule ||
		!strings.HasSuffix(lines[m.height-rows-4], m.model) ||
		strings.Contains(lines[m.height-rows-4], "Esc") ||
		strings.Contains(lines[m.height-1], "Esc for interrupt") {
		t.Fatalf("disposition incorrecte (%d lignes de saisie attendues) : %q", rows, view)
	}
}

func checkInitialFooter(t *testing.T, m *tui, dir string) {
	t.Helper()
	footer := strings.Split(m.View(), "\n")[m.height-1]
	left, ok := strings.CutSuffix(footer, "  dev  "+emptyStats)
	if !ok || strings.TrimRight(left, " ") != dir {
		t.Fatalf("dossier %q et indicateurs vides attendus : %q", dir, footer)
	}
}

func TestTUILaunchDir(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(key, filepath.Dir(dir))
	}
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "local", Model: "test"}, false)
	for _, key := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(key, dir)
	}
	if launchDir() != "~" {
		t.Fatal("le dossier personnel doit être abrégé")
	}
	checkInitialFooter(t, m, filepath.Join("~", filepath.Base(dir)))
	if strings.ContainsAny(statusText("a\n\tb\x1b[2J"), "\n\t\x1b") {
		t.Fatal("séquence de contrôle dans la barre d’état")
	}
}

func TestTUIAltEnterInsertsNewline(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "local", Model: "test"}, false)
	m.resize(40, 12)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("un")})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("deux")})
	if m.editor.Value() != "un\ndeux" || m.turn != nil {
		t.Fatalf("Option+Entrée n’insère pas de ligne : %q / %+v", m.editor.Value(), m.turn)
	}
}

func TestTUIEditorHeight(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "local", Model: "test"}, false)
	m.resize(20, 10)
	checkLayout(t, m, 1)
	write := func(s string) { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }
	write("premier")
	m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	write("deuxième troisième")
	checkLayout(t, m, 2)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	write("fin")
	checkLayout(t, m, 3)
	if !strings.Contains(m.View(), "premier") || m.editor.Value() != "premier deuxième troisième\nfin" {
		t.Fatalf("brouillon tronqué : %q", m.View())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	write("suite")
	checkLayout(t, m, 3)
	if strings.Contains(m.View(), "premier") || !strings.Contains(m.View(), "suite") {
		t.Fatalf("défilement interne : %q", m.View())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlHome})
	if !strings.Contains(m.View(), "\x1b[7mp\x1b[0mremier") || strings.Contains(m.View(), "suite") {
		t.Fatalf("début du brouillon invisible : %q", m.View())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlEnd})
	m.resize(50, 20)
	checkLayout(t, m, 3)
	if !strings.Contains(m.View(), "premier deuxième troisième") || !strings.Contains(m.View(), "suite") {
		t.Fatalf("brouillon après agrandissement : %q", m.View())
	}
	for range len([]rune("\nfin\nsuite")) {
		m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	checkLayout(t, m, 1)
	m.resize(8, 10)
	if !strings.HasPrefix(strings.Split(m.View(), "\n")[7], "e\x1b[7m ") || m.editor.Height() != 3 {
		t.Fatalf("curseur après réduction : %q", m.View())
	}
	for _, h := range []int{1, 2, 3, 4, 5} {
		m.resize(15, h)
		if m.editor.Height() != 1 || lipgloss.Height(m.View()) != h {
			t.Fatalf("petite fenêtre : %q", m.View())
		}
	}
}

func TestTUIPasteAndDelete(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "local", Model: "test"}, false)
	m.resize(40, 10)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("un\ndeux\ntrois\nquatre\n")})
	checkLayout(t, m, 3)
	if !strings.Contains(m.View(), "quatre") || strings.Contains(m.View(), "deux") {
		t.Fatalf("curseur après collage : %q", m.View())
	}
	for range len("\nquatre\n") {
		m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	}
	if got := m.View(); !strings.Contains(got, "un") || !strings.Contains(got, "trois") {
		t.Fatalf("le brouillon tient à nouveau dans l’éditeur : %q", got)
	}
}

func TestTUIScrollDuringStream(t *testing.T) {
	m := newConversation(t, func(_ context.Context, w io.Writer) error {
		for i := range 24 {
			if _, err := fmt.Fprintf(w, "ligne %02d\n", i); err != nil {
				return err
			}
		}
		return nil
	})
	m.resize(48, 10)
	checkLayout(t, m, 1)
	for range 18 {
		m.Update(m.turn.next())
	}
	checkLayout(t, m, 1)
	if !strings.Contains(m.View(), "ligne 17") {
		t.Fatal("suivi initial inactif")
	}
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	if m.viewport.AtBottom() {
		t.Fatal("molette sans effet")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	reading := m.View()
	if !strings.Contains(reading, "ligne 08") {
		t.Fatalf("page précédente : %q", reading)
	}
	for range 3 {
		m.Update(m.turn.next())
		if m.View() != reading {
			t.Fatal("déplacement pendant la lecture")
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	// Les trois lignes arrivées pendant la lecture demandent un cran de plus.
	for range 2 {
		m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	}
	if !m.viewport.AtBottom() {
		t.Fatal("retour en bas impossible")
	}
	for range 3 {
		m.Update(m.turn.next())
	}
	if !strings.Contains(m.View(), "ligne 23") {
		t.Fatal("le suivi n’a pas repris")
	}
	checkFinalText(t, m, "ligne 23")
	checkLayout(t, m, 1)
	m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	before := m.viewport.YOffset
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.viewport.YOffset != before {
		t.Fatal("les flèches ne doivent pas déplacer la conversation")
	}
}

type captureProvider struct {
	chatFunc
	questions chan []agent.Message
}

func (p captureProvider) Chat(_ context.Context, _ string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	p.questions <- prompt.Messages
	_, err := io.WriteString(out, "réponse")
	return agent.Usage{}, err
}

func TestTUIQuestions(t *testing.T) {
	p := captureProvider{questions: make(chan []agent.Message, 2)}
	a, err := agent.New(t.Context(), p, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test"}, false)
	var want []agent.Message
	for _, question := range []string{"  un  deux\ntrois  ", "suite"} {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(question), Paste: true})
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		checkLayout(t, m, 1)
		m.Update(m.turn.next())
		checkFinalText(t, m, "  réponse")
		want = append(want, agent.Message{Role: "user", Content: question})
		if got := <-p.questions; !slices.Equal(got, want) {
			t.Fatalf("messages transmis : %#v, attendu %#v", got, want)
		}
		want = append(want, agent.Message{Role: "assistant", Content: "réponse"})
	}
	if got := transcript(m); !strings.Contains(got, "  ▌   un  deux\n  ▌ trois") || !strings.Contains(got, "\n  ▌ suite\n") || strings.Count(got, "\n  réponse") != 2 {
		t.Fatalf("échanges sans couleur : %q", got)
	}
}

func TestTUIQuestionGutterNoColorOnly(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "local", Model: "test"}, false)
	m.resize(16, 30)
	x := &exchange{question: "un\n\ndeux trois quatre"}
	x.answer.WriteString("réponse")
	notice := &exchange{question: "avis local", local: true}
	m.exchanges = []*exchange{x, notice}
	m.reflow()
	m.viewport.GotoBottom()
	got := transcript(m)
	if !strings.Contains(got, "  ▌ un\n  ▌\n  ▌ deux\n  ▌ trois\n  ▌ quatre") {
		t.Fatalf("gouttière de question absente ou mal repliée : %q", got)
	}
	if !strings.Contains(got, "  réponse") || !strings.Contains(got, "    avis\n    local") || strings.Contains(got, "▌ avis") || strings.Contains(got, "▌ local") {
		t.Fatalf("réponse ou message local marqué par erreur : %q", got)
	}
	m.styles.question = tint("44")
	m.reflow()
	if strings.Contains(transcript(m), "▌") {
		t.Fatalf("gouttière présente en mode couleur : %q", transcript(m))
	}
	m.styles.question = ""
	m.resize(4, 30)
	m.reflow()
	if strings.Contains(transcript(m), "▌") {
		t.Fatalf("gouttière présente sans place suffisante : %q", transcript(m))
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
		if s.interrupt && part.text != "" {
			ctrlC := func() tea.Msg { return tea.KeyMsg{Type: tea.KeyCtrlC} }
			return s, tea.Batch(cmd, tea.Sequence(ctrlC, ctrlC))
		}
		if !s.interrupt && part.done {
			return s, tea.Sequence(cmd, tea.Quit)
		}
	}
	return s, cmd
}

func TestTUIWrap(t *testing.T) {
	// Vérifier que le dernier mot n’est pas dupliqué à la fin du flux.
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
			m := newTUI(ctx, a, SessionInfo{Provider: "local", Model: "test"}, false)
			m.resize(50, 10)
			m.editor.SetValue("Question")
			m.submit()
			m.Update(m.turn.next())
			if tc.interrupt {
				m.Update(tea.KeyMsg{Type: tea.KeyEsc})
			}
			m.Update(nextTranscriptFragment(m))
			want := "  " + prefix + "\n  " + end
			if tc.interrupt {
				want += "\n  Generation interrupted."
			}
			if got := transcript(m); !strings.HasSuffix(got, want) {
				t.Fatalf("fin de réponse altérée : %q", got)
			}
			m.resize(100, 15)
			if got := transcript(m); !strings.Contains(got, "  "+prefix+" "+end) || strings.Count(got, end) != 1 {
				t.Fatalf("réponse altérée après élargissement : %q", got)
			}
		})
	}
}

func TestTUIFullScreen(t *testing.T) {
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
		m := newTUI(ctx, a, SessionInfo{Provider: "local", Model: "test"}, false)
		p := tea.NewProgram(scenario{m, interrupt}, tea.WithContext(ctx), tea.WithInput(nil), tea.WithOutput(&output), tea.WithoutSignalHandler(), tea.WithAltScreen(), tea.WithMouseCellMotion())
		_, err := p.Run()
		cancel()
		if err != nil || m.turn != nil {
			t.Fatalf("boucle non terminée : %v", err)
		}
		screen, restored, ok := strings.Cut(output.String(), "\x1b[?1049l")
		if !ok || !strings.Contains(screen, "\x1b[?1049h") || !strings.Contains(screen, "\x1b[?1002h") ||
			strings.Contains(restored, "Question") || strings.Contains(restored, "◉") || strings.Contains(restored, "ligne") {
			t.Fatalf("restauration du terminal : %q", output.String())
		}
		log := transcript(m)
		if interrupt {
			if !m.quitting || !strings.Contains(log, "  inachevé") {
				t.Fatalf("double Ctrl+C : %q", log)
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
