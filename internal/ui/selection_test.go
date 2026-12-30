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

	"github.com/necsus/maki/internal/agent"
)

type modelBackend struct {
	models   []string
	lists    int
	checked  []string
	requests []modelRequest
	listErr  error
	checkErr error
}

type modelRequest struct {
	model        string
	instructions string
	input        []agent.Message
	readData     bool
}

func (b *modelBackend) CheckModel(_ context.Context, model string) (agent.ModelCapabilities, error) {
	b.checked = append(b.checked, model)
	return agent.ModelCapabilities{Tools: agent.ToolsUnsupported}, b.checkErr
}

func (b *modelBackend) Chat(_ context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	b.requests = append(b.requests, modelRequest{model, prompt.Instructions, slices.Clone(prompt.Messages), prompt.HasToolData()})
	_, err := io.WriteString(out, "R1")
	inputCount, outputCount := 42, 8
	return agent.Usage{Input: &inputCount, Output: &outputCount}, err
}

func (b *modelBackend) catalog() Catalog {
	return Catalog{
		List: func(context.Context) ([]string, error) {
			b.lists++
			return b.models, b.listErr
		},
		Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(b, model) },
		Open: func(ctx context.Context, model string) (*agent.Agent, error) {
			return agent.New(ctx, b, model)
		},
	}
}

func key(m *tui, typ tea.KeyType) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: typ})
	return cmd
}

func focusProvider(t *testing.T, m *tui, name string) {
	t.Helper()
	target := slices.Index(providerChoices, name)
	if m.selection == nil || m.selection.step != selectProvider || target < 0 {
		t.Fatalf("ligne %s inaccessible", name)
	}
	for i := 0; i < len(providerChoices) && m.selection.cursor != target; i++ {
		if m.selection.cursor < target {
			key(m, tea.KeyDown)
		} else {
			key(m, tea.KeyUp)
		}
	}
	if m.selection.cursor != target {
		t.Fatalf("ligne %s inaccessible", name)
	}
}

func typeKeys(m *tui, s string) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
	return cmd
}

func submitModelTest(m *tui, input string) tea.Cmd {
	m.editor.SetValue(input)
	return key(m, tea.KeyEnter)
}

func finishSelection(t *testing.T, m *tui, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected selection task")
	}
	_, next := m.Update(cmd())
	return next
}

func pickModel(t *testing.T, m *tui) {
	t.Helper()
	if cmd := key(m, tea.KeyEnter); cmd != nil || m.selection != nil || m.agent == nil {
		t.Fatal("validating a listed model should activate it without a task")
	}
}

func finishModelTurn(t *testing.T, m *tui, q string) {
	t.Helper()
	submitModelTest(m, q)
	if m.turn == nil {
		t.Fatal("expected generation")
	}
	for m.turn != nil {
		m.Update(m.turn.next())
	}
}

func TestStartupSelectors(t *testing.T) {
	for _, name := range []string{"", "omlx"} {
		t.Run("provider="+name, func(t *testing.T) {
			b := &modelBackend{models: []string{"test"}}
			var chosen []string
			m := newTUI(t.Context(), nil, SessionInfo{Provider: name, Profile: "default"}, false)
			m.actions.Connect = func(_ context.Context, provider, _ string) (Catalog, error) {
				chosen = append(chosen, provider)
				return b.catalog(), nil
			}
			cmd := m.Init()
			if name == "" {
				if cmd != nil || len(chosen) != 0 || !strings.Contains(m.View(), "Select a provider") {
					t.Fatal("contacts before provider selection")
				}
				focusProvider(t, m, "omlx")
				cmd = key(m, tea.KeyEnter)
			}
			finishSelection(t, m, cmd)
			pickModel(t, m)
			if !slices.Equal(chosen, []string{"omlx"}) || len(b.checked) != 0 || len(b.requests) != 0 ||
				!strings.Contains(m.header(), "omlx · test") || !strings.Contains(m.welcome(), "oMLX") {
				t.Fatalf("selection not applied: %+v, %v, %v", m.session, chosen, b.checked)
			}
		})
	}
}

func TestStartupEscapeAndInterrupt(t *testing.T) {
	for _, name := range []string{"", "openai"} {
		for _, quit := range []tea.KeyType{tea.KeyEsc, tea.KeyCtrlC} {
			m := newTUI(t.Context(), nil, SessionInfo{Provider: name}, false)
			m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
				t.Fatal("cancelled commands must not begin work")
				return Catalog{}, nil
			}
			cmd := m.Init()
			if name == "" {
				cmd = key(m, tea.KeyEnter)
			}
			exit := key(m, quit)
			m.Update(cmd())
			if name == "" && quit == tea.KeyEsc {
				if exit != nil || m.selection == nil || m.selection.step != selectProvider {
					t.Fatal("Escape should return to the first menu")
				}
				exit = key(m, tea.KeyEsc)
			}
			if exit == nil || !m.quitting || m.agent != nil {
				t.Fatal("startup cancellation did not exit")
			}
		}
	}
}

func TestModelSelectionKeepsConversation(t *testing.T) {
	for _, name := range providerChoices {
		t.Run(name, func(t *testing.T) {
			b := &modelBackend{models: []string{"first", strings.Repeat("long", 25) + "\x1b[2J second"}}
			m := selectionTestTUI(t, name, b)
			finishModelTurn(t, m, "Q1")
			before := m.conversation
			submitModelTest(m, "/stats")
			if !strings.Contains(m.inspection, "Current occupancy: 50 tokens") {
				t.Fatal(m.inspection)
			}
			key(m, tea.KeyEsc)
			finishSelection(t, m, submitModelTest(m, "/model"))
			if view := m.View(); !strings.Contains(view, "✓ Current") || !strings.Contains(view, "Q1") || !strings.Contains(view, "R1") || lipgloss.Height(view) != m.height {
				t.Fatal(view)
			}
			typeKeys(m, "NONE")
			if strings.Contains(m.View(), "No models available") || !strings.Contains(m.View(), "No matching models") || key(m, tea.KeyEnter) != nil {
				t.Fatal(m.View())
			}
			key(m, tea.KeyCtrlU)
			typeKeys(m, "SECOND")
			m.resize(19, 4)
			view := m.View()
			if len(m.selection.matches) != 1 || strings.ContainsRune(view, '\x1b') || lipgloss.Width(view) > m.width || lipgloss.Height(view) > m.height {
				t.Fatalf("small uncolored selector: %q, matches %v", view, m.selection.matches)
			}
			pickModel(t, m)
			if m.conversation != before || m.session.Model != b.models[1] || len(b.requests) != 1 || b.lists != 1 || len(b.checked) != 1 {
				t.Fatalf("selection altered conversation or generated: %+v", m.session)
			}
			m.resize(80, 24)
			assertHistoricalUsage(t, m)
			finishModelTurn(t, m, "Q2")
			assertModelRequest(t, b.requests[1], b.models[1], letters("Q1", "R1", "Q2"))
			if !strings.HasSuffix(m.footer(), "Context ≈50") {
				t.Fatal(m.footer())
			}
			if cmd := submitModelTest(m, "/model"); cmd != nil || b.lists != 1 {
				t.Fatal("active catalog should be reused")
			}
			if cmd := key(m, tea.KeyEnter); cmd != nil || m.selection != nil || len(b.checked) != 2 {
				t.Fatal("reselecting the active model should do nothing")
			}
		})
	}
}

func selectionTestTUI(t *testing.T, name string, b *modelBackend) *tui {
	t.Helper()
	a, err := agent.New(t.Context(), b, "first")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: name, Model: "first", Profile: "default"}, false)
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
	m.actions.WithoutLogin = m.actions.Connect
	return m
}

func letters(q1, r1, q2 string) []agent.Message {
	return []agent.Message{{Role: "user", Content: q1}, {Role: "assistant", Content: r1}, {Role: "user", Content: q2}}
}

func assertModelRequest(t *testing.T, req modelRequest, model string, input []agent.Message) {
	t.Helper()
	if req.model != model || req.instructions != agent.SystemInstructions || !slices.Equal(req.input, input) {
		t.Fatalf("request = %+v, want %q with stable instructions and %+v", req, model, input)
	}
}

func TestCatalogErrorWrapsOnResize(t *testing.T) {
	const problem = `joindre oMLX : Get "http://127.0.0.1:8000/v1/models": dial tcp 127.0.0.1:8000: connexion refusée`
	m := selectionTestTUI(t, "ollama", &modelBackend{listErr: errors.New(problem)})
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/provider")
	focusProvider(t, m, "omlx")
	finishSelection(t, m, key(m, tea.KeyEnter))

	for _, width := range []int{48, 120} {
		m.resize(width, 24)
		view := m.View()
		if !strings.Contains(strings.Join(strings.Fields(view), " "), "Error: "+problem) ||
			!strings.Contains(view, "Enter Retry   Esc Cancel") || !strings.Contains(view, "R1") ||
			lipgloss.Width(view) > width || lipgloss.Height(view) != m.height {
			t.Fatalf("catalog error at width %d:\n%s", width, view)
		}
	}
	m.resize(24, 4)
	if view := m.View(); !strings.Contains(view, "refusée") || !strings.Contains(view, "Enter Retry   Esc Cancel") ||
		lipgloss.Width(view) > m.width || lipgloss.Height(view) > m.height {
		t.Fatalf("short error panel:\n%s", view)
	}
}

func TestModelErrorOnFirstSendPreservesConversationAndCanRetry(t *testing.T) {
	b := &modelBackend{models: []string{"first", "second"}}
	m := selectionTestTUI(t, "ollama", b)
	finishModelTurn(t, m, "Q1")
	before := m.conversation
	finishSelection(t, m, submitModelTest(m, "/model"))
	key(m, tea.KeyDown)
	b.checkErr = errors.New("model unavailable")
	pickModel(t, m)
	if m.session.Model != "second" || len(b.checked) != 1 || len(b.requests) != 1 {
		t.Fatal("selection should not check the model or send a prompt")
	}
	finishModelTurn(t, m, "Q2")
	if m.conversation != before || !strings.Contains(m.View(), b.checkErr.Error()) || len(b.requests) != 1 {
		t.Fatal("failed verification sent or changed the conversation")
	}
	b.checkErr = nil
	finishModelTurn(t, m, "Q3")
	assertModelRequest(t, b.requests[1], "second", letters("Q1", "R1", "Q3"))
	if !slices.Equal(b.checked, []string{"first", "second", "second"}) {
		t.Fatal(b.checked)
	}
}

func TestEmptyCatalogCanBeRetried(t *testing.T) {
	b := &modelBackend{}
	m := selectionTestTUI(t, "ollama", b)
	cmd := submitModelTest(m, "/model")
	late := cmd()
	key(m, tea.KeyEsc)
	cmd = submitModelTest(m, "/model")
	m.Update(late)
	if !strings.Contains(m.View(), "Loading models") {
		t.Fatal(m.View())
	}
	finishSelection(t, m, cmd)
	if !strings.Contains(m.View(), "No models available") {
		t.Fatal(m.View())
	}
	b.models = []string{"first"}
	finishSelection(t, m, key(m, tea.KeyEnter))
	if !strings.Contains(m.View(), "✓ Current") || b.lists != 3 || len(b.requests) != 0 {
		t.Fatal(m.View())
	}
}

func TestReselectProviderRefreshesOnlyCatalog(t *testing.T) {
	b := &modelBackend{models: []string{"first"}}
	m := selectionTestTUI(t, "ollama", b)
	finishModelTurn(t, m, "Q1")
	before := m.conversation
	submitModelTest(m, "/provider")
	finishSelection(t, m, key(m, tea.KeyEnter))
	key(m, tea.KeyEnter)
	b.models = []string{"new arrival", "first"}
	submitModelTest(m, "/provider")
	finishSelection(t, m, key(m, tea.KeyEnter))
	if view := m.selectionView(); !strings.Contains(view, "❯ first  ✓ Current") || !strings.Contains(view, "new arrival") {
		t.Fatalf("refreshed catalogue should highlight the active model: %q", view)
	}
	if cmd := key(m, tea.KeyEnter); cmd != nil || m.session.Model != "first" || m.selection != nil || m.conversation != before || len(b.checked) != 1 || b.lists != 2 {
		t.Fatalf("refresh changed the session: %+v, %v, %d", m.session, b.checked, b.lists)
	}
	if cmd := submitModelTest(m, "/model"); cmd != nil || !strings.Contains(m.View(), "new arrival") || b.lists != 2 {
		t.Fatal(m.View())
	}
}

func TestProviderChangeIsTransactional(t *testing.T) {
	for _, outcome := range []string{"success", "cancelled", "late", "failure", "timeout", "empty"} {
		t.Run(outcome, func(t *testing.T) {
			current := &modelBackend{models: []string{"first"}}
			const firstModel, selectedModel = "z-default", "first"
			next := &modelBackend{models: []string{firstModel, selectedModel}}
			switch outcome {
			case "failure":
				next.listErr = errors.New("catalogue unavailable")
			case "timeout":
				next.listErr = context.DeadlineExceeded
			case "empty":
				next.models = nil
			}
			path := temporaryChoicePath(t)
			if err := (modelChoice{Provider: "omlx", Model: "previous"}).save(path); err != nil {
				t.Fatal(err)
			}
			m := selectionTestTUI(t, "ollama", current)
			m.useChoiceFile()
			m.actions.Connect = func(_ context.Context, name, _ string) (Catalog, error) {
				if name != "openai" {
					t.Fatalf("unexpected provider: %q", name)
				}
				return next.catalog(), nil
			}
			finishModelTurn(t, m, "Q1")
			before := m.conversation
			if cmd := submitModelTest(m, "/provider"); cmd != nil || next.lists != 0 {
				t.Fatal("catalogue before provider selection")
			}
			key(m, tea.KeyUp)
			load := key(m, tea.KeyEnter)
			if outcome == "late" {
				result := load()
				key(m, tea.KeyEsc)
				m.Update(result)
			} else {
				finishSelection(t, m, load)
			}
			if len(next.checked) != 0 || before != m.conversation || m.session.Provider != "ollama" {
				t.Fatal("catalogue loading activated the selection")
			}
			assertChoice(t, path, "omlx", "previous")
			switch outcome {
			case "late":
			case "timeout", "failure", "empty":
				want := "No models available"
				if next.listErr != nil {
					want = next.listErr.Error()
				}
				if !strings.Contains(m.View(), want) {
					t.Fatal(m.View())
				}
				key(m, tea.KeyEsc)
			default:
				if view := m.selectionView(); !strings.Contains(view, "❯ "+firstModel) || strings.Contains(view, "✓ Current") {
					t.Fatalf("new provider should highlight its first model: %q", view)
				}
				key(m, tea.KeyDown)
				if outcome == "cancelled" {
					key(m, tea.KeyEsc)
				} else {
					pickModel(t, m)
				}
			}
			if outcome == "success" {
				assertSuccessfulProviderChange(t, m, before, next, selectedModel)
				assertChoice(t, path, "openai", selectedModel)
				return
			}
			assertChoice(t, path, "omlx", "previous")
			if before != m.conversation || m.session.Provider != "ollama" || m.selection != nil || len(next.requests) != 0 {
				t.Fatal("unsuccessful switch affected the active session")
			}
			finishModelTurn(t, m, "Q2")
			assertModelRequest(t, current.requests[1], "first", letters("Q1", "R1", "Q2"))
		})
	}
}

func assertHistoricalUsage(t *testing.T, m *tui) {
	t.Helper()
	if !strings.HasSuffix(m.footer(), "Context —") {
		t.Fatalf("ancienne estimation encore visible : %q", m.footer())
	}
	submitModelTest(m, "/context")
	for _, want := range []string{"user:\nQ1", "assistant:\nR1"} {
		if !strings.Contains(m.inspection, want) {
			t.Fatal(m.inspection)
		}
	}
	if strings.Contains(m.inspection, "Estimated") || strings.Contains(m.inspection, "Input:") {
		t.Fatalf("mesures encore dans /context : %s", m.inspection)
	}
	submitModelTest(m, "/stats")
	for _, want := range []string{"Input: 42   Output: 8", "Current occupancy: —"} {
		if !strings.Contains(m.inspection, want) {
			t.Fatal(m.inspection)
		}
	}
	key(m, tea.KeyEsc)
}

func assertSuccessfulProviderChange(t *testing.T, m *tui, before *agent.Conversation, next *modelBackend, model string) {
	t.Helper()
	if m.conversation != before || !strings.Contains(m.history, "Q1") || !strings.Contains(m.history, "Context retained") ||
		!strings.Contains(m.welcome(), "Profile") || len(next.requests) != 0 || len(next.checked) != 0 {
		t.Fatalf("successful switch: %+v / %q", m.conversation, m.history)
	}
	assertHistoricalUsage(t, m)
	finishModelTurn(t, m, "Q2")
	assertModelRequest(t, next.requests[0], model, letters("Q1", "R1", "Q2"))
	if cmd := submitModelTest(m, "/model"); cmd != nil || !strings.Contains(m.View(), "z-default") || next.lists != 1 {
		t.Fatal("/model should reuse the newly loaded catalog")
	}
	key(m, tea.KeyEsc)
	submitModelTest(m, "/clear")
	if len(m.conversation.Messages) != 0 || m.conversation.Usage.Input != nil || len(next.requests) != 1 {
		t.Fatal("/clear should reset the context and counters without generation")
	}
	finishModelTurn(t, m, "Q3")
	assertModelRequest(t, next.requests[1], model, []agent.Message{{Role: "user", Content: "Q3"}})
}
