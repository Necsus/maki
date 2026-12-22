package ui

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

// Catalog exposes the two operations on a connected provider, not its transport.
type Catalog struct {
	List func(context.Context) ([]string, error)
	Open func(context.Context, string) (*agent.Agent, error)
}

type modelCatalog struct {
	Catalog
	models []string
}

type selectionStep int

const (
	selectProvider selectionStep = iota
	selectModel
	restoreModel
	providerHelp
	confirmLogout
	providerActionError
)

var providerChoices = []string{"openai", "ollama", "omlx"}

type selection struct {
	step          selectionStep
	provider      string
	catalog       *modelCatalog
	matches       []string
	filter        string
	cursor        int
	chosen        string
	logoutFocused bool
	problem       string
	task          *selectionTask
	stopProbes    context.CancelFunc
	available     map[string]bool
}

type selectionTask struct{ cancel context.CancelFunc }

type selectionResult struct {
	task    *selectionTask
	catalog *modelCatalog
	agent   *agent.Agent
	err     error
}

func (m *tui) preferredChoice() modelChoice {
	if m.agent != nil {
		return modelChoice{Provider: m.session.Provider, Model: m.session.Model}
	}
	return m.lastChoice
}

func (m *tui) chooseProvider() tea.Cmd {
	m.selection = &selection{step: selectProvider,
		cursor: max(0, slices.Index(providerChoices, m.preferredChoice().Provider))}
	return m.probeLocalProviders()
}

func (m *tui) chooseModel(provider string) tea.Cmd {
	m.selection = &selection{step: selectModel, provider: provider}
	if m.catalog != nil && provider == m.session.Provider {
		m.showModels(m.catalog)
		return nil
	}
	return m.loadCatalog()
}

func (m *tui) chooseProviderEntry(provider string) tea.Cmd {
	m.selection.cancelProbes()
	m.selection = &selection{step: selectModel, provider: provider}
	return m.loadCatalog()
}

func (m *tui) loadCatalog() tea.Cmd {
	connect, provider := m.actions.Connect, m.selection.provider
	if m.selection.step == restoreModel || provider == "copilot" {
		connect = m.actions.WithoutLogin
	}
	return m.startSelectionTask(func(ctx context.Context) selectionResult {
		catalog, err := connect(ctx, provider)
		if err != nil {
			return selectionResult{err: err}
		}
		models, err := catalog.List(ctx)
		return selectionResult{catalog: &modelCatalog{Catalog: catalog, models: models}, err: err}
	})
}

func (m *tui) verifyModel() tea.Cmd {
	s := m.selection
	open, model := s.catalog.Open, s.chosen
	return m.startSelectionTask(func(ctx context.Context) selectionResult {
		a, err := open(ctx, model)
		return selectionResult{agent: a, err: err}
	})
}

func (m *tui) startSelectionTask(work func(context.Context) selectionResult) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	task := &selectionTask{cancel: cancel}
	m.selection.task = task
	m.selection.problem = ""
	return func() tea.Msg {
		if err := ctx.Err(); err != nil {
			return selectionResult{task: task, err: err}
		}
		result := work(ctx)
		result.task = task
		if result.err == nil {
			result.err = ctx.Err()
		}
		return result
	}
}

func (m *tui) receiveSelection(result selectionResult) tea.Cmd {
	s := m.selection
	// A result from a menu that was closed or reopened cannot commit a change.
	if s == nil || s.task == nil || result.task != s.task || m.quitting {
		return nil
	}
	s.task.cancel()
	s.task = nil
	if m.finishProviderAction(result.err) {
		return nil
	}
	if s.provider == "openai" && (result.err != nil || result.catalog != nil) {
		if result.err == nil && len(result.catalog.models) != 0 {
			m.openAI = openAIVerified
		} else if m.openAI == openAIVerified {
			m.openAI = openAIUnchecked
		}
	}
	if result.err != nil {
		problem := statusText(result.err.Error())
		if s.step == restoreModel && s.catalog == nil {
			cmd := m.chooseProvider()
			if s.provider == "openai" {
				problem = "Accès OpenAI indisponible. Sélectionne OpenAI pour réessayer."
			}
			m.selection.problem = problem
			return cmd
		}
		s.step, s.problem = selectModel, problem
		return nil
	}
	if result.agent != nil {
		m.applySelection(result.agent)
		return nil
	}
	m.showModels(result.catalog)
	if s.step == restoreModel {
		if slices.Contains(result.catalog.models, m.lastChoice.Model) {
			s.chosen = m.lastChoice.Model
			return m.verifyModel()
		}
		s.step = selectModel
		s.problem = "Le modèle mémorisé n’est plus disponible."
	}
	return nil
}

func (m *tui) showModels(catalog *modelCatalog) {
	s := m.selection
	s.catalog = catalog
	s.filterModels()
	choice := m.preferredChoice()
	if s.provider == choice.Provider {
		s.cursor = max(0, slices.Index(s.matches, choice.Model))
	}
}

func (m *tui) applySelection(a *agent.Agent) {
	s := m.selection
	changedProvider := m.agent != nil && s.provider != m.session.Provider
	changedModel := s.chosen != m.session.Model
	resetAutoCompact := m.autoCompact != nil && (m.autoCompact != a || changedProvider || changedModel)
	if resetAutoCompact {
		m.autoCompact = nil
	}
	resetRead := m.agent != a && m.conversation.HasReadResult()
	if resetRead {
		m.conversation = initialContext(true)
	}
	if changedProvider || changedModel {
		m.conversation.Estimate = nil
		m.inspection = ""
	}
	m.agent = a
	m.catalog = s.catalog
	m.session.Provider, m.session.Model = s.provider, s.chosen
	m.model = statusText(m.session.Provider + " · " + m.session.Model)
	m.selection = nil
	if resetRead {
		m.addLocalNotice("Contexte réinitialisé : il contenait des données de lecture réservées au destinataire précédent.")
	} else if changedProvider {
		m.addLocalNotice("Fournisseur changé : " + m.session.providerLabel() + ". Contexte conservé.")
	} else {
		m.reflow()
	}
	if resetAutoCompact {
		m.addLocalNotice(autoCompactDeactivated + " Confirmez à nouveau avec /autocompact si nécessaire.")
	}
	if s.step != restoreModel && slices.Contains(providerChoices, s.provider) && m.saveChoice != nil && m.saveChoice(modelChoice{s.provider, s.chosen}) != nil {
		m.addLocalNotice("Le choix du fournisseur et du modèle n’a pas été mémorisé.")
	}
}

func (m *tui) leaveSelection() tea.Cmd {
	s := m.selection
	s.cancelProbes()
	if s.task != nil {
		s.task.cancel()
	}
	m.selection = nil
	if m.agent != nil {
		return nil
	}
	if s.step != selectProvider && m.session.Provider == "" {
		cmd := m.chooseProvider()
		m.selection.cursor = max(0, slices.Index(providerChoices, s.provider))
		return cmd
	}
	m.quitting = true
	return tea.Quit
}

func (m *tui) selectionKey(key tea.KeyMsg) tea.Cmd {
	s := m.selection
	switch key.Type {
	case tea.KeyCtrlC:
		s.cancelProbes()
		if s.task != nil {
			s.task.cancel()
		}
		m.quitting = true
		return tea.Quit
	case tea.KeyEsc:
		switch s.step {
		case confirmLogout:
			if s.task != nil {
				return nil // sign-out was confirmed and cannot be undone
			}
			fallthrough
		case providerHelp, providerActionError:
			m.backToProviderMenu()
			return nil
		default:
			return m.leaveSelection()
		}
	}
	if s.task != nil {
		return nil
	}
	switch s.step {
	case selectProvider, providerHelp, providerActionError:
		return m.providerMenuKey(key.Type)
	case confirmLogout:
		switch key.Type {
		case tea.KeyDown, tea.KeyRight:
			s.logoutFocused = true
		case tea.KeyUp, tea.KeyLeft:
			s.logoutFocused = false
		case tea.KeyEnter:
			if !s.logoutFocused {
				m.backToProviderMenu()
			} else if m.logoutPromptFits() {
				return m.logoutOpenAI()
			}
		}
	case selectModel:
		return m.modelKey(key)
	}
	return nil
}

func (m *tui) modelKey(key tea.KeyMsg) tea.Cmd {
	s := m.selection
	switch key.Type {
	case tea.KeyEnter:
		if s.catalog == nil || len(s.catalog.models) == 0 {
			return m.loadCatalog()
		}
		if len(s.matches) == 0 {
			return nil
		}
		s.chosen = s.matches[s.cursor]
		if m.agent != nil && s.provider == m.session.Provider && s.chosen == m.session.Model {
			m.applySelection(m.agent)
			return nil
		}
		return m.verifyModel()
	case tea.KeyRunes:
		s.filter += statusText(string(key.Runes))
	case tea.KeySpace:
		s.filter += " "
	case tea.KeyBackspace:
		_, n := utf8.DecodeLastRuneInString(s.filter)
		s.filter = s.filter[:len(s.filter)-n]
	case tea.KeyCtrlU:
		s.filter = ""
	default:
		s.move(key.Type, len(s.matches), m.selectionHeight())
		return nil
	}
	s.filterModels()
	return nil
}

func (s *selection) filterModels() {
	s.matches = s.matches[:0]
	query := strings.ToLower(s.filter)
	if s.catalog != nil {
		for _, model := range s.catalog.models {
			if query == "" || strings.Contains(strings.ToLower(statusText(model)), query) {
				s.matches = append(s.matches, model)
			}
		}
	}
	s.cursor = 0
}

func (s *selection) move(key tea.KeyType, size, height int) {
	step := 0
	switch key {
	case tea.KeyUp:
		step = -1
	case tea.KeyDown:
		step = 1
	case tea.KeyPgUp:
		step = -max(1, height-4)
	case tea.KeyPgDown:
		step = max(1, height-4)
	}
	s.cursor = min(max(0, s.cursor+step), max(0, size-1))
}
