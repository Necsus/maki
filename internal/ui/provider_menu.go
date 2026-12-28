package ui

import (
	"context"
	"io"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/provider"
)

type ProviderActions struct {
	Connect        func(context.Context, string, string) (Catalog, error)
	ConnectCopilot func(context.Context, io.Writer) (Catalog, error)
	WithoutLogin   func(context.Context, string, string) (Catalog, error)
	KeyPolicy      func(string) provider.KeyPolicy
	CheckLocal     func(context.Context, string) bool
	OpenHelp       func(context.Context, string) error
	LogoutOpenAI   func(context.Context) error
	LogoutCopilot  func(context.Context) error
}

type openAIAccess int

const (
	openAIUnchecked openAIAccess = iota
	openAIVerified
	openAISignedOut
)

type localProbeResult struct {
	menu      *selection
	provider  string
	available bool
}

func (m *tui) probeLocalProviders() tea.Cmd {
	check, menu := m.actions.CheckLocal, m.selection
	if check == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	menu.stopProbes = cancel
	menu.available = make(map[string]bool)
	var cmds []tea.Cmd
	for _, name := range []string{"ollama", "omlx"} {
		cmds = append(cmds, func() tea.Msg {
			ok := ctx.Err() == nil && check(ctx, name)
			return localProbeResult{menu: menu, provider: name, available: ok && ctx.Err() == nil}
		})
	}
	return tea.Batch(cmds...)
}

func (s *selection) cancelProbes() {
	if s.stopProbes != nil {
		s.stopProbes()
	}
}

func (m *tui) providerAvailable(name string) bool {
	switch name {
	case "openai":
		return m.openAI == openAIVerified
	case "copilot":
		return m.copilotVerified
	default:
		return m.selection.available[name]
	}
}

func (m *tui) requiresLogin() bool {
	return m.session.Provider == "openai" && m.openAI == openAISignedOut ||
		m.session.Provider == "copilot" && m.copilotSignedOut
}

func (m *tui) showLoginNotice() {
	m.inspection = ""
	label := m.session.providerLabel()
	notice := m.styles.red.paint(label + " is signed out. Run /provider and select " + label + " to sign in again.")
	if len(m.exchanges) == 0 || m.current().notice != notice {
		m.exchanges = append(m.exchanges, &exchange{notice: notice})
	}
	m.reflow()
	m.viewport.GotoBottom()
}

func (m *tui) providerMenuKey(key tea.KeyType) tea.Cmd {
	s := m.selection
	name := providerChoices[s.cursor]
	switch s.step {
	case selectProvider:
		switch key {
		case tea.KeyEnter:
			return m.chooseProviderEntry(name)
		case tea.KeyF1:
			return m.showProviderHelp(name)
		case tea.KeyCtrlD:
			if m.canLogout(name) {
				s.step, s.logoutFocused = confirmLogout, false
			}
		default:
			s.move(key, len(providerChoices), m.selectionHeight())
		}
	case providerHelp, providerActionError:
		if key == tea.KeyEnter {
			m.backToProviderMenu()
		}
	}
	return nil
}

func (m *tui) showProviderHelp(name string) tea.Cmd {
	open := m.actions.OpenHelp
	url := providerHelpURL(name)
	if open == nil || url == "" {
		return nil
	}
	m.selection.step = providerHelp
	return m.startSelectionTask(func(ctx context.Context) selectionResult {
		return selectionResult{err: open(ctx, url)}
	})
}

func providerHelpURL(name string) string {
	switch name {
	case "ollama":
		return "https://docs.ollama.com/cli"
	case "omlx":
		return "https://github.com/jundot/omlx"
	default:
		return ""
	}
}

func (m *tui) canLogout(name string) bool {
	return name == "openai" && m.actions.LogoutOpenAI != nil ||
		name == "copilot" && m.actions.LogoutCopilot != nil
}

func (m *tui) logoutProvider() tea.Cmd {
	logout := m.actions.LogoutCopilot
	name := providerChoices[m.selection.cursor]
	if name == "openai" {
		logout = m.actions.LogoutOpenAI
		// A failed OpenAI logout can still have cleared the local token.
		m.openAI = openAISignedOut
		if m.session.Provider == "openai" {
			m.catalog = nil
		}
	}
	return m.startSelectionTask(func(ctx context.Context) selectionResult {
		return selectionResult{err: logout(ctx)}
	})
}

func (m *tui) finishProviderAction(err error) bool {
	s := m.selection
	if s.step != providerHelp && s.step != confirmLogout {
		return false
	}
	if err == nil {
		if s.step == confirmLogout && providerChoices[s.cursor] == "copilot" {
			m.copilotVerified, m.copilotSignedOut = false, true
			if m.session.Provider == "copilot" {
				m.catalog = nil
			}
		}
		m.backToProviderMenu()
	} else {
		if s.step == confirmLogout {
			s.step = providerActionError
		}
		s.problem = statusText(err.Error())
	}
	return true
}

func (m *tui) backToProviderMenu() {
	s := m.selection
	if s.task != nil {
		s.task.cancel()
		s.task = nil
	}
	s.step, s.problem, s.logoutFocused = selectProvider, "", false
}
