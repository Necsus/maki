package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestProviderMenuProbesOnlyLocalProviders(t *testing.T) {
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	var checked []string
	m.actions.CheckLocal = func(_ context.Context, name string) bool {
		checked = append(checked, name)
		return name == "omlx"
	}
	cmd := submitModelTest(m, "/provider")
	if len(checked) != 0 {
		t.Fatal("probes should not block the UI thread")
	}
	batch := cmd().(tea.BatchMsg)
	if len(batch) != 2 || strings.Contains(m.selectionView(), "✓") {
		t.Fatal("only Ollama and oMLX should be probed")
	}
	for _, probe := range batch {
		m.Update(probe())
	}
	if !slices.Equal(checked, []string{"ollama", "omlx"}) {
		t.Fatalf("probes: %v", checked)
	}
	view := m.selectionView()
	if !strings.Contains(view, "oMLX ✓") || strings.Count(view, "✓") != 1 ||
		strings.Contains(view, "Local inference") || strings.Contains(view, "ChatGPT subscription") {
		t.Fatal(view)
	}
	m.styles.green = tint("32")
	if !strings.Contains(m.selectionView(), "oMLX \x1b[32m✓\x1b[0m") {
		t.Fatal("the check mark should be green when color is enabled")
	}
}

func TestLateProviderProbeDoesNotAffectReopenedMenu(t *testing.T) {
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	var first context.Context
	m.actions.CheckLocal = func(ctx context.Context, name string) bool {
		first = ctx
		return name == "ollama"
	}
	batch := submitModelTest(m, "/provider")().(tea.BatchMsg)
	late := batch[0]()
	key(m, tea.KeyEsc)
	submitModelTest(m, "/provider")
	m.Update(late)
	if first.Err() == nil || strings.Contains(m.selectionView(), "✓") {
		t.Fatal("closing a menu must cancel probes and ignore late results")
	}
}

func TestOpenAIAvailabilityRequiresExplicitAccess(t *testing.T) {
	m := selectionTestTUI(t, "ollama", &modelBackend{})
	remote := &modelBackend{models: []string{"remote model"}}
	var connections int
	m.actions.Connect = func(_ context.Context, name, _ string) (Catalog, error) {
		if name != "openai" {
			t.Fatalf("unexpected provider: %s", name)
		}
		connections++
		return remote.catalog(), nil
	}
	submitModelTest(m, "/provider")
	key(m, tea.KeyUp)
	if view := m.selectionView(); connections != 0 || strings.Contains(view, "OpenAI ✓") || !strings.Contains(view, "Enter Check access") {
		t.Fatalf("expected an access hint without contacting OpenAI: %q", view)
	}
	cmd := key(m, tea.KeyEnter)
	if cmd == nil || m.selection.step != selectModel || !strings.Contains(m.selectionView(), "Loading models") {
		t.Fatal("selecting OpenAI should start loading models without an intermediate prompt")
	}
	key(m, tea.KeyEsc)
	m.Update(cmd())
	if m.selection != nil || connections != 0 {
		t.Fatal("cancelling startup of a connection should not contact OpenAI")
	}
	submitModelTest(m, "/provider")
	key(m, tea.KeyUp)
	finishSelection(t, m, key(m, tea.KeyEnter))
	key(m, tea.KeyEsc) // Do not change the active provider.
	submitModelTest(m, "/provider")
	key(m, tea.KeyUp)
	if view := m.selectionView(); connections != 1 || !strings.Contains(view, "OpenAI ✓") || !strings.Contains(view, "Enter Select") || m.session.Provider != "ollama" || len(remote.requests) != 0 {
		t.Fatalf("expected verified access without a provider change or generation: %q", view)
	}
	finishSelection(t, m, key(m, tea.KeyEnter))
	if view := m.selectionView(); m.selection.step != selectModel || !strings.Contains(view, "❯ remote model") || strings.Contains(view, "Profile:") {
		t.Fatalf("verified OpenAI should open the model catalogue directly: %q", view)
	}
}

func TestProviderMenuHelpOpensOfficialDocsOnDemand(t *testing.T) {
	for _, tc := range []struct{ provider, url string }{
		{"ollama", "https://docs.ollama.com/cli"},
		{"omlx", "https://github.com/jundot/omlx"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			m := selectionTestTUI(t, tc.provider, &modelBackend{})
			var opened string
			m.actions.OpenHelp = func(_ context.Context, url string) error {
				opened = url
				return errors.New("test browser unavailable")
			}
			submitModelTest(m, "/provider")
			if opened != "" {
				t.Fatal("help should not open by itself")
			}
			finishSelection(t, m, key(m, tea.KeyF1))
			if opened != tc.url || !strings.Contains(m.selectionView(), tc.url) || !strings.Contains(m.selectionView(), "test browser unavailable") {
				t.Fatalf("help %q, fallback %q", opened, m.selectionView())
			}
			key(m, tea.KeyEsc)
			if m.selection.step != selectProvider || strings.Contains(m.selectionView(), tc.url) {
				t.Fatal("help should close back to the provider list")
			}
		})
	}
}

func TestLoginNoticeStaysInConversation(t *testing.T) {
	backend := &modelBackend{}
	m := selectionTestTUI(t, "openai", backend)
	m.styles.red, m.styles.question = tint("31"), tint("44")
	finishModelTurn(t, m, "Q1")
	before := m.conversation
	m.openAI = openAISignedOut
	submitModelTest(m, "/context")
	submitModelTest(m, "Q2")
	key(m, tea.KeyEnter)

	view := m.viewport.View()
	beforeReply, afterReply, ok := strings.Cut(view, "R1")
	if !ok || !strings.Contains(beforeReply, "Q1") || strings.Count(afterReply, "\x1b[31mOpenAI is signed out") != 1 ||
		!strings.Contains(afterReply, "/provider") || strings.Contains(afterReply, "\x1b[44m") {
		t.Fatalf("expected one red warning without a background below the conversation: %q", view)
	}
	if m.editor.Value() != "Q2" || m.turn != nil || len(backend.requests) != 1 || m.conversation != before {
		t.Fatal("blocked send changed the draft, requests or conversation")
	}
}

func TestChatGPTLogoutRequiresConfirmationAndPreservesContext(t *testing.T) {
	for _, outcome := range []struct {
		name string
		err  error
	}{
		{"success", nil},
		{"partial", errors.New("local access removed; remote revocation not confirmed")},
	} {
		t.Run(outcome.name, func(t *testing.T) {
			backend := &modelBackend{models: []string{"first"}}
			m := selectionTestTUI(t, "openai", backend)
			finishModelTurn(t, m, "Q1")
			before := m.conversation
			var logouts int
			m.actions.LogoutOpenAI = func(context.Context) error {
				logouts++
				return outcome.err
			}
			submitModelTest(m, "/provider")
			key(m, tea.KeyCtrlD)
			if view := m.selectionView(); !strings.Contains(view, "Profile: default") || !strings.Contains(view, "❯ Cancel") {
				t.Fatal(view)
			}
			key(m, tea.KeyEnter)
			if logouts != 0 || m.requiresLogin() || m.selection.step != selectProvider {
				t.Fatal("default cancellation should preserve access")
			}
			key(m, tea.KeyCtrlD)
			key(m, tea.KeyDown)
			m.resize(12, 2)
			if cmd := key(m, tea.KeyEnter); cmd != nil || logouts != 0 {
				t.Fatal("sign-out confirmation must be visible before accepting")
			}
			m.resize(80, 24)
			finishSelection(t, m, key(m, tea.KeyEnter))
			if outcome.err != nil {
				if !strings.Contains(m.selectionView(), outcome.err.Error()) {
					t.Fatal(m.selectionView())
				}
				key(m, tea.KeyEsc)
			}
			if logouts != 1 || strings.Contains(m.selectionView(), "✓") || m.conversation != before {
				t.Fatal("sign-out should clear the check mark but not the conversation")
			}
			key(m, tea.KeyEsc)
			submitModelTest(m, "Q2")
			if m.turn != nil || m.editor.Value() != "Q2" || m.session.Provider != "openai" || len(backend.requests) != 1 {
				t.Fatal("signed-out session should not send or discard the draft")
			}
			if view := m.viewport.View(); !strings.Contains(view, "R1") || !strings.Contains(view, "OpenAI is signed out") || strings.ContainsRune(view, '\x1b') {
				t.Fatalf("expected the conversation and a plain warning without color: %q", view)
			}
			submitModelTest(m, "/provider")
			finishSelection(t, m, key(m, tea.KeyEnter))
			if m.requiresLogin() || m.conversation != before || len(backend.requests) != 1 {
				t.Fatal("explicit reconnection should restore access without resetting context")
			}
		})
	}
}
