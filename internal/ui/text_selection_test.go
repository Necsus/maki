package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

func TestHighlightSelection(t *testing.T) {
	view := tint("31").paint("a界e\u0301🧑‍💻z  ") + "\n\n" + tint("44").paint("  suite   ")
	rows := textRows{{right: 7}, {before: "\n"}, {right: 7, before: "\n"}}
	for _, tc := range []struct {
		from, to image.Point
		want     string
	}{
		{image.Pt(2, 0), image.Pt(4, 0), "界e\u0301🧑‍💻"},
		{image.Pt(3, 0), image.Pt(4, 2), "e\u0301🧑‍💻z\n\n  sui"},
		{image.Pt(1, 0), image.Pt(1, 0), ""},
		{image.Pt(7, 2), image.Pt(9, 2), ""},
	} {
		for range 2 {
			marked, text := highlightSelection(view, rows, tc.from, tc.to)
			if text != tc.want || ansi.Strip(marked) != ansi.Strip(view) {
				t.Fatalf("%v → %v : sélection %q, rendu %q", tc.from, tc.to, text, marked)
			}
			if strings.Contains(marked, "\x1b[7m") != (text != "") {
				t.Fatalf("surbrillance incorrecte : %q", marked)
			}
			tc.from, tc.to = tc.to, tc.from
		}
	}
}

func leftMouse(m *tui, action tea.MouseAction, x, y int) tea.Cmd {
	_, cmd := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: action, X: x, Y: y})
	return cmd
}

func copyPanel(t *testing.T, panel, text string, width, height int) (*tui, *string) {
	t.Helper()
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.styles = palette{blue: "34", question: "44"}
	m.resize(width, height)
	var copied string
	m.copyText = func(_ context.Context, text string) error {
		copied = text
		return nil
	}
	if panel == "context" {
		m.inspect("Context", contextBlock{role: "user", body: text})
	} else {
		x := &exchange{question: "Question"}
		if panel == "question" {
			x.question = text
		} else {
			x.answer.WriteString(text)
		}
		m.exchanges = []*exchange{x}
		m.reflow()
		m.viewport.GotoBottom()
	}
	if len(m.rows) != m.viewport.TotalLineCount() {
		t.Fatalf("%d repères pour %d lignes", len(m.rows), m.viewport.TotalLineCount())
	}
	return m, &copied
}

func dragCopy(t *testing.T, m *tui, from, to image.Point) string {
	t.Helper()
	before := m.viewport.View()
	leftMouse(m, tea.MouseActionPress, from.X, from.Y)
	leftMouse(m, tea.MouseActionMotion, to.X, to.Y)
	marked := m.conversationView()
	if ansi.Strip(marked) != ansi.Strip(before) {
		t.Fatalf("le geste a modifié le texte visible : %q", marked)
	}
	cmd := leftMouse(m, tea.MouseActionRelease, to.X, to.Y)
	if cmd == nil {
		t.Fatalf("aucune copie %v → %v : %q", from, to, marked)
	}
	m.Update(cmd())
	if !strings.Contains(m.footer(), "Copied") {
		t.Fatal("confirmation absente")
	}
	return marked
}

func TestCopyWrappedPassage(t *testing.T) {
	const text = "alpha   beta界bot\nabcdefghijklmnopqr\n  x  =  1  \n\n│ fin界"
	for _, panel := range []string{"context", "question", "answer"} {
		for _, width := range []int{16, 36} {
			t.Run(fmt.Sprintf("%s/%d", panel, width), func(t *testing.T) {
				m, copied := copyPanel(t, panel, text, width, 24)
				want := strings.Split(text, "\n")
				if width == 16 {
					cut := width - 4
					if panel == "context" {
						cut = width - 2
					}
					want = append([]string{"alpha", "beta界bot", want[1][:cut], want[1][cut:]}, want[2:]...)
				}
				view := ansi.Strip(m.viewport.View())
				start, _, found := strings.Cut(view, "alpha")
				if !found {
					t.Fatalf("passage absent : %q", view)
				}
				y := strings.Count(start, "\n")
				from, to := image.Pt(0, y), image.Pt(width-1, y+len(want)-1)
				for range 2 {
					marked := strings.Split(dragCopy(t, m, from, to), "\n")
					if *copied != text {
						t.Fatalf("copie %q, attendu %q, vue %q", *copied, text, view)
					}
					for i, line := range want {
						got := marked[y+i]
						if line == "" && strings.Contains(got, "\x1b[7m") || line != "" && !strings.Contains(got, tint("7").paint(line)) {
							t.Fatalf("surbrillance de %q : %q", line, got)
						}
					}
					from, to = to, from
				}
			})
		}
	}
}

func TestCopyQuestionGutterNoColor(t *testing.T) {
	const text = "alpha beta gamma delta"
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.resize(20, 24)
	var copied string
	m.copyText = func(_ context.Context, s string) error {
		copied = s
		return nil
	}
	m.exchanges = []*exchange{{question: text}}
	m.reflow()
	m.viewport.GotoBottom()
	view := ansi.Strip(m.viewport.View())
	start, _, found := strings.Cut(view, "alpha")
	if !found || !strings.Contains(view, "  ▌ alpha") {
		t.Fatalf("question ou gouttière absente : %q", view)
	}
	y := strings.Count(start, "\n")
	dragCopy(t, m, image.Pt(4, y), image.Pt(19, y+1))
	if copied != text {
		t.Fatalf("copie %q, attendu %q", copied, text)
	}
}

func TestCopyTabs(t *testing.T) {
	const text = "abcd\tefghijklmn\n\t界\tx"
	for _, panel := range []string{"context", "question", "answer"} {
		t.Run(panel, func(t *testing.T) {
			m, copied := copyPanel(t, panel, text, 16, 20)
			prefix, _, found := strings.Cut(m.viewport.View(), "abcd")
			if !found {
				t.Fatal("texte absent")
			}
			y := strings.Count(prefix, "\n")
			dragCopy(t, m, image.Pt(2, y), image.Pt(15, y+2))
			if *copied != text {
				t.Fatalf("tabulations perdues : %q", *copied)
			}
			dragCopy(t, m, image.Pt(4, y+2), image.Pt(12, y+2))
			if *copied != "  界\tx" {
				t.Fatalf("sélection partielle : %q", *copied)
			}
		})
	}
}

func TestCopyContextTrailingSpaces(t *testing.T) {
	const text = "abcdefghij    \nsuite"
	m, copied := copyPanel(t, "context", text, 12, 22)
	for _, role := range []string{"user", "result"} {
		m.inspect("Context", contextBlock{role: role, body: text})
		view := ansi.Strip(m.viewport.View())
		start, _, found := strings.Cut(view, "abcdefghij")
		if !found {
			t.Fatalf("passage absent : %q", view)
		}
		y := strings.Count(start, "\n")
		// Seul le repli strict des résultats montre les quatre espaces.
		want, end := "abcdefghij\nsuite", y+1
		if role == "result" {
			want, end = text, y+2
		}
		dragCopy(t, m, image.Pt(2, y), image.Pt(6, end))
		if *copied != want {
			t.Fatalf("%s : copie %q, attendu %q : %q", role, *copied, want, view)
		}
	}
}

func TestCopyVisibleToolTrace(t *testing.T) {
	m, copied := copyPanel(t, "answer", "avant", 30, 22)
	command := strings.Repeat("a", 120)
	event := agent.ToolExecution{
		Name:      "bash",
		Arguments: map[string]any{"command": command + "masqué"},
		Output:    "\x1b[31m│ sortie\x1b[0m\n  résultat",
	}
	m.current().addTools(m.styles.executionTrace(event))
	m.current().answer.WriteString("après")
	m.exchanges = append(m.exchanges, &exchange{question: "suite"})
	m.reflow()
	m.viewport.GotoBottom()
	view := ansi.Strip(m.viewport.View())
	prefix, _, found := strings.Cut(view, "avant")
	if !found || len(m.rows) != m.viewport.TotalLineCount() {
		t.Fatalf("trace absente ou décalée : %q", view)
	}
	y := strings.Count(prefix, "\n")
	marked := dragCopy(t, m, image.Pt(2, y), image.Pt(6, m.viewport.Height-2))
	want := "avant\n✓ $ " + `"` + command + `\u2026"` + "\n│ sortie\n  résultat\naprès\nsuite"
	if *copied != want || !strings.Contains(marked, tint("7").paint("  résultat")) {
		t.Fatalf("copie %q, attendu %q : %q", *copied, want, marked)
	}
}

func TestCopyAfterScrollAndMarginDrag(t *testing.T) {
	for _, panel := range []string{"context", "answer"} {
		t.Run(panel, func(t *testing.T) {
			m, copied := copyPanel(t, panel, "hors champ\nabcdefghijABCDEFGHIJklmnopqrst\nfin\nmasqué", 14, 8)
			m.viewport.GotoTop()
			for !m.viewport.AtBottom() && !strings.Contains(strings.Split(m.viewport.View(), "\n")[0], "CDE") {
				m.viewport.ScrollDown(1)
			}
			want := "CDEFGHIJklm"
			if panel == "context" {
				want = "EFGHIJklmnopq"
			}
			dragCopy(t, m, image.Pt(4, 0), image.Pt(4, 1))
			if *copied != want {
				t.Fatalf("copie partielle %q, attendu %q : %q", *copied, want, m.viewport.View())
			}
			m.Update(copyNoticeExpired{m.copiedUntil})
			leftMouse(m, tea.MouseActionPress, 0, 0)
			leftMouse(m, tea.MouseActionMotion, 1, 2)
			if m.conversationView() != m.viewport.View() || leftMouse(m, tea.MouseActionRelease, 1, 2) != nil || *copied != want || strings.Contains(m.footer(), "Copied") {
				t.Fatal("la marge seule a déclenché une sélection ou une copie")
			}
		})
	}
}

func TestConversationSelectionDuringStream(t *testing.T) {
	m := newConversation(t, func(_ context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, "premier\nsecond"); err != nil {
			return err
		}
		_, err := io.WriteString(w, strings.Repeat("\nsuite", 10))
		return err
	})
	var copies []string
	m.copyText = func(_ context.Context, text string) error {
		copies = append(copies, text)
		return nil
	}
	m.resize(44, 12)
	m.Update(m.turn.next())
	y := m.viewport.Height - 3 // Une ligne de marge après la réponse.
	leftMouse(m, tea.MouseActionPress, 5, y)
	if cmd := leftMouse(m, tea.MouseActionMotion, 4, y+1); cmd != nil || len(copies) != 0 {
		t.Fatal("copie avant le relâchement")
	}
	m.Update(m.turn.next())
	if !strings.Contains(m.View(), "pre\x1b[7mmier\x1b[0m") {
		t.Fatalf("la sélection a bougé pendant le flux : %q", m.View())
	}
	cmd := leftMouse(m, tea.MouseActionRelease, 4, y+1)
	if cmd == nil {
		t.Fatal("copie absente")
	}
	m.Update(cmd())
	if len(copies) != 1 || copies[0] != "mier\nsec" || strings.Contains(m.View(), "premier") {
		t.Fatalf("copie %q, reprise du flux : %q", copies, m.View())
	}
	checkFinalText(t, m, "  suite")
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	if m.viewport.AtBottom() {
		t.Fatal("molette inactive après sélection")
	}
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if !m.viewport.AtBottom() {
		t.Fatal("retour en bas impossible")
	}
}

func TestCopyNotice(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.dir = "~/maki"
	m.styles.green = tint("32")
	before := m.footer()
	_, cmd := m.Update(clipboardResult{})
	if cmd == nil || !strings.HasPrefix(m.footer(), "\x1b[32mCopied") || ansi.Strip(m.footer()) != strings.Replace(before, m.dir, "Copied", 1) {
		t.Fatalf("confirmation de copie : %q", m.footer())
	}
	// Simuler deux copies rapprochées sans attendre le délai réel.
	first := m.copiedUntil
	m.Update(clipboardResult{})
	m.Update(copyNoticeExpired{first.Add(-time.Millisecond)})
	if !strings.Contains(m.footer(), "Copied") {
		t.Fatal("une expiration ancienne a masqué la dernière confirmation")
	}
	m.Update(copyNoticeExpired{m.copiedUntil})
	if m.footer() != before {
		t.Fatalf("dossier non rétabli : %q", m.footer())
	}
	m.resize(8, 10)
	m.Update(clipboardResult{})
	if got := ansi.Strip(m.footer()); !strings.HasPrefix(got, "Copied") || ansi.StringWidth(got) > m.width {
		t.Fatalf("confirmation en fenêtre étroite : %q", got)
	}
	m.Update(clipboardResult{errors.New("échec simulé")})
	key(m, tea.KeyLeft)
	if strings.Contains(m.footer(), "Copied") {
		t.Fatal("confirmation réaffichée après un échec")
	}
}

func TestContextSelection(t *testing.T) {
	a, p := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{}, false)
	var copied string
	m.copyText = func(_ context.Context, text string) error {
		copied = text
		return errors.New("échec simulé")
	}
	submitModelTest(m, "/context")
	leftMouse(m, tea.MouseActionPress, 6, 0)
	leftMouse(m, tea.MouseActionMotion, 0, 0)
	if !strings.HasPrefix(m.View(), "\x1b[7mContext\x1b[0m") {
		t.Fatalf("sélection dans /context : %q", m.View())
	}
	cmd := leftMouse(m, tea.MouseActionRelease, 0, 0)
	if cmd == nil {
		t.Fatal("copie absente")
	}
	m.Update(cmd())
	if copied != "Context" || len(p.inputs) != 0 || !strings.Contains(m.View(), "Clipboard copy failed") {
		t.Fatalf("texte copié %q, erreur non signalée ou requête inattendue", copied)
	}
	for _, y := range []int{0, m.viewport.Height, m.height - 1} {
		leftMouse(m, tea.MouseActionPress, 0, y)
		if cmd := leftMouse(m, tea.MouseActionRelease, 0, 0); cmd != nil {
			t.Fatalf("copie sur clic simple ou depuis la ligne %d hors conversation", y)
		}
	}
	leftMouse(m, tea.MouseActionPress, 0, 0)
	m.resize(30, 10)
	if cmd := leftMouse(m, tea.MouseActionRelease, 6, 0); cmd != nil {
		t.Fatal("copie après redimensionnement")
	}
	leftMouse(m, tea.MouseActionPress, 0, 0)
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if cmd := leftMouse(m, tea.MouseActionRelease, 6, 0); cmd != nil || m.viewport.AtTop() {
		t.Fatal("la molette doit interrompre le geste et faire défiler /context")
	}
	if cmd := key(m, tea.KeyCtrlC); cmd != nil || m.quitting || m.inspection == "" {
		t.Fatal("un seul Ctrl+C doit laisser /context ouvert")
	}
}

func TestCopyStatsPanel(t *testing.T) {
	d := func(value time.Duration) *time.Duration { return &value }
	i := func(value int) *int { return &value }
	report := &agent.TurnReport{Stop: agent.StopComplete, Steps: []agent.TurnStep{
		{Inference: &agent.Inference{Confirmed: true, Duration: d(time.Second), FirstText: d(300 * time.Millisecond), Usage: agent.Usage{Input: i(1200), Output: i(80), Cached: i(600)}}},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleAutomatic, Outcome: agent.ToolOutcomeSucceeded,
			Execution: d(3 * time.Millisecond), ResultBytes: 12, Delivery: agent.DeliveryConfirmed}},
	}}
	m := newTUI(t.Context(), nil, SessionInfo{}, false)
	m.styles = palette{command: tint("35"), green: tint("32"), blue: tint("34"), yellow: tint("33"), red: tint("31"), gray: tint("90"), rule: tint("90")}
	m.resize(32, 60)
	var copied string
	m.copyText = func(_ context.Context, text string) error {
		copied = text
		return nil
	}
	m.inspectStats(statsSnapshot{turns: sessionStats{attempt: report, success: report}})
	if len(m.rows) != m.viewport.TotalLineCount() {
		t.Fatalf("%d repères pour %d lignes", len(m.rows), m.viewport.TotalLineCount())
	}
	view := ansi.Strip(m.viewport.View())
	start := strings.Index(view, "Last attempt")
	end := strings.Index(view, "Stop: final answer")
	if start < 0 || end < start {
		t.Fatalf("passage absent : %q", view)
	}
	from := image.Pt(0, strings.Count(view[:start], "\n"))
	to := image.Pt(31, strings.Count(view[:end], "\n"))
	dragCopy(t, m, from, to)
	want := "Last attempt\n" +
		"Inference 1 · confirmed · duration 1000 ms · first text 300 ms · throughput 80.0 tokens/s\n" +
		"Input: 1200   Output: 80\n" +
		"Cached: 600   Cache rate: 50.0%   Uncached: 600\n" +
		"Tool: read\n" +
		"Rule: automatic\n" +
		"Approval wait: — (not applicable)\n" +
		"Execution: 3 ms\n" +
		"Result: sent (12 bytes, confirmed)\n" +
		"Stop: final answer"
	if copied != want {
		t.Fatalf("copie %q, attendu %q : %q", copied, want, view)
	}
}

func TestCopyTextPanels(t *testing.T) {
	for _, command := range []string{"/session", "/cost", "/tools", "/permissions"} {
		t.Run(command, func(t *testing.T) {
			m := newTUI(t.Context(), nil, SessionInfo{}, false)
			m.styles = palette{command: tint("35")}
			m.resize(24, 60)
			var copied string
			m.copyText = func(_ context.Context, text string) error {
				copied = text
				return nil
			}
			submitModelTest(m, command)
			if m.inspection == "" {
				t.Fatal("panneau vide")
			}
			if len(m.rows) != m.viewport.TotalLineCount() {
				t.Fatalf("%d repères pour %d lignes", len(m.rows), m.viewport.TotalLineCount())
			}
			dragCopy(t, m, image.Pt(0, 0), image.Pt(23, len(m.rows)-1))
			if copied != m.inspection {
				t.Fatalf("copie %q, attendu %q", copied, m.inspection)
			}
		})
	}
}
