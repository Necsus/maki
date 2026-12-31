package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
)

func TestProfileOutsideTUI(t *testing.T) {
	for _, tc := range []struct{ provider, profile, want string }{
		{"openai", "default", "ChatGPT profile: default\n"},
		{"openai", "travail", "ChatGPT profile: travail\n"},
		{"openai", "pro\x1b[2J\nfil", "ChatGPT profile: pro[2J fil\n"},
		{"ollama", "default", ""},
		{"omlx", "default", ""},
	} {
		var out strings.Builder
		session := SessionInfo{Provider: tc.provider, Profile: tc.profile}
		if err := session.WriteProfile(&out); err != nil || out.String() != tc.want {
			t.Fatalf("%s : sortie %q, erreur %v", tc.provider, out.String(), err)
		}
	}
}

func TestDebugSessionInfo(t *testing.T) {
	for _, tc := range []struct{ provider, label string }{
		{"openai", "OpenAI"}, {"ollama", "Ollama"}, {"omlx", "oMLX"},
	} {
		session := SessionInfo{Provider: tc.provider, Model: "test\x1b[2J\n42", Profile: "default"}
		var out strings.Builder
		want := "\nVersion     dev\nProvider    " + tc.label + "\nModel       test[2J 42\n\n"
		if err := session.writeDebugInfo(&out, false); err != nil || out.String() != want {
			t.Fatalf("%s : sortie %q, erreur %v", tc.provider, out.String(), err)
		}
	}
}

func TestDebugSessionColors(t *testing.T) {
	const trueColor = 0 // termenv.TrueColor
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(trueColor)
	var out strings.Builder
	session := SessionInfo{Provider: "openai", Model: "test"}
	if err := session.writeDebugInfo(&out, true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\x1b[38;2;144;144;144mVersion\x1b[0m     \x1b[38;2;105;181;120mdev\x1b[0m",
		"\x1b[38;2;144;144;144mProvider\x1b[0m", "\x1b[38;2;144;144;144mModel\x1b[0m",
		"\x1b[38;2;105;181;120mOpenAI\x1b[0m", "\x1b[38;2;105;181;120mtest\x1b[0m",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("couleur absente %q : %q", want, out.String())
		}
	}
}

func TestWelcomeProviders(t *testing.T) {
	for _, tc := range []struct{ provider, label, profile string }{
		{"openai", "OpenAI", "default"},
		{"openai", "OpenAI", "travail"},
		{"ollama", "Ollama", "default"},
		{"omlx", "oMLX", "default"},
	} {
		session := SessionInfo{Provider: tc.provider, Model: "modele:42", Profile: tc.profile}
		m := newTUI(t.Context(), nil, session, false)
		got := transcript(m)
		for _, want := range []string{welcomeLogo, "Provider      " + tc.label, "Model         modele:42",
			"/provider     Choose a provider", "/model", "/context", "/clear", "/autocompact  Toggle automatic context compaction", "/quit         Exit Maki"} {
			if !strings.Contains(got, want) || strings.Contains(got, "\x1b") {
				t.Fatalf("accueil sans couleur, attendu %q : %q", want, got)
			}
		}
		for _, want := range []string{"Profile", tc.profile} {
			if strings.Contains(got, want) != (tc.provider == "openai") {
				t.Fatalf("option %q pour %s : %q", want, tc.provider, got)
			}
		}
	}
}

func TestWelcomeVersionPlacement(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama", Model: "test"}, false)
	m.updates.client.Current = "v0.9.0"
	m.updates.available.Tag = "v0.10.0"
	width := lipgloss.Width(welcomeLogo) + lipgloss.Width("  v0.9.0*")
	m.resize(width, 24)
	if got := m.welcome(); !strings.Contains(got, welcomeLogo+"  v0.9.0*\n\n") {
		t.Fatalf("version attendue à droite du logo : %q", got)
	}
	m.resize(width-1, 24)
	if got := m.welcome(); !strings.Contains(got, welcomeLogo+"\n\n Version       v0.9.0*") ||
		!strings.Contains(got, "\n Provider      Ollama") || !strings.Contains(got, "\n Model         test") {
		t.Fatalf("version attendue dans la colonne du fournisseur et du modèle : %q", got)
	}
	m.styles = palette{gray: "90", green: "32", salmon: "91"}
	want := m.styles.gray.paint(" Version       ") + m.styles.green.paint("v0.9.0") + m.styles.salmon.paint("*")
	if got := m.welcome(); !strings.Contains(got, want) {
		t.Fatalf("couleurs de la version sous le logo : %q", got)
	}
}

func TestWelcomeResize(t *testing.T) {
	session := SessionInfo{Provider: "openai", Model: strings.Repeat("a", 90) + "\x1b[2Jfin", Profile: "pro\nfil\t"}
	m := newTUI(t.Context(), nil, session, false)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("brouillon")})
	for _, size := range [][2]int{{24, 30}, {80, 10}, {80, 24}} {
		m.resize(size[0], size[1])
		view, log := m.View(), transcript(m)
		if lipgloss.Width(view) != size[0] || lipgloss.Height(view) != size[1] || m.editor.Value() != "brouillon" {
			t.Fatalf("dimensions ou saisie après redimensionnement : %q", view)
		}
		if strings.Contains(log, "\x1b") || !strings.Contains(log, "fin") || !strings.Contains(log, "pro fil") {
			t.Fatalf("identifiants mal affichés : %q", log)
		}
		if size == [2]int{80, 24} {
			if strings.Count(log, welcomeLogo) != 1 || !strings.HasPrefix(log, "\n"+welcomeLogo) || !m.viewport.AtTop() {
				t.Fatalf("logo non restauré : %q", view)
			}
		} else if !strings.HasPrefix(view, "Maki") || strings.Contains(log, "█") {
			t.Fatalf("accueil compact : %q", view)
		}
	}
}

func TestWelcomeMultilineDraft(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama", Model: "test"}, false)
	m.resize(60, 11)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	if !strings.HasPrefix(m.View(), "Maki") || m.editor.Value() != "\n" {
		t.Fatalf("logo incomplet ou saut de ligne perdu : %q", m.View())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if !strings.HasPrefix(m.View(), " ███") {
		t.Fatalf("logo non restauré : %q", m.View())
	}
}

func TestWelcomeConversation(t *testing.T) {
	a, p := contextAgent(t)
	m := newTUI(t.Context(), a, SessionInfo{Provider: "openai", Model: "test", Profile: "default"}, false)
	m.resize(60, 16)
	if m.Init() != nil || m.turn != nil || !m.editor.Focused() || len(p.inputs) != 0 {
		t.Fatal("le lancement doit laisser la saisie active sans génération")
	}
	send := func(q string) {
		m.editor.SetValue(q)
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	}
	for _, q := range []string{"question 1", "question 2"} {
		send(q)
		m.Update(m.turn.next())
		m.Update(nextTranscriptFragment(m))
		if !m.viewport.AtBottom() || !strings.Contains(m.View(), "Bon") {
			t.Fatalf("réponse hors écran : %q", m.View())
		}
	}
	if len(p.inputs) != 2 || len(p.inputs[0]) != 1 || p.inputs[0][0] != (agent.Message{Role: "user", Content: "question 1"}) {
		t.Fatalf("envoi inattendu : %#v", p.inputs)
	}
	send("/context")
	if strings.Contains(transcript(m), "Provider") || len(m.conversation.Messages) != 4 {
		t.Fatalf("accueil dans le contexte : %q", transcript(m))
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m.resize(64, 18)
	for range 3 {
		m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	}
	log := transcript(m)
	// Une ligne vide après l’accueil, puis la marge interne de la question.
	if !strings.Contains(log, "Exit Maki\n\n\n  ▌ question 1\n") {
		t.Fatalf("espacement après l’accueil : %q", log)
	}
	if !m.viewport.AtTop() || !strings.HasPrefix(log, "\n"+welcomeLogo) ||
		strings.Count(log, welcomeLogo) != 1 || strings.Count(log, "Provider") != 1 {
		t.Fatalf("accueil absent ou dupliqué après défilement : %q", log)
	}
	m.viewport.GotoBottom()
	send("/clear")
	fresh := newTUI(t.Context(), a, m.session, false)
	fresh.resize(m.width, m.height)
	if got := transcript(m); !strings.Contains(got, welcomeLogo) || !strings.Contains(got, "Context cleared. Memory only") ||
		!m.editor.Focused() || m.editor.Value() != "" || len(p.inputs) != 2 {
		t.Fatalf("/clear ne revient pas à l’accueil sans requête : %q", got)
	}
}
