package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/acp"
	"github.com/necsus/maki/internal/version"
)

type activeHarness int

const (
	harnessMaki activeHarness = iota
	harnessAntigravity
)

type acpSession interface {
	Info() acp.SessionInfo
	SetModel(ctx context.Context, modelID string) error
	Prompt(ctx context.Context, text string, emit func(acp.Event)) (acp.TurnResult, error)
	Close() error
}

type makiSnapshot struct {
	exchanges        []*exchange
	history          string
	historyRows      int
	inspection       string
	inspectedContext []contextBlock
	inspectedStats   *statsSnapshot
	input            inputHistory
}

type harnessStep int

const (
	harnessSelect harnessStep = iota
	harnessConfirmActivate
	harnessStarting
	harnessConfirmLeave
	harnessError
)

type harnessStartTask struct {
	cancel context.CancelFunc
}

type harnessPanel struct {
	step    harnessStep
	cursor  int
	task    *harnessStartTask
	problem string
}

type harnessStartMsg struct {
	task    *harnessStartTask
	session acpSession
	err     error
}

type harnessOption struct {
	harness     activeHarness
	name        string
	description string
}

var harnessOptions = [...]harnessOption{
	{harnessMaki, "Maki", "Maki’s own loop, tools, and /provider models"},
	{harnessAntigravity, "Antigravity", "Official agy acp CLI with Google AI Pro (isolated conversation)"},
}

func harnessIndex(h activeHarness) int {
	if h == harnessAntigravity {
		return 1
	}
	return 0
}

func defaultStartAntigravity(ctx context.Context, cwd string) (acpSession, error) {
	return acp.Start(ctx, acp.Config{
		Command:       "agy",
		Args:          []string{"acp", "--sandbox"},
		CWD:           cwd,
		ClientName:    "maki",
		ClientVersion: version.Tag,
	})
}

func (m *tui) openHarnessMenu() {
	m.harnessUI = &harnessPanel{
		step:   harnessSelect,
		cursor: harnessIndex(m.harness),
	}
}

func (m *tui) cancelHarnessStartup() {
	if m.harnessUI != nil && m.harnessUI.task != nil {
		m.harnessUI.task.cancel()
		m.harnessUI.task = nil
	}
}

func (m *tui) closeAntigravity() {
	m.cancelHarnessStartup()
	m.cancelACPModelSwitch()
	if m.acp != nil {
		session := m.acp
		m.acp = nil
		_ = session.Close()
	}
}

func (m *tui) beginAntigravityStart() tea.Cmd {
	startCtx, cancel := context.WithCancel(m.ctx)
	task := &harnessStartTask{cancel: cancel}
	m.harnessUI = &harnessPanel{
		step:   harnessStarting,
		cursor: harnessIndex(harnessAntigravity),
		task:   task,
	}
	starter := m.startAntigravity
	if starter == nil {
		starter = defaultStartAntigravity
	}
	cwd, _ := os.Getwd()
	return func() tea.Msg {
		session, err := starter(startCtx, cwd)
		return harnessStartMsg{task: task, session: session, err: err}
	}
}

func (m *tui) receiveHarnessStart(msg harnessStartMsg) tea.Cmd {
	if m.quitting || m.harnessUI == nil || m.harnessUI.step != harnessStarting || m.harnessUI.task != msg.task {
		if msg.session != nil {
			_ = msg.session.Close()
		}
		return nil
	}
	msg.task.cancel()
	m.harnessUI.task = nil
	if msg.err != nil {
		if msg.session != nil {
			_ = msg.session.Close()
		}
		m.harnessUI = &harnessPanel{
			step:    harnessError,
			cursor:  harnessIndex(m.harness),
			problem: formatACPError(msg.err),
		}
		return nil
	}
	m.activateAntigravity(msg.session)
	return nil
}

func (m *tui) activateAntigravity(session acpSession) {
	// Snapshot Maki's visible transcript and input history so both harnesses
	// remain strictly isolated in both directions.
	m.makiSaved = &makiSnapshot{
		exchanges:        m.exchanges,
		history:          m.history,
		historyRows:      m.historyRows,
		inspection:       m.inspection,
		inspectedContext: m.inspectedContext,
		inspectedStats:   m.inspectedStats,
		input:            m.input,
	}
	m.harness = harnessAntigravity
	m.acp = session
	m.harnessUI = nil
	m.acpModel = nil
	m.exchanges = nil
	m.history, m.historyRows = "", 0
	m.inspection, m.inspectedContext, m.inspectedStats = "", nil, nil
	m.input = inputHistory{}
	m.commands = commandMenu{}
	m.editor.Reset()
	m.editor.Focus()
	m.layout(false)
	m.reflow()
}

func (m *tui) returnToMaki() {
	m.closeAntigravity()
	m.acpConsent = nil
	m.acpModel = nil
	m.harnessUI = nil
	m.harness = harnessMaki
	if m.makiSaved != nil {
		m.exchanges = m.makiSaved.exchanges
		m.history = m.makiSaved.history
		m.historyRows = m.makiSaved.historyRows
		m.inspection = m.makiSaved.inspection
		m.inspectedContext = m.makiSaved.inspectedContext
		m.inspectedStats = m.makiSaved.inspectedStats
		m.input = m.makiSaved.input
		m.makiSaved = nil
	} else {
		m.exchanges = nil
		m.history, m.historyRows = "", 0
		m.inspection, m.inspectedContext, m.inspectedStats = "", nil, nil
		m.input = inputHistory{}
	}
	m.commands = commandMenu{}
	m.editor.Reset()
	m.editor.Focus()
	m.layout(false)
	m.reflow()
	if len(m.exchanges) > 0 && m.inspection == "" {
		m.viewport.GotoBottom()
	}
}

func (m *tui) harnessKey(key tea.KeyMsg) tea.Cmd {
	if key.Paste || m.harnessUI == nil {
		return nil
	}
	p := m.harnessUI
	switch p.step {
	case harnessSelect:
		switch key.Type {
		case tea.KeyEsc:
			m.harnessUI = nil
		case tea.KeyUp:
			p.cursor = max(0, p.cursor-1)
		case tea.KeyDown:
			p.cursor = min(len(harnessOptions)-1, p.cursor+1)
		case tea.KeyEnter:
			chosen := harnessOptions[p.cursor].harness
			if chosen == m.harness {
				m.harnessUI = nil
				return nil
			}
			if chosen == harnessAntigravity {
				p.step = harnessConfirmActivate
			} else {
				p.step = harnessConfirmLeave
			}
		}
	case harnessConfirmActivate:
		switch key.Type {
		case tea.KeyEsc:
			m.harnessUI = nil
		case tea.KeyEnter, tea.KeyCtrlY:
			if _, visible := m.harnessView(); !visible {
				return nil
			}
			return m.beginAntigravityStart()
		}
	case harnessStarting:
		if key.Type == tea.KeyEsc {
			m.cancelHarnessStartup()
			m.harnessUI = nil
		}
	case harnessConfirmLeave:
		switch key.Type {
		case tea.KeyEsc:
			m.harnessUI = nil
		case tea.KeyEnter, tea.KeyCtrlY:
			if _, visible := m.harnessView(); !visible {
				return nil
			}
			m.returnToMaki()
		}
	case harnessError:
		if key.Type == tea.KeyEsc || key.Type == tea.KeyEnter {
			m.harnessUI = nil
		}
	}
	return nil
}

func (m *tui) harnessView() (string, bool) {
	height := max(1, m.height-3)
	width := m.width - 2*m.inset()
	panel, hint := m.harnessPanelContent(width)
	if width >= lipgloss.Width(hint) && lipgloss.Height(panel) <= height && lipgloss.Width(panel) <= m.width {
		return panel, true
	}
	return lipgloss.NewStyle().Width(m.width).MaxHeight(height).Render("Enlarge the window or press Esc to cancel."), false
}

func (m *tui) harnessPanelContent(width int) (string, string) {
	p := m.styles
	indent := strings.Repeat(" ", m.inset())
	prefix := "\n" + indent
	writeWrapped := func(b *strings.Builder, text string, color tint) {
		wrapped := ansi.Hardwrap(ansi.Wordwrap(text, max(1, width), ""), max(1, width), true)
		for part := range strings.SplitSeq(wrapped, "\n") {
			b.WriteString(prefix)
			b.WriteString(color.paint(part))
		}
	}

	var b strings.Builder
	b.WriteString(indent)
	switch m.harnessUI.step {
	case harnessSelect:
		const hint = "↑↓ Choose   Enter Select   Esc Cancel"
		b.WriteString(p.salmon.paint("Harness"))
		b.WriteString(p.gray.paint("  ·  Current: "))
		if m.harness == harnessAntigravity {
			b.WriteString(p.green.paint("Antigravity"))
		} else {
			b.WriteString("Maki")
		}
		b.WriteByte('\n')
		for i, opt := range harnessOptions {
			label := opt.name
			if opt.harness == m.harness {
				label += " (current)"
			}
			line := "  " + label + " - " + opt.description
			color := tint("")
			if i == m.harnessUI.cursor {
				line = "❯ " + label + " - " + opt.description
				color = p.command
			}
			writeWrapped(&b, line, color)
		}
		b.WriteByte('\n')
		writeWrapped(&b, "Browsing or cancelling does not start any process or change your conversation.", p.gray)
		b.WriteByte('\n')
		b.WriteString(prefix)
		b.WriteString(p.gray.paint(hint))
		return b.String(), hint

	case harnessConfirmActivate:
		const hint = "Ctrl+Y / Enter Confirm   Esc Cancel"
		b.WriteString(p.salmon.paint("Activate Antigravity"))
		field := func(label, value string) {
			line := traceLine{label: fmt.Sprintf("%-14s", label), detail: value, color: p.gray}
			line.write(&b, prefix, max(1, width))
		}
		field("Working dir", m.dir)
		field("CLI command", "agy acp --sandbox (default review mode)")
		b.WriteByte('\n')
		writeWrapped(&b, "CLI access: Antigravity keeps its own agent loop, tools, model calls, and Google sign-in. Reads in the working directory do not follow .agentignore, and Antigravity hooks and MCP servers remain active. Maki never auto-approves ACP permission requests.", tint(""))
		writeWrapped(&b, "Plan & billing: Requires Google AI Pro (g1-pro-tier). Maki blocks local API key, GCP project, and useG1Credits settings; verify in Antigravity that AI credit overages stay disabled on your account.", p.gray)
		writeWrapped(&b, "Isolation: Conversations and input recall stay isolated from Maki. File edits in the working directory remain on disk when switching harness.", p.gray)
		b.WriteByte('\n')
		b.WriteString(prefix)
		b.WriteString(p.gray.paint(hint))
		return b.String(), hint

	case harnessStarting:
		const hint = "Esc Cancel   Ctrl+C Quit"
		b.WriteString(p.salmon.paint("Starting Antigravity…"))
		writeWrapped(&b, "Launching agy acp --sandbox and verifying Google AI Pro plan and default review mode.", p.gray)
		b.WriteByte('\n')
		b.WriteString(prefix)
		b.WriteString(p.gray.paint(hint))
		return b.String(), hint

	case harnessConfirmLeave:
		const hint = "Ctrl+Y / Enter Return to Maki   Esc Cancel"
		b.WriteString(p.salmon.paint("Return to Maki"))
		b.WriteByte('\n')
		writeWrapped(&b, "Returning to Maki stops the Antigravity process and ends this Antigravity session.", tint(""))
		writeWrapped(&b, "Activating Antigravity again later will open a new, empty session.", p.yellow)
		writeWrapped(&b, "Files modified in the working directory stay on disk. Your Maki conversation, provider, and model will be restored.", p.gray)
		b.WriteByte('\n')
		b.WriteString(prefix)
		b.WriteString(p.gray.paint(hint))
		return b.String(), hint

	default: // harnessError
		const hint = "Esc Close"
		b.WriteString(p.red.paint("Antigravity unavailable"))
		b.WriteByte('\n')
		writeWrapped(&b, terminalSafe(m.harnessUI.problem), tint(""))
		writeWrapped(&b, "You remain on Maki. No message was sent or redirected.", p.gray)
		b.WriteByte('\n')
		b.WriteString(prefix)
		b.WriteString(p.gray.paint(hint))
		return b.String(), hint
	}
}

func makiOnlyCommand(question string) (string, bool) {
	words := strings.Fields(question)
	if len(words) == 0 {
		return "", false
	}
	switch words[0] {
	case "/provider", "/context", "/stats", "/tools", "/permissions", "/yolo",
		"/clear", "/compact", "/cost", "/session", "/autocompact", "/update":
		return words[0], true
	default:
		return "", false
	}
}

func (m *tui) handleMakiOnlyUnderAntigravity(cmd string) {
	m.editor.Reset()
	m.layout(false)
	m.inspect(fmt.Sprintf(
		"Harness: Antigravity · Esc to return\n\n%s belongs to Maki and is not available under Antigravity.\nRun /harness and select Maki to return to your Maki session.\n\nNo Maki state was changed and nothing was sent to Antigravity.",
		cmd,
	))
}

func formatACPError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, acp.ErrCLINotFound):
		return "Antigravity CLI (agy) was not found. Install it and sign in with `agy login` before trying again."
	case errors.Is(err, acp.ErrAuthRequired):
		return "Antigravity requires sign-in. Run `agy login` in a terminal, then try again."
	case errors.Is(err, acp.ErrQuotaExceeded):
		return "Antigravity quota reached. Wait for quota reset before sending again."
	case errors.Is(err, acp.ErrBlockedPolicy):
		msg := strings.TrimPrefix(err.Error(), acp.ErrBlockedPolicy.Error()+": ")
		msg = strings.TrimSpace(terminalSafe(msg))
		if msg == "" {
			return "Antigravity plan or permission safeguards could not be verified."
		}
		return msg
	case errors.Is(err, acp.ErrProtocol):
		return "Antigravity connection interrupted. No automatic retry or reconnection."
	default:
		return "Antigravity could not complete the request. No automatic retry."
	}
}
