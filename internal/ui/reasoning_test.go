package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
)

type reasoningTestBackend struct {
	models      []string
	efforts     map[string][]agent.ReasoningEffort
	checkOnPick bool
	checks      []string
	requests    []agent.Prompt
	chatErr     error
	toolLoop    bool
}

func (b *reasoningTestBackend) KnownReasoningEfforts(model string) ([]agent.ReasoningEffort, bool) {
	if b.checkOnPick {
		return nil, false
	}
	levels, ok := b.efforts[model]
	return slices.Clone(levels), ok
}

func (b *reasoningTestBackend) CheckModelOnPick() bool { return b.checkOnPick }

func (b *reasoningTestBackend) CheckModel(_ context.Context, model string) (agent.ModelCapabilities, error) {
	b.checks = append(b.checks, model)
	tools := agent.ToolsUnsupported
	if b.toolLoop {
		tools = agent.ToolsSupported
	}
	return agent.ModelCapabilities{
		Tools:            tools,
		ReasoningEfforts: slices.Clone(b.efforts[model]),
	}, nil
}

func (b *reasoningTestBackend) Chat(_ context.Context, _ string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	b.requests = append(b.requests, prompt)
	if b.chatErr != nil {
		return agent.Usage{}, b.chatErr
	}
	if b.toolLoop && len(b.requests) == 1 {
		return agent.Usage{}, &agent.ToolRequests{Calls: []agent.ToolCall{{CallID: "c1", Name: "ping", Arguments: `{}`}}}
	}
	_, err := io.WriteString(out, "ok")
	return agent.Usage{}, err
}

func (b *reasoningTestBackend) catalog() Catalog {
	return Catalog{
		List: func(context.Context) ([]string, error) { return slices.Clone(b.models), nil },
		Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(b, model) },
		Open: func(ctx context.Context, model string) (*agent.Agent, error) { return agent.New(ctx, b, model) },
	}
}

func TestReasoningCyclePreservesDraftAndCursor(t *testing.T) {
	b := &reasoningTestBackend{
		models: []string{"m1"},
		efforts: map[string][]agent.ReasoningEffort{
			"m1": {agent.ReasoningLow, agent.ReasoningMedium, agent.ReasoningHigh},
		},
	}
	a, err := agent.New(t.Context(), b, "m1")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "opencode", Model: "m1"}, false)
	m.resize(100, 24)
	m.editor.SetValue("brouillon")
	m.editor.SetCursor(4)

	wantHeaders := []string{
		"m1 · default",
		"m1 · low",
		"m1 · medium",
		"m1 · high",
		"m1 · default",
	}
	if !strings.Contains(m.header(), wantHeaders[0]) || strings.Contains(m.header(), "reasoning:") {
		t.Fatalf("initial header: %q", m.header())
	}
	for _, want := range wantHeaders[1:] {
		if cmd := key(m, tea.KeyShiftTab); cmd != nil {
			t.Fatal("cycling available levels must not start a command")
		}
		if !strings.Contains(m.header(), want) {
			t.Fatalf("header = %q, want %q", m.header(), want)
		}
		if m.editor.Value() != "brouillon" || m.editor.LineInfo().CharOffset != 4 {
			t.Fatalf("draft or cursor changed: %q @ %d", m.editor.Value(), m.editor.LineInfo().CharOffset)
		}
		if m.turn != nil || len(b.requests) != 0 || len(b.checks) != 1 {
			t.Fatalf("unexpected network activity: requests=%d checks=%d", len(b.requests), len(b.checks))
		}
	}

	// Narrow window keeps header within width.
	key(m, tea.KeyShiftTab)
	m.resize(24, 12)
	if len(m.header()) == 0 || strings.Contains(m.header(), "\n") {
		t.Fatalf("unexpected narrow header: %q", m.header())
	}
}

func TestReasoningPersistsAcrossTurnsAndClear(t *testing.T) {
	tool := agent.Tool{
		ToolDefinition: agent.ToolDefinition{Name: "ping", Description: "test", Parameters: map[string]agent.ToolParameter{}},
		Run:            func(context.Context, map[string]any, agent.ToolAuthorize) (string, error) { return "pong", nil },
	}
	opt := "ping"
	tools, err := agent.SelectTools([]agent.Tool{tool}, &opt)
	if err != nil {
		t.Fatal(err)
	}
	b := &reasoningTestBackend{
		models:   []string{"m1"},
		efforts:  map[string][]agent.ReasoningEffort{"m1": {agent.ReasoningLow, agent.ReasoningHigh}},
		toolLoop: true,
	}
	a, err := agent.New(t.Context(), b, "m1")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "opencode", Model: "m1", Tools: tools}, false)
	m.resize(100, 24)

	key(m, tea.KeyShiftTab) // low
	key(m, tea.KeyShiftTab) // high
	if !strings.Contains(m.header(), "m1 · high") {
		t.Fatalf("header = %q", m.header())
	}

	finishModelTurn(t, m, "Q1")
	if len(b.requests) != 2 || b.requests[0].Reasoning != agent.ReasoningHigh || b.requests[1].Reasoning != agent.ReasoningHigh {
		t.Fatalf("tool loop must keep reasoning high on all requests: %+v", b.requests)
	}
	if !strings.Contains(m.header(), "m1 · high") {
		t.Fatalf("reasoning lost after turn: %q", m.header())
	}

	// La requête de compactage conserve l’effort de raisonnement actif.
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	if len(b.requests) != 3 || b.requests[2].Reasoning != agent.ReasoningHigh {
		t.Fatalf("compact must preserve active reasoning: %+v", b.requests[2])
	}

	submitModelTest(m, "/clear")
	if !strings.Contains(m.header(), "m1 · high") {
		t.Fatalf("reasoning lost after /clear: %q", m.header())
	}
	b.toolLoop = false
	finishModelTurn(t, m, "Q2")
	if b.requests[3].Reasoning != agent.ReasoningHigh {
		t.Fatalf("post-clear request reasoning = %q", b.requests[3].Reasoning)
	}
}

func TestReasoningModelMenuCancelAndSwitch(t *testing.T) {
	b := &reasoningTestBackend{
		models: []string{"m1", "m2"},
		efforts: map[string][]agent.ReasoningEffort{
			"m1": {agent.ReasoningLow, agent.ReasoningHigh},
			"m2": {agent.ReasoningLow, agent.ReasoningMedium, agent.ReasoningHigh},
		},
	}
	a, err := agent.New(t.Context(), b, "m1")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "opencode", Model: "m1"}, false)
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
	m.resize(100, 24)

	key(m, tea.KeyShiftTab) // low
	if !strings.Contains(m.header(), "m1 · low") {
		t.Fatalf("header = %q", m.header())
	}

	// Open /model and cancel -> keep choice.
	finishSelection(t, m, submitModelTest(m, "/model"))
	key(m, tea.KeyEsc)
	if !strings.Contains(m.header(), "m1 · low") {
		t.Fatalf("choice lost after cancel: %q", m.header())
	}

	// Re-select same model -> keep choice.
	finishSelection(t, m, submitModelTest(m, "/model"))
	pickModel(t, m)
	if !strings.Contains(m.header(), "m1 · low") {
		t.Fatalf("choice lost after selecting same model: %q", m.header())
	}

	// Select another compatible model -> reset to default without extra network check.
	submitModelTest(m, "/model")
	key(m, tea.KeyDown)
	pickModel(t, m)
	if m.session.Model != "m2" || !strings.Contains(m.header(), "m2 · default") {
		t.Fatalf("expected reset to default on m2, got session=%+v header=%q", m.session, m.header())
	}
	if len(b.checks) != 1 {
		t.Fatalf("catalog-backed pick must not trigger CheckModel: %v", b.checks)
	}

	// Switch provider -> reset to default.
	key(m, tea.KeyShiftTab) // low
	if !strings.Contains(m.header(), "m2 · low") {
		t.Fatalf("header = %q", m.header())
	}
	submitModelTest(m, "/provider")
	focusProvider(t, m, "opencode-go")
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)
	if m.session.Provider != "opencode-go" || !strings.Contains(m.header(), "m1 · default") {
		t.Fatalf("expected reset on provider switch: session=%+v header=%q", m.session, m.header())
	}
}

func TestReasoningUnavailableNoticeAndUsableEditor(t *testing.T) {
	b := &reasoningTestBackend{
		models:  []string{"plain"},
		efforts: map[string][]agent.ReasoningEffort{"plain": nil},
	}
	a, err := agent.New(t.Context(), b, "plain")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "omlx", Model: "plain"}, false)
	m.resize(100, 24)

	if strings.Contains(m.header(), "default") {
		t.Fatalf("header should not show reasoning for unsupported model: %q", m.header())
	}
	cmd := key(m, tea.KeyShiftTab)
	if cmd == nil || !strings.Contains(m.footer(), "Reasoning effort unavailable") {
		t.Fatalf("expected unavailable notice in footer: %q", m.footer())
	}
	// Editor remains usable immediately.
	typeKeys(m, "hello")
	if m.editor.Value() != "hello" {
		t.Fatalf("editor unusable after notice: %q", m.editor.Value())
	}
	finishModelTurn(t, m, "hello")
	if len(b.requests) != 1 || b.requests[0].Reasoning != agent.ReasoningDefault {
		t.Fatalf("request must remain unmodified: %+v", b.requests)
	}

	// Notice expires cleanly.
	key(m, tea.KeyShiftTab)
	m.Update(statusNoticeExpired{now: time.Now().Add(statusNoticeDuration + time.Second)})
	if strings.Contains(m.footer(), "Reasoning effort unavailable") {
		t.Fatalf("notice did not expire: %q", m.footer())
	}
}

func TestReasoningCommandMenuTabPriorityAndRefusalNoRetry(t *testing.T) {
	b := &reasoningTestBackend{
		models:  []string{"m1"},
		efforts: map[string][]agent.ReasoningEffort{"m1": {agent.ReasoningLow, agent.ReasoningHigh}},
		chatErr: errors.New("unsupported reasoning value"),
	}
	a, err := agent.New(t.Context(), b, "m1")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "opencode", Model: "m1"}, false)
	m.resize(100, 24)

	// Inside slash menu, Shift+Tab does not cycle and Tab still completes.
	typeKeys(m, "/c")
	key(m, tea.KeyShiftTab)
	if !strings.Contains(m.header(), "m1 · default") {
		t.Fatalf("Shift+Tab cycled while command menu open: %q", m.header())
	}
	key(m, tea.KeyTab)
	if !strings.HasPrefix(m.editor.Value(), "/c") || m.editor.Value() == "/c" {
		t.Fatalf("Tab completion broken: %q", m.editor.Value())
	}

	// Refusal reports error without retrying another level.
	m.editor.Reset()
	key(m, tea.KeyShiftTab) // low
	finishModelTurn(t, m, "Q")
	if len(b.requests) != 1 || b.requests[0].Reasoning != agent.ReasoningLow {
		t.Fatalf("expected single request with low, got %+v", b.requests)
	}
	if !strings.Contains(transcript(m), "unsupported reasoning value") {
		t.Fatalf("error not reported in transcript: %q", transcript(m))
	}
}

func TestReasoningOllamaPickerLoadsLevelsOnSwitch(t *testing.T) {
	var shows []string
	client := &http.Client{Transport: openCodeSelectionTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/api/tags":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"models":[{"name":"plain"},{"name":"gemma4:e4b"}]}`))}, nil
		case "/api/show":
			var body struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			shows = append(shows, body.Model)
			if body.Model == "gemma4:e4b" {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"capabilities":["completion","tools","thinking"],"thinking":{"values":[false,true],"default":true}}`))}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"capabilities":["completion"]}`))}, nil
		default:
			t.Fatalf("unexpected request %s %s", req.Method, req.URL.Path)
			return nil, nil
		}
	})}
	p, err := provider.New("ollama", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "plain")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "plain"}, false)
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) {
		return Catalog{
			List: p.ListModels,
			Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(p, model) },
			Open: func(ctx context.Context, model string) (*agent.Agent, error) { return agent.New(ctx, p, model) },
		}, nil
	}
	m.resize(100, 24)

	// Switch from plain to gemma4:e4b via /model.
	finishSelection(t, m, submitModelTest(m, "/model"))
	key(m, tea.KeyDown)
	finishSelection(t, m, key(m, tea.KeyEnter))
	if m.selection != nil || m.session.Model != "gemma4:e4b" {
		t.Fatalf("switch failed: session=%+v selection=%+v", m.session, m.selection)
	}
	if !slices.Equal(shows, []string{"plain", "gemma4:e4b"}) {
		t.Fatalf("expected /api/show on pick, got %v", shows)
	}
	if !strings.Contains(m.header(), "gemma4:e4b · default") {
		t.Fatalf("expected reasoning indicator immediately after pick: %q", m.header())
	}
	key(m, tea.KeyShiftTab)
	if !strings.Contains(m.header(), "gemma4:e4b · off") {
		t.Fatalf("expected off: %q", m.header())
	}
	key(m, tea.KeyShiftTab)
	if !strings.Contains(m.header(), "gemma4:e4b · on") {
		t.Fatalf("expected on: %q", m.header())
	}
	key(m, tea.KeyShiftTab)
	if !strings.Contains(m.header(), "gemma4:e4b · default") {
		t.Fatalf("expected default: %q", m.header())
	}
}

func TestReasoningCycleSavesChoiceInState(t *testing.T) {
	path := temporaryChoicePath(t)
	b := &reasoningTestBackend{
		models:  []string{"m1"},
		efforts: map[string][]agent.ReasoningEffort{"m1": {agent.ReasoningLow, agent.ReasoningHigh}},
	}
	a, err := agent.New(t.Context(), b, "m1")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "m1"}, false)
	m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
	m.useChoiceFile()
	m.resize(100, 24)

	key(m, tea.KeyShiftTab) // low
	assertChoiceReasoning(t, path, "ollama", "m1", "low")
	key(m, tea.KeyShiftTab) // high
	assertChoiceReasoning(t, path, "ollama", "m1", "high")

	// Revalider le même modèle dans /model réécrit state.json sans perdre le niveau.
	finishSelection(t, m, submitModelTest(m, "/model"))
	pickModel(t, m)
	assertChoiceReasoning(t, path, "ollama", "m1", "high")

	key(m, tea.KeyShiftTab) // default: le champ reasoning disparaît
	assertChoice(t, path, "ollama", "m1")
	if len(b.requests) != 0 {
		t.Fatal("le cycle ne doit déclencher aucun envoi")
	}
}

func TestReasoningRestoredOnLaunchOnlyIfStillOffered(t *testing.T) {
	for _, tc := range []struct {
		name      string
		saved     agent.ReasoningEffort
		wantLabel string
	}{
		{"niveau encore proposé", agent.ReasoningHigh, "m1 · high"},
		{"niveau disparu du catalogue", agent.ReasoningMax, "m1 · default"},
		{"aucun niveau mémorisé", agent.ReasoningDefault, "m1 · default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := temporaryChoicePath(t)
			if err := (modelChoice{Provider: "ollama", Model: "m1", Reasoning: tc.saved}).save(path); err != nil {
				t.Fatal(err)
			}
			b := &reasoningTestBackend{
				models:  []string{"m1"},
				efforts: map[string][]agent.ReasoningEffort{"m1": {agent.ReasoningLow, agent.ReasoningHigh}},
			}
			m := newTUI(t.Context(), nil, SessionInfo{Profile: "default"}, false)
			m.actions.Connect = func(context.Context, string, string) (Catalog, error) { return b.catalog(), nil }
			m.actions.WithoutLogin = m.actions.Connect
			m.useChoiceFile()
			m.resize(100, 24)
			verify := finishSelection(t, m, m.Init())
			if verify != nil {
				finishSelection(t, m, verify)
			}
			if m.agent == nil || m.selection != nil || !strings.Contains(m.header(), tc.wantLabel) {
				t.Fatalf("reprise : agent=%v sélection=%+v en-tête=%q", m.agent, m.selection, m.header())
			}
			if len(b.requests) != 0 {
				t.Fatal("la reprise ne doit envoyer aucune question")
			}
		})
	}
}
