package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/acp"
	"github.com/necsus/maki/internal/agent"
)

func finishACPTurn(t *testing.T, m *tui) {
	t.Helper()
	for m.acpTurn != nil {
		m.Update(m.acpTurn.next())
	}
}

func startFakeSubprocessACP(t *testing.T, scenario string) func(context.Context, string) (acpSession, error) {
	t.Helper()
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	return func(ctx context.Context, cwd string) (acpSession, error) {
		return acp.Start(ctx, acp.Config{
			Command:        os.Args[0],
			Args:           []string{"-test.run=TestUIACPHelperProcess", "--", scenario},
			CWD:            cwd,
			SettingsPath:   settingsPath,
			Env:            append(os.Environ(), "GO_WANT_UI_ACP_HELPER=1"),
			StartupTimeout: 5 * time.Second,
		})
	}
}

type mockACPSession struct {
	info     acp.SessionInfo
	mu       sync.Mutex
	prompts  []string
	closed   atomic.Bool
	promptFn func(context.Context, string, func(acp.Event)) (acp.TurnResult, error)
}

func (s *mockACPSession) Info() acp.SessionInfo { return s.info }
func (s *mockACPSession) Prompt(ctx context.Context, text string, emit func(acp.Event)) (acp.TurnResult, error) {
	s.mu.Lock()
	s.prompts = append(s.prompts, text)
	fn := s.promptFn
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, text, emit)
	}
	return acp.TurnResult{StopReason: "end_turn"}, nil
}
func (s *mockACPSession) Close() error {
	s.closed.Store(true)
	return nil
}

func TestHarnessBrowseCancelAndConfirmationGuards(t *testing.T) {
	backend := &modelBackend{models: []string{"maki-model"}}
	m := newTUI(t.Context(), agent.NewFromCatalog(backend, "maki-model"), SessionInfo{Provider: "ollama", Model: "maki-model"}, false)
	starts := 0
	m.startAntigravity = func(context.Context, string) (acpSession, error) {
		starts++
		return nil, errors.New("should not start")
	}

	finishModelTurn(t, m, "Question Maki")
	beforeConv := m.conversation

	// Opening /harness highlights Maki as current.
	submitModelTest(m, "/harness")
	if m.harnessUI == nil || m.harnessUI.step != harnessSelect || m.harnessUI.cursor != 0 {
		t.Fatalf("unexpected harness picker state: %+v", m.harnessUI)
	}
	if !strings.Contains(m.View(), "Maki (current)") {
		t.Fatalf("current harness not marked: %s", m.View())
	}

	// Highlighting Antigravity and cancelling launches no process and changes nothing.
	key(m, tea.KeyDown)
	if m.harnessUI.cursor != 1 || starts != 0 {
		t.Fatalf("cursor or starts unexpected: %+v / %d", m.harnessUI, starts)
	}
	key(m, tea.KeyEsc)
	if m.harnessUI != nil || m.harness != harnessMaki || starts != 0 || m.conversation != beforeConv {
		t.Fatalf("cancel altered state: ui=%v harness=%v starts=%d", m.harnessUI, m.harness, starts)
	}

	// Pasted keys are ignored in picker and confirmation.
	submitModelTest(m, "/harness")
	m.Update(tea.KeyMsg{Type: tea.KeyDown, Paste: true})
	if m.harnessUI.cursor != 0 {
		t.Fatal("paste moved cursor")
	}
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	if m.harnessUI.step != harnessConfirmActivate || starts != 0 {
		t.Fatalf("expected activation confirmation without starting process: %+v / %d", m.harnessUI, starts)
	}
	view := m.View()
	for _, want := range []string{m.dir, "agy acp --sandbox", ".agentignore", "Google AI Pro", "useG1Credits"} {
		if !strings.Contains(view, want) {
			t.Fatalf("activation confirmation missing %q:\n%s", want, view)
		}
	}

	// Small window blocks confirmation; Esc still cancels cleanly.
	m.resize(40, 6)
	key(m, tea.KeyCtrlY)
	if starts != 0 || m.harness != harnessMaki || !strings.Contains(m.View(), "Enlarge") {
		t.Fatalf("small window allowed activation: starts=%d harness=%v", starts, m.harness)
	}
	key(m, tea.KeyEsc)
	if m.harnessUI != nil || starts != 0 || m.harness != harnessMaki {
		t.Fatal("Esc failed to cancel confirmation")
	}
}

func TestHarnessSubprocessTwoTurnsIsolationMakiCommandsAndRestore(t *testing.T) {
	backend := &modelBackend{models: []string{"maki-model"}}
	m := newTUI(t.Context(), agent.NewFromCatalog(backend, "maki-model"), SessionInfo{Provider: "ollama", Model: "maki-model"}, false)
	m.startAntigravity = startFakeSubprocessACP(t, "full-flow")

	// Start with a Maki turn so we can verify full restoration and isolation.
	finishModelTurn(t, m, "Maki secret question")
	if len(backend.requests) != 1 {
		t.Fatalf("expected 1 Maki request, got %d", len(backend.requests))
	}

	// Activate Antigravity via /harness -> confirm.
	submitModelTest(m, "/harness")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	cmd := key(m, tea.KeyCtrlY)
	if cmd == nil || m.harnessUI == nil || m.harnessUI.step != harnessStarting {
		t.Fatalf("expected async startup: cmd=%v ui=%+v", cmd, m.harnessUI)
	}
	m.Update(cmd())

	if m.harness != harnessAntigravity || m.harnessUI != nil || m.acp == nil {
		t.Fatalf("Antigravity not active: harness=%v ui=%+v acp=%v", m.harness, m.harnessUI, m.acp)
	}
	t.Cleanup(m.closeAntigravity)

	// Header shows Antigravity near the editor; footer hides Maki counters.
	header := ansi.Strip(m.header())
	footer := ansi.Strip(m.footer())
	if !strings.Contains(header, "Antigravity") || strings.Contains(header, "maki-model") || strings.Contains(header, "YOLO") {
		t.Fatalf("unexpected Antigravity header: %q", header)
	}
	for _, forbidden := range []string{"↑", "↓", "◈", "Cache", "Context"} {
		if strings.Contains(footer, forbidden) {
			t.Fatalf("Maki counter %q leaked in Antigravity footer: %q", forbidden, footer)
		}
	}
	// Very low window keeps Antigravity visible in footer.
	m.resize(40, 3)
	if !strings.Contains(ansi.Strip(m.footer()), "Antigravity") {
		t.Fatalf("Antigravity missing from low-window footer: %q", m.footer())
	}
	m.resize(80, 24)

	// Command menu under Antigravity exposes only /harness and /quit.
	typeKeys(m, "/")
	if len(m.commands.matches) != 2 || !strings.Contains(m.commandMenuView(), "/harness") || !strings.Contains(m.commandMenuView(), "/quit") {
		t.Fatalf("unexpected Antigravity command menu: %s", m.commandMenuView())
	}
	key(m, tea.KeyEsc)
	m.editor.Reset()

	// Two ordinary turns go to the SAME Antigravity session, never Maki.
	submitModelTest(m, "Retiens le mot coquelicot")
	finishACPTurn(t, m)
	submitModelTest(m, "Quel mot ?")
	finishACPTurn(t, m)

	if len(backend.requests) != 1 {
		t.Fatalf("Antigravity messages leaked to Maki backend: %d requests", len(backend.requests))
	}
	log := transcript(m)
	if !strings.Contains(log, "Noté : coquelicot.") || !strings.Contains(log, "Le mot est coquelicot.") || !strings.Contains(log, "Check workspace") {
		t.Fatalf("Antigravity transcript missing expected turns or action:\n%s", log)
	}
	if strings.Contains(log, "Maki secret question") {
		t.Fatalf("Maki history leaked into Antigravity view:\n%s", log)
	}

	// Input recall under Antigravity is isolated from Maki.
	key(m, tea.KeyUp)
	if m.editor.Value() != "Quel mot ?" {
		t.Fatalf("expected latest Antigravity input, got %q", m.editor.Value())
	}
	key(m, tea.KeyUp)
	if m.editor.Value() != "Retiens le mot coquelicot" {
		t.Fatalf("expected first Antigravity input, got %q", m.editor.Value())
	}
	key(m, tea.KeyUp)
	if m.editor.Value() != "Retiens le mot coquelicot" {
		t.Fatalf("Maki input leaked into Antigravity recall: %q", m.editor.Value())
	}
	m.editor.Reset()

	// Maki-only commands explain how to return to Maki without modifying Maki or sending to CLI.
	for _, cmdText := range []string{"/provider", "/model", "/context", "/tools", "/tools enable grep", "/mode yolo", "/clear"} {
		submitModelTest(m, cmdText)
		if m.acpTurn != nil || m.selection != nil || m.mode == agent.ToolModeYOLO {
			t.Fatalf("%s triggered action under Antigravity", cmdText)
		}
		if !strings.Contains(m.inspection, "/harness") || !strings.Contains(m.inspection, "belongs to Maki") {
			t.Fatalf("%s did not explain how to return to Maki: %q", cmdText, m.inspection)
		}
		key(m, tea.KeyEsc)
	}

	// Return to Maki: confirmation announces fresh session consequence; Esc keeps Antigravity open.
	submitModelTest(m, "/harness")
	if m.harnessUI.cursor != 1 {
		t.Fatalf("Antigravity should be highlighted as current: %+v", m.harnessUI)
	}
	key(m, tea.KeyUp)
	key(m, tea.KeyEnter)
	if m.harnessUI.step != harnessConfirmLeave {
		t.Fatalf("expected leave confirmation: %+v", m.harnessUI)
	}
	leaveView := m.View()
	if !strings.Contains(leaveView, "new, empty session") || !strings.Contains(leaveView, "stops the Antigravity process") {
		t.Fatalf("leave confirmation missing session-loss warning:\n%s", leaveView)
	}
	key(m, tea.KeyEsc)
	if m.harness != harnessAntigravity || m.acp == nil {
		t.Fatal("cancelling leave should stay on Antigravity")
	}

	// Confirm return to Maki.
	submitModelTest(m, "/harness")
	key(m, tea.KeyUp)
	key(m, tea.KeyEnter)
	key(m, tea.KeyEnter)

	if m.harness != harnessMaki || m.acp != nil || m.harnessUI != nil {
		t.Fatalf("did not cleanly return to Maki: harness=%v acp=%v ui=%v", m.harness, m.acp, m.harnessUI)
	}
	if m.session.Provider != "ollama" || m.session.Model != "maki-model" || !strings.Contains(m.header(), "ollama · maki-model") {
		t.Fatalf("Maki provider/model not restored: %+v / %q", m.session, m.header())
	}
	if !strings.Contains(transcript(m), "Maki secret question") || strings.Contains(transcript(m), "coquelicot") {
		t.Fatalf("Maki transcript not restored or polluted:\n%s", transcript(m))
	}

	// Neither /context nor input recall contains Antigravity messages.
	submitModelTest(m, "/context")
	if strings.Contains(m.inspection, "coquelicot") || !strings.Contains(m.inspection, "Maki secret question") {
		t.Fatalf("Maki /context polluted or missing history:\n%s", m.inspection)
	}
	key(m, tea.KeyEsc)
	key(m, tea.KeyUp)
	if m.editor.Value() != "Maki secret question" {
		t.Fatalf("Maki input recall polluted: %q", m.editor.Value())
	}
	m.editor.Reset()

	// Re-activating Antigravity opens a brand new empty session (forgets coquelicot).
	submitModelTest(m, "/harness")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	cmd = key(m, tea.KeyCtrlY)
	m.Update(cmd())
	if len(m.exchanges) != 0 {
		t.Fatalf("new Antigravity session should start empty, got %d exchanges", len(m.exchanges))
	}
	submitModelTest(m, "Quel mot ?")
	finishACPTurn(t, m)
	if strings.Contains(transcript(m), "coquelicot") {
		t.Fatalf("fresh Antigravity session retained previous session memory:\n%s", transcript(m))
	}
}

func TestHarnessPermissionRefusalAllowAndCancel(t *testing.T) {
	backend := &modelBackend{models: []string{"maki-model"}}
	m := newTUI(t.Context(), agent.NewFromCatalog(backend, "maki-model"), SessionInfo{Provider: "ollama", Model: "maki-model"}, false)
	m.startAntigravity = startFakeSubprocessACP(t, "perm-and-cancel")

	submitModelTest(m, "/harness")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	m.Update(key(m, tea.KeyCtrlY)())
	t.Cleanup(m.closeAntigravity)

	// 1. Permission request -> NEVER auto-approved -> user denies with Esc.
	submitModelTest(m, "ask-perm")
	for m.acpTurn != nil && m.acpConsent == nil {
		m.Update(m.acpTurn.next())
	}
	if m.acpConsent == nil {
		t.Fatal("expected ACP permission prompt")
	}
	view := m.View()
	if !strings.Contains(view, "Antigravity approval required") || !strings.Contains(view, "rm -rf demo") {
		t.Fatalf("permission panel incomplete:\n%s", view)
	}
	// Paste ignored; small window refuses Ctrl+Y.
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlY, Paste: true})
	if m.acpConsent == nil {
		t.Fatal("paste approved ACP permission")
	}
	m.resize(40, 6)
	key(m, tea.KeyCtrlY)
	if m.acpConsent == nil {
		t.Fatal("small window allowed ACP approval")
	}
	m.resize(80, 24)

	// Deny with Esc.
	key(m, tea.KeyEsc)
	if m.acpConsent != nil {
		t.Fatal("Esc did not dismiss ACP consent")
	}
	finishACPTurn(t, m)
	log := transcript(m)
	if !strings.Contains(log, "Denied:") || !strings.Contains(log, "ACTION_NOT_RUN") {
		t.Fatalf("refusal not visible or action ran:\n%s", log)
	}

	// 2. Interrupt an in-progress turn with Esc -> returns editor without announcing success.
	submitModelTest(m, "slow-turn")
	// Read first streamed chunk.
	m.Update(m.acpTurn.next())
	if !strings.Contains(transcript(m), "En cours") {
		t.Fatalf("expected streamed chunk before cancel:\n%s", transcript(m))
	}
	key(m, tea.KeyEsc)
	finishACPTurn(t, m)
	if !m.editor.Focused() || !strings.Contains(transcript(m), "Turn interrupted.") || strings.Contains(transcript(m), "TERMINE") {
		t.Fatalf("cancel state unexpected: focused=%v log=%q", m.editor.Focused(), transcript(m))
	}
}

func TestHarnessErrorsProtocolBreakLateEventsAndQuitCleanup(t *testing.T) {
	backend := &modelBackend{models: []string{"maki-model"}}
	m := newTUI(t.Context(), agent.NewFromCatalog(backend, "maki-model"), SessionInfo{Provider: "ollama", Model: "maki-model"}, false)
	finishModelTurn(t, m, "Maki turn")

	// 1. Indeterminate billing/policy error blocks activation and keeps Maki untouched.
	m.startAntigravity = func(context.Context, string) (acpSession, error) {
		return nil, fmt.Errorf("%w: Antigravity did not report an active plan tier; Google AI Pro cannot be verified", acp.ErrBlockedPolicy)
	}
	submitModelTest(m, "/harness")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	m.Update(key(m, tea.KeyCtrlY)())
	if m.harness != harnessMaki || m.harnessUI == nil || m.harnessUI.step != harnessError || !strings.Contains(m.View(), "Google AI Pro") {
		t.Fatalf("expected clean policy block on Maki: harness=%v ui=%+v view=%s", m.harness, m.harnessUI, m.View())
	}
	key(m, tea.KeyEsc)

	// 2. Cancel during startup closes a late-arriving session immediately.
	lateSession := &mockACPSession{info: acp.SessionInfo{SessionID: "late", TierID: acp.RequiredTierID, TierName: "Google AI Pro"}}
	m.startAntigravity = func(context.Context, string) (acpSession, error) {
		return lateSession, nil
	}
	submitModelTest(m, "/harness")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	startCmd := key(m, tea.KeyCtrlY)
	key(m, tea.KeyEsc) // Cancel before startCmd delivers its result!
	m.Update(startCmd())
	if m.harness != harnessMaki || m.acp != nil || !lateSession.closed.Load() {
		t.Fatalf("late startup session was not closed: harness=%v acp=%v closed=%v", m.harness, m.acp, lateSession.closed.Load())
	}

	// 3. Mid-turn protocol break reports partial error without auto-reconnect or redirecting to Maki.
	brokenSession := &mockACPSession{
		info: acp.SessionInfo{SessionID: "s1", TierID: acp.RequiredTierID, TierName: "Google AI Pro"},
		promptFn: func(_ context.Context, _ string, emit func(acp.Event)) (acp.TurnResult, error) {
			emit(acp.Event{Text: "début de réponse"})
			return acp.TurnResult{}, acp.ErrProtocol
		},
	}
	m.startAntigravity = func(context.Context, string) (acpSession, error) { return brokenSession, nil }
	submitModelTest(m, "/harness")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	m.Update(key(m, tea.KeyCtrlY)())

	submitModelTest(m, "crash me")
	finishACPTurn(t, m)
	if m.acp != nil || !brokenSession.closed.Load() {
		t.Fatal("broken session should be closed and cleared")
	}
	if !strings.Contains(transcript(m), "Partial response: Antigravity connection interrupted.") {
		t.Fatalf("missing partial protocol error notice:\n%s", transcript(m))
	}
	// Sending again under Antigravity does NOT redirect to Maki or reconnect automatically.
	makiCallsBefore := len(backend.requests)
	submitModelTest(m, "after crash")
	if len(backend.requests) != makiCallsBefore || m.acp != nil || m.acpTurn != nil || !strings.Contains(transcript(m), "Antigravity is not connected") {
		t.Fatalf("post-crash send misbehaved: makiCalls=%d acp=%v log=%q", len(backend.requests), m.acp, transcript(m))
	}

	// 4. Late event (text + permission) after returning to Maki is ignored and cancels permission.
	m.returnToMaki()
	makiLogBefore := transcript(m)
	lateTurn := &acpTurn{ctx: t.Context(), session: brokenSession}
	latePerm, lateDecision := acp.NewPermissionRequest(&acp.PermissionRequest{
		Title:   "Late action",
		Options: []acp.PermissionOption{{OptionID: "a", Kind: "allow_once"}},
	})
	m.Update(acpEventMsg{turn: lateTurn, session: brokenSession, event: acp.Event{Text: "LATE_TEXT"}})
	m.Update(acpEventMsg{turn: lateTurn, session: brokenSession, event: acp.Event{Permission: latePerm}})
	select {
	case dec := <-lateDecision:
		if !dec.Cancelled {
			t.Fatalf("late permission should be cancelled, got %+v", dec)
		}
	default:
		t.Fatal("late permission did not receive cancelled response")
	}
	if m.acpConsent != nil || transcript(m) != makiLogBefore || strings.Contains(transcript(m), "LATE_TEXT") {
		t.Fatalf("late ACP event affected Maki state: consent=%v log=%q", m.acpConsent, transcript(m))
	}

	// 5. Quota error reports clean message without raw diagnostics.
	quotaSession := &mockACPSession{
		info: acp.SessionInfo{SessionID: "s-quota", TierID: acp.RequiredTierID, TierName: "Google AI Pro"},
		promptFn: func(context.Context, string, func(acp.Event)) (acp.TurnResult, error) {
			return acp.TurnResult{}, acp.ErrQuotaExceeded
		},
	}
	m.startAntigravity = func(context.Context, string) (acpSession, error) { return quotaSession, nil }
	submitModelTest(m, "/harness")
	key(m, tea.KeyDown)
	key(m, tea.KeyEnter)
	m.Update(key(m, tea.KeyCtrlY)())
	submitModelTest(m, "quota check")
	finishACPTurn(t, m)
	if !strings.Contains(transcript(m), "Antigravity quota reached.") {
		t.Fatalf("quota error notice missing:\n%s", transcript(m))
	}

	// 6. /quit under Antigravity closes the ACP session cleanly.
	if cmd := submitModelTest(m, "/quit"); cmd == nil || !quotaSession.closed.Load() {
		t.Fatalf("/quit did not close Antigravity session: cmd=%v closed=%v", cmd, quotaSession.closed.Load())
	}
}

func TestACPConsentRejectsAllowAlwaysOnlyOption(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Provider: "ollama", Model: "test"}, false)
	m.harness = harnessAntigravity
	m.exchanges = []*exchange{{question: "test"}}
	m.reflow()

	req := &acp.PermissionRequest{
		Title: "Dangerous action",
		Options: []acp.PermissionOption{
			{OptionID: "always-1", Name: "Always allow", Kind: "allow_always"},
			{OptionID: "deny-1", Name: "Deny", Kind: "reject_once"},
		},
	}
	m.acpConsent = &acpConsent{
		turn:    &acpTurn{ctx: t.Context()},
		request: req,
		cursor:  -1,
	}
	actions := m.acpConsentActions()
	if len(actions) != 1 || actions[0].label != "Deny" {
		t.Fatalf("expected only Deny when allow_once is absent, got %+v", actions)
	}
	view := m.View()
	if !strings.Contains(view, "No single-use approval option") || lipgloss.Height(view) != m.height {
		t.Fatalf("unexpected consent view:\n%s", view)
	}
	key(m, tea.KeyCtrlY)
	if m.acpConsent == nil {
		t.Fatal("Ctrl+Y should not approve allow_always")
	}
}

// TestUIACPHelperProcess provides a fake ACP subprocess for TUI integration tests.
func TestUIACPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_UI_ACP_HELPER") != "1" {
		return
	}
	scenario := ""
	for i, arg := range os.Args {
		if arg == "--" && i+1 < len(os.Args) {
			scenario = os.Args[i+1]
			break
		}
	}

	writeMsg := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Fprintln(os.Stdout, string(data))
	}

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	lines := make(chan string)
	go func() {
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		_ = scanner.Err()
		close(lines)
	}()

	remembered := ""
	permResp := make(chan string, 1)
	cancelCh := make(chan struct{}, 1)

	for line := range lines {
		var env struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			continue
		}
		if env.Method == "" && len(env.ID) > 0 {
			var res struct {
				Outcome struct {
					Outcome  string `json:"outcome"`
					OptionID string `json:"optionId"`
				} `json:"outcome"`
			}
			_ = json.Unmarshal(env.Result, &res)
			if res.Outcome.Outcome == "selected" {
				permResp <- res.Outcome.OptionID
			} else {
				permResp <- "CANCELLED"
			}
			continue
		}

		switch env.Method {
		case "initialize":
			writeMsg(map[string]any{
				"jsonrpc": "2.0",
				"id":      env.ID,
				"result": map[string]any{
					"protocolVersion":   1,
					"agentCapabilities": map[string]any{"sessionCapabilities": map[string]any{"close": map[string]any{}}},
					"agentInfo":         map[string]any{"name": "Fake Antigravity", "version": "1.6.4"},
				},
			})
		case "session/new":
			writeMsg(map[string]any{
				"jsonrpc": "2.0",
				"id":      env.ID,
				"result": map[string]any{
					"sessionId": "ui-sess-1",
					"modes":     map[string]any{"currentModeId": "default", "availableModes": []map[string]any{{"id": "default"}}},
					"_meta":     map[string]any{"antigravity": map[string]any{"tier": map[string]any{"id": acp.RequiredTierID, "name": "Google AI Pro"}}},
				},
			})
		case "session/cancel":
			select {
			case cancelCh <- struct{}{}:
			default:
			}
		case "session/close":
			writeMsg(map[string]any{"jsonrpc": "2.0", "id": env.ID, "result": map[string]any{}})
		case "session/prompt":
			var p struct {
				SessionID string `json:"sessionId"`
				Prompt    []struct {
					Text string `json:"text"`
				} `json:"prompt"`
			}
			_ = json.Unmarshal(env.Params, &p)
			promptText := ""
			if len(p.Prompt) > 0 {
				promptText = p.Prompt[0].Text
			}

			switch scenario {
			case "full-flow":
				if strings.Contains(promptText, "coquelicot") {
					remembered = "coquelicot"
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": p.SessionID,
							"update": map[string]any{
								"sessionUpdate": "tool_call",
								"toolCallId":    "tc-1",
								"title":         "Check workspace",
								"kind":          "read",
								"status":        "completed",
							},
						},
					})
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": p.SessionID,
							"update": map[string]any{
								"sessionUpdate": "agent_message_chunk",
								"content":       map[string]any{"type": "text", "text": "Noté : coquelicot."},
							},
						},
					})
				} else if remembered != "" {
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": p.SessionID,
							"update": map[string]any{
								"sessionUpdate": "agent_message_chunk",
								"content":       map[string]any{"type": "text", "text": "Le mot est " + remembered + "."},
							},
						},
					})
				} else {
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": p.SessionID,
							"update": map[string]any{
								"sessionUpdate": "agent_message_chunk",
								"content":       map[string]any{"type": "text", "text": "Aucun mot retenu."},
							},
						},
					})
				}
				writeMsg(map[string]any{"jsonrpc": "2.0", "id": env.ID, "result": map[string]any{"stopReason": "end_turn"}})

			case "perm-and-cancel":
				id, sid := env.ID, p.SessionID
				if promptText == "ask-perm" {
					go func() {
						writeMsg(map[string]any{
							"jsonrpc": "2.0",
							"id":      77,
							"method":  "session/request_permission",
							"params": map[string]any{
								"sessionId": sid,
								"toolCall": map[string]any{
									"toolCallId": "tc-rm",
									"title":      "Run command",
									"kind":       "execute",
									"rawInput":   map[string]any{"command": "rm -rf demo"},
								},
								"options": []map[string]any{
									{"optionId": "allow-1", "name": "Allow once", "kind": "allow_once"},
									{"optionId": "reject-1", "name": "Deny", "kind": "reject_once"},
								},
							},
						})
						choice := <-permResp
						reply := "ACTION_RAN"
						if choice != "allow-1" {
							reply = "ACTION_NOT_RUN"
						}
						writeMsg(map[string]any{
							"jsonrpc": "2.0",
							"method":  "session/update",
							"params": map[string]any{
								"sessionId": sid,
								"update": map[string]any{
									"sessionUpdate": "agent_message_chunk",
									"content":       map[string]any{"type": "text", "text": reply},
								},
							},
						})
						writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "end_turn"}})
					}()
				} else {
					go func() {
						writeMsg(map[string]any{
							"jsonrpc": "2.0",
							"method":  "session/update",
							"params": map[string]any{
								"sessionId": sid,
								"update": map[string]any{
									"sessionUpdate": "agent_message_chunk",
									"content":       map[string]any{"type": "text", "text": "En cours..."},
								},
							},
						})
						select {
						case <-cancelCh:
							writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "cancelled"}})
						case <-time.After(5 * time.Second):
							writeMsg(map[string]any{
								"jsonrpc": "2.0",
								"method":  "session/update",
								"params": map[string]any{
									"sessionId": sid,
									"update": map[string]any{
										"sessionUpdate": "agent_message_chunk",
										"content":       map[string]any{"type": "text", "text": "TERMINE"},
									},
								},
							})
							writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "end_turn"}})
						}
					}()
				}
			}
		}
	}
	os.Exit(0)
}
