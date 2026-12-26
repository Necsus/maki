package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/acp"
)

const acpSetModelTimeout = 10 * time.Second

type acpModelTask struct {
	cancel  context.CancelFunc
	session acpSession
	model   acp.ModelOption
}

type acpModelPanel struct {
	models       []acp.ModelOption
	currentID    string
	cursor       int
	task         *acpModelTask
	problem      string
	disconnected bool
}

type acpModelResultMsg struct {
	task    *acpModelTask
	session acpSession
	err     error
}

func antigravityModelLabel(info acp.SessionInfo) string {
	if name := strings.TrimSpace(info.ModelName); name != "" {
		return statusText(name)
	}
	return statusText(strings.TrimSpace(info.ModelID))
}

func (m *tui) cancelACPModelSwitch() {
	if m.acpModel != nil && m.acpModel.task != nil {
		m.acpModel.task.cancel()
		m.acpModel.task = nil
	}
}

func (m *tui) openACPModelMenu() {
	if m.harness != harnessAntigravity || m.acpTurn != nil || m.acpConsent != nil {
		return
	}
	if m.acp == nil {
		m.addLocalNotice("Antigravity is not connected. Run /harness to restart Antigravity or return to Maki.")
		return
	}
	info := m.acp.Info()
	cursor := 0
	for i, opt := range info.AvailableModels {
		if opt.ID == info.ModelID {
			cursor = i
			break
		}
	}
	m.acpModel = &acpModelPanel{
		models:    info.AvailableModels,
		currentID: info.ModelID,
		cursor:    cursor,
	}
}

func (m *tui) beginACPModelSwitch(chosen acp.ModelOption) tea.Cmd {
	if m.acp == nil || m.acpModel == nil {
		return nil
	}
	switchCtx, cancel := context.WithTimeout(m.ctx, acpSetModelTimeout)
	session := m.acp
	task := &acpModelTask{
		cancel:  cancel,
		session: session,
		model:   chosen,
	}
	m.acpModel.task = task
	m.acpModel.problem = ""
	return func() tea.Msg {
		err := session.SetModel(switchCtx, chosen.ID)
		return acpModelResultMsg{task: task, session: session, err: err}
	}
}

func (m *tui) receiveACPModelResult(msg acpModelResultMsg) tea.Cmd {
	// Ignore any late response after cancel, harness switch, or session replacement.
	if m.quitting || m.harness != harnessAntigravity || m.acp == nil || m.acp != msg.session || m.acpModel == nil || m.acpModel.task != msg.task {
		return nil
	}
	msg.task.cancel()
	m.acpModel.task = nil
	if msg.err != nil {
		m.acpModel.problem = formatACPModelError(msg.err)
		if errors.Is(msg.err, acp.ErrProtocol) {
			m.acpModel.disconnected = true
			m.closeAntigravity()
		} else if m.acp != nil {
			m.acpModel.currentID = m.acp.Info().ModelID
		}
		return nil
	}
	m.acpModel = nil
	m.reflow()
	return nil
}

func (m *tui) acpModelKey(key tea.KeyMsg) tea.Cmd {
	if key.Paste || m.acpModel == nil {
		return nil
	}
	p := m.acpModel
	if p.task != nil {
		if key.Type == tea.KeyEsc {
			m.cancelACPModelSwitch()
			m.acpModel = nil
		}
		return nil
	}
	if p.disconnected || len(p.models) == 0 {
		if key.Type == tea.KeyEsc || key.Type == tea.KeyEnter {
			m.acpModel = nil
		}
		return nil
	}
	switch key.Type {
	case tea.KeyEsc:
		m.acpModel = nil
	case tea.KeyUp:
		p.cursor = max(0, p.cursor-1)
	case tea.KeyDown:
		p.cursor = min(len(p.models)-1, p.cursor+1)
	case tea.KeyPgUp:
		p.cursor = max(0, p.cursor-5)
	case tea.KeyPgDown:
		p.cursor = min(len(p.models)-1, p.cursor+5)
	case tea.KeyEnter:
		chosen := p.models[p.cursor]
		if chosen.ID == p.currentID {
			m.acpModel = nil
			return nil
		}
		return m.beginACPModelSwitch(chosen)
	}
	return nil
}

func (m *tui) acpModelView() string {
	p := m.acpModel
	s := m.styles
	height := max(1, m.selectionHeight())
	clip := lipgloss.NewStyle().MaxWidth(m.width).Render

	if p.task != nil {
		label := statusText(p.task.model.Name)
		if label == "" {
			label = statusText(p.task.model.ID)
		}
		lines := []string{
			s.salmon.paint(clip("Switching Antigravity model…")),
			s.gray.paint(clip("Applying " + label + " on the active Antigravity session.")),
			s.gray.paint(clip("Esc Cancel   Ctrl+C Quit")),
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}

	if p.disconnected {
		lines := []string{
			s.red.paint(clip("Antigravity unavailable")),
			clip(terminalSafe(p.problem)),
			s.gray.paint(clip("Run /harness to restart Antigravity or return to Maki. No message was redirected.")),
			s.gray.paint(clip("Esc Close")),
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}

	if len(p.models) == 0 {
		lines := []string{
			s.salmon.paint(clip("Select a model · Antigravity")),
			clip("Antigravity did not report any selectable models for this session."),
			s.gray.paint(clip("Esc Close")),
		}
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}

	plan := "Google AI Pro"
	if m.acp != nil {
		if tier := strings.TrimSpace(m.acp.Info().TierName); tier != "" {
			plan = statusText(tier)
		}
	}
	header := []string{s.salmon.paint(clip("Select a model · Antigravity · " + plan))}
	if p.problem != "" {
		header = append(header, s.red.paint(clip("Error: "+terminalSafe(p.problem))))
	}
	hint := "↑↓ Navigate   Enter Select   Esc Cancel"
	if m.width < lipgloss.Width(hint) {
		hint = "↑↓ Enter Esc"
	}

	rows := max(1, height-len(header)-1)
	start := max(0, p.cursor-rows+1)
	var lines []string
	if height > 1 {
		lines = append(lines, header[:min(len(header), height-1)]...)
	}
	for i := start; i < min(len(p.models), start+rows) && len(lines) < height; i++ {
		opt := p.models[i]
		name := statusText(opt.Name)
		if name == "" {
			name = statusText(opt.ID)
		}
		if opt.ID == p.currentID {
			name += " (current)"
		}
		prefix := "  "
		if i == p.cursor {
			prefix = "❯ "
		}
		line := clip(prefix + name)
		if i == p.cursor {
			line = s.command.paint(line)
		}
		lines = append(lines, line)
	}
	if len(lines) < height {
		lines = append(lines, s.gray.paint(clip(hint)))
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func formatACPModelError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, acp.ErrAuthRequired):
		return "Antigravity requires sign-in. Run `agy login` in a terminal, then try again."
	case errors.Is(err, acp.ErrQuotaExceeded):
		return "Antigravity quota reached. Wait for quota reset before changing model."
	case errors.Is(err, acp.ErrProtocol):
		return "Antigravity connection interrupted. No automatic retry or reconnection."
	case errors.Is(err, context.DeadlineExceeded):
		return "Antigravity did not confirm the model change in time. Current model kept."
	default:
		return "Antigravity could not switch to that model. Current model kept."
	}
}
