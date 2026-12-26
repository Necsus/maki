package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/acp"
)

type acpTickMsg struct{ turn *acpTurn }

type acpEventMsg struct {
	turn    *acpTurn
	session acpSession
	event   acp.Event
	done    bool
}

type acpTurn struct {
	ctx       context.Context
	cancel    context.CancelFunc
	session   acpSession
	events    chan acpEventMsg
	completed map[string]bool
	// Read only after events channel closes.
	result acp.TurnResult
	err    error
}

type acpConsent struct {
	turn    *acpTurn
	session acpSession
	request *acp.PermissionRequest
	cursor  int // -1 until an arrow key is used
}

func startACPTurn(ctx context.Context, session acpSession, question string) *acpTurn {
	ctx, cancel := context.WithCancel(ctx)
	t := &acpTurn{
		ctx:       ctx,
		cancel:    cancel,
		session:   session,
		events:    make(chan acpEventMsg, 16),
		completed: make(map[string]bool),
	}
	go func() {
		t.result, t.err = session.Prompt(ctx, question, func(ev acp.Event) {
			if ctx.Err() != nil {
				if ev.Permission != nil {
					ev.Permission.Respond(acp.PermissionDecision{Cancelled: true})
				}
				return
			}
			select {
			case t.events <- acpEventMsg{turn: t, session: session, event: ev}:
			case <-ctx.Done():
				if ev.Permission != nil {
					ev.Permission.Respond(acp.PermissionDecision{Cancelled: true})
				}
			}
		})
		close(t.events)
	}()
	return t
}

func (t *acpTurn) next() tea.Msg {
	if msg, ok := <-t.events; ok {
		return msg
	}
	return acpEventMsg{turn: t, session: t.session, done: true}
}

func (m *tui) startACPExchange(question string) tea.Cmd {
	if m.acp == nil {
		m.editor.Reset()
		m.layout(false)
		m.addLocalNotice("Antigravity is not connected. Run /harness to restart Antigravity or return to Maki.")
		return nil
	}
	wasInspecting := m.inspection != ""
	m.inspection = ""
	m.input.sent = append(m.input.sent, question)
	m.editor.Reset()
	m.editor.Blur()
	m.layout(false)
	m.exchanges = append(m.exchanges, &exchange{question: terminalSafe(question)})
	m.activity = activity{direction: 1}
	m.reflow()
	if wasInspecting || len(m.exchanges) == 1 {
		m.viewport.GotoBottom()
	}
	m.acpTurn = startACPTurn(m.ctx, m.acp, question)
	return tea.Batch(m.activityTick(), m.acpTurn.next)
}

func (m *tui) receiveACPEvent(msg acpEventMsg) tea.Cmd {
	// Ignore any late event after harness switch, cancellation, or session close.
	if m.harness != harnessAntigravity || m.acp == nil || m.acp != msg.session || m.acpTurn == nil || m.acpTurn != msg.turn {
		if msg.event.Permission != nil {
			msg.event.Permission.Respond(acp.PermissionDecision{Cancelled: true})
		}
		return nil
	}
	t := m.acpTurn
	x := m.current()
	if !msg.done {
		if t.ctx.Err() == nil {
			if msg.event.Permission != nil {
				m.acpConsent = &acpConsent{
					turn:    t,
					session: msg.session,
					request: msg.event.Permission,
					cursor:  -1,
				}
			} else if msg.event.Tool != nil {
				m.applyACPToolEvent(t, x, *msg.event.Tool)
			} else if msg.event.Text != "" {
				x.answer.WriteString(terminalSafe(msg.event.Text))
			}
			m.refresh()
		} else if msg.event.Permission != nil {
			msg.event.Permission.Respond(acp.PermissionDecision{Cancelled: true})
		}
		return t.next
	}
	return m.finishACPTurn(t, x)
}

func (m *tui) applyACPToolEvent(t *acpTurn, x *exchange, ev acp.ToolEvent) {
	switch ev.Status {
	case "completed", "failed":
		x.liveTool = nil
		if ev.ID == "" || !t.completed[ev.ID] {
			if ev.ID != "" {
				t.completed[ev.ID] = true
			}
			x.addTools(m.styles.acpToolTrace(ev))
		}
	default:
		x.liveTool = m.styles.acpProgressTrace(ev)
	}
}

func (m *tui) finishACPTurn(t *acpTurn, x *exchange) tea.Cmd {
	if m.acpConsent != nil && m.acpConsent.turn == t {
		m.acpConsent.request.Respond(acp.PermissionDecision{Cancelled: true})
		m.acpConsent = nil
	}
	x.liveTool = nil
	switch {
	case t.ctx.Err() != nil || t.result.StopReason == "cancelled":
		x.appendNotice(m.styles.gray.paint("Turn interrupted."))
	case t.err != nil:
		message := formatACPError(t.err)
		if x.answer.Len() > 0 {
			message = "Partial response: " + message
		}
		x.appendNotice(m.styles.red.paint(message))
		if errors.Is(t.err, acp.ErrProtocol) {
			// Drop the broken session without auto-reconnecting.
			m.closeAntigravity()
		}
	case t.result.StopReason == "refusal":
		x.appendNotice(m.styles.gray.paint("Antigravity refused to continue."))
	case t.result.StopReason == "max_tokens" || t.result.StopReason == "max_turn_requests":
		x.appendNotice(m.styles.gray.paint("Antigravity stopped before completing the turn."))
	}
	t.cancel()
	m.acpTurn = nil
	if m.quitting {
		m.closeAntigravity()
		return tea.Quit
	}
	m.editor.Focus()
	m.refresh()
	return nil
}

func (p palette) acpToolTrace(ev acp.ToolEvent) []traceLine {
	title := acpToolTitle(ev)
	line := traceLine{label: "✓ " + title, color: p.green}
	if ev.Status == "failed" {
		line = traceLine{label: "× " + title, color: p.red}
	}
	if len(ev.Locations) > 0 {
		line.detail = "  " + safeToolOutput(strings.Join(ev.Locations, ", "))
	}
	lines := []traceLine{line}
	if ev.Output != "" {
		for part := range strings.SplitSeq(safeToolOutput(ev.Output), "\n") {
			lines = append(lines, traceLine{margin: "    ", detail: part, color: p.gray})
		}
	}
	if ev.Diff != "" {
		for part := range strings.SplitSeq(safeToolOutput(ev.Diff), "\n") {
			diffLine := traceLine{margin: "    ", detail: part}
			switch {
			case strings.HasPrefix(part, "- "):
				diffLine.background = p.removed
			case strings.HasPrefix(part, "+ "):
				diffLine.background = p.added
			}
			lines = append(lines, diffLine)
		}
	}
	return lines
}

func (p palette) acpProgressTrace(ev acp.ToolEvent) []traceLine {
	line := traceLine{label: "… " + acpToolTitle(ev), color: p.gray}
	if len(ev.Locations) > 0 {
		line.detail = "  " + safeToolOutput(strings.Join(ev.Locations, ", "))
	}
	return []traceLine{line}
}

func (p palette) acpDeniedTrace(req *acp.PermissionRequest) []traceLine {
	title := acpPermissionTitle(req)
	lines := []traceLine{{label: "– Denied: " + title, color: p.gray}}
	if req.Command != "" {
		lines = append(lines, traceReason("Command: "+formatCommandLabel(req.Command)))
	}
	lines = append(lines, traceReason("Permission denied by user."))
	return lines
}

func acpToolTitle(ev acp.ToolEvent) string {
	switch {
	case ev.Title != "":
		return safeToolOutput(ev.Title)
	case ev.Name != "":
		return safeToolOutput(ev.Name)
	case ev.Kind != "":
		return safeToolOutput(ev.Kind)
	default:
		return "Action"
	}
}

func acpPermissionTitle(req *acp.PermissionRequest) string {
	switch {
	case req.Title != "":
		return safeToolOutput(req.Title)
	case req.Name != "":
		return safeToolOutput(req.Name)
	case req.Kind != "":
		return safeToolOutput(req.Kind)
	default:
		return "Antigravity action"
	}
}

func findACPOption(options []acp.PermissionOption, kind string) (acp.PermissionOption, bool) {
	for _, opt := range options {
		if opt.Kind == kind && opt.OptionID != "" {
			return opt, true
		}
	}
	return acp.PermissionOption{}, false
}

func (m *tui) acpConsentActions() []consentAction {
	if m.acpConsent == nil {
		return nil
	}
	var actions []consentAction
	if _, ok := findACPOption(m.acpConsent.request.Options, "allow_once"); ok {
		actions = append(actions, consentAction{"Allow once", "Ctrl+Y", tea.KeyCtrlY})
	}
	actions = append(actions, consentAction{"Deny", "Esc", tea.KeyEsc})
	return actions
}

func (m *tui) acpConsentView() (string, bool) {
	height := max(1, m.height-3)
	width := m.width - 2*m.inset()
	const hint = "↑↓ Choose   Enter Confirm   Esc Deny"
	if width >= lipgloss.Width(hint) {
		panel := m.acpConsentPanel(width, hint)
		if lipgloss.Height(panel) <= height && lipgloss.Width(panel) <= m.width {
			return panel, true
		}
	}
	return lipgloss.NewStyle().Width(m.width).MaxHeight(height).Render("Enlarge the window or press Esc to deny."), false
}

func (m *tui) acpConsentPanel(width int, hint string) string {
	var b strings.Builder
	p := m.styles
	req := m.acpConsent.request
	indent := strings.Repeat(" ", m.inset())
	prefix := "\n" + indent
	b.WriteString(indent)
	b.WriteString(p.salmon.paint("Antigravity approval required"))
	if req.Kind != "" {
		b.WriteString(p.gray.paint("  ·  "))
		b.WriteString(safeToolOutput(req.Kind))
	}
	field := func(label, value string) {
		line := traceLine{label: fmt.Sprintf("%-14s", label), detail: value, color: p.gray}
		line.write(&b, prefix, width)
	}
	field("Action", acpPermissionTitle(req))
	if req.Name != "" && req.Name != req.Title {
		field("Tool", safeToolOutput(req.Name))
	}
	if req.Command != "" {
		field("Command", strconv.QuoteToASCII(safeToolOutput(req.Command)))
	}
	if len(req.Locations) > 0 {
		field("Target", safeToolOutput(strings.Join(req.Locations, ", ")))
	}
	field("Working dir", m.dir)
	if req.Diff != "" {
		b.WriteByte('\n')
		for part := range strings.SplitSeq(safeToolOutput(req.Diff), "\n") {
			line := traceLine{margin: "  ", detail: part}
			switch {
			case strings.HasPrefix(part, "- "):
				line.background = p.removed
			case strings.HasPrefix(part, "+ "):
				line.background = p.added
			}
			line.write(&b, prefix, width)
		}
	}
	b.WriteByte('\n')
	line := func(text string) {
		b.WriteString(prefix)
		b.WriteString(strings.ReplaceAll(ansi.Wrap(text, width, ""), "\n", prefix))
	}
	line("Antigravity runs outside Maki’s permission rules. Approving lets Antigravity execute this action directly.")
	if _, ok := findACPOption(req.Options, "allow_once"); !ok {
		line(p.yellow.paint("No single-use approval option was offered by Antigravity; only Deny is available."))
	}
	b.WriteByte('\n')
	for i, action := range m.acpConsentActions() {
		b.WriteString(prefix)
		row := fmt.Sprintf("%-24s  %s", action.label, action.shortcut)
		if i == m.acpConsent.cursor {
			b.WriteString(p.command.paint("❯ " + row))
		} else {
			b.WriteString("  ")
			b.WriteString(row)
		}
	}
	b.WriteString(prefix)
	b.WriteString(p.gray.paint(hint))
	return b.String()
}

func (m *tui) acpConsentKey(key tea.KeyMsg) {
	if key.Paste || m.acpConsent == nil {
		return
	}
	consent := m.acpConsent
	if consent.turn.ctx.Err() != nil {
		consent.request.Respond(acp.PermissionDecision{Cancelled: true})
		m.acpConsent = nil
		return
	}
	if key.Type != tea.KeyEsc {
		if _, visible := m.acpConsentView(); !visible {
			return
		}
	}
	actions := m.acpConsentActions()
	switch key.Type {
	case tea.KeyDown:
		consent.cursor = min(consent.cursor+1, len(actions)-1)
		return
	case tea.KeyUp:
		if consent.cursor < 0 {
			consent.cursor = len(actions) - 1
		} else {
			consent.cursor = max(0, consent.cursor-1)
		}
		return
	case tea.KeyEnter:
		if consent.cursor < 0 || consent.cursor >= len(actions) {
			return
		}
		key.Type = actions[consent.cursor].key
	}

	switch key.Type {
	case tea.KeyCtrlY:
		opt, ok := findACPOption(consent.request.Options, "allow_once")
		if !ok {
			return
		}
		consent.request.Respond(acp.PermissionDecision{OptionID: opt.OptionID})
	case tea.KeyEsc:
		if opt, ok := findACPOption(consent.request.Options, "reject_once"); ok {
			consent.request.Respond(acp.PermissionDecision{OptionID: opt.OptionID})
		} else {
			consent.request.Respond(acp.PermissionDecision{Cancelled: true})
		}
		if len(m.exchanges) > 0 {
			m.current().addTools(m.styles.acpDeniedTrace(consent.request))
			m.refresh()
		}
	default:
		return
	}
	m.acpConsent = nil
}
