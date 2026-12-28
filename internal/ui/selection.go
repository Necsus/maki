package ui

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
)

type Catalog struct {
	List func(context.Context) ([]string, error)
	Open func(context.Context, string) (*agent.Agent, error) // Vérification au lancement.
	Pick func(string) *agent.Agent                           // Sélection locale d’un modèle listé.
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
	directModel
	enterKey
	providerHelp
	confirmLogout
	providerActionError
)

const maxKeyInput = 4096

var providerChoices = []string{"openai", "ollama", "ollama-cloud", "omlx", "copilot", "opencode", "opencode-go"}

type selection struct {
	step          selectionStep
	provider      string
	explicit      bool   // Le fournisseur a été demandé, pas seulement son catalogue.
	apiKey        string // Clé résolue pour cette ouverture de catalogue, jamais affichée.
	keyInput      string // Saisie masquée en cours.
	keyResolved   bool
	deviceNotice  string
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

type selectionTask struct {
	ctx    context.Context
	cancel context.CancelFunc
}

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

func (m *tui) chooseModel(name string, explicit bool) tea.Cmd {
	m.selection = &selection{step: selectModel, provider: name, explicit: explicit}
	if !explicit && m.catalog != nil && len(m.catalog.models) != 0 {
		m.showModels(m.catalog)
		return nil
	}
	if explicit {
		policy := m.keyPolicy(name)
		if policy.Mode != provider.KeyNone {
			key, err := ReadStoredKey(name)
			if err != nil {
				m.selection.problem = statusText(err.Error())
				return nil
			}
			switch {
			case key == "":
				if policy.Mode == provider.KeyRequired {
					m.promptForProviderKey("")
					return nil
				}
				m.selection.keyResolved = true
			case !policy.Validate(key):
				if policy.Mode == provider.KeyRequired {
					m.promptForProviderKey("Stored API key format is invalid.")
					return nil
				}
				m.selection.keyResolved = true
			default:
				m.selection.apiKey = key
				m.selection.keyResolved = true
			}
		}
	}
	return m.loadCatalog()
}

func (m *tui) promptForProviderKey(problem string) {
	s := m.selection
	s.step = enterKey
	s.problem = problem
	s.keyInput = ""
	s.apiKey = ""
	s.keyResolved = false
	s.catalog = nil
}

func (m *tui) ensureCatalogKey(s *selection) error {
	if s.keyResolved {
		return nil
	}
	policy := m.keyPolicy(s.provider)
	if policy.Mode == provider.KeyNone {
		s.keyResolved = true
		s.apiKey = ""
		return nil
	}
	key, err := ReadStoredKey(s.provider)
	if err != nil {
		return err
	}
	if key == "" {
		if policy.Mode == provider.KeyRequired {
			return MissingKeyError(s.provider)
		}
		s.apiKey = ""
		s.keyResolved = true
		return nil
	}
	if !policy.Validate(key) {
		if policy.Mode == provider.KeyRequired {
			return InvalidStoredKeyError(s.provider)
		}
		s.apiKey = ""
		s.keyResolved = true
		return nil
	}
	s.apiKey = key
	s.keyResolved = true
	return nil
}

func (m *tui) chooseProviderEntry(provider string) tea.Cmd {
	m.selection.cancelProbes()
	return m.chooseModel(provider, true)
}

func (m *tui) loadCatalog() tea.Cmd {
	s := m.selection
	if s.step == selectModel && !s.explicit && m.catalog != nil {
		// Après un lancement direct, charger la liste avec le destinataire déjà actif.
		catalog := m.catalog.Catalog
		return m.startSelectionTask(func(ctx context.Context) selectionResult {
			return listModels(ctx, catalog)
		})
	}
	if err := m.ensureCatalogKey(s); err != nil {
		return m.selectionFailed(err)
	}
	return m.withCatalog(listModels)
}

func listModels(ctx context.Context, catalog Catalog) selectionResult {
	models, err := catalog.List(ctx)
	return selectionResult{catalog: &modelCatalog{Catalog: catalog, models: models}, err: err}
}

func (m *tui) openDirectModel() tea.Cmd {
	model := m.session.Model
	m.selection = &selection{step: directModel, provider: m.session.Provider, chosen: model, explicit: true}
	if err := m.ensureCatalogKey(m.selection); err != nil {
		return m.selectionFailed(err)
	}
	return m.withCatalog(func(ctx context.Context, catalog Catalog) selectionResult {
		a, err := catalog.Open(ctx, model)
		return selectionResult{agent: a, catalog: &modelCatalog{Catalog: catalog}, err: err}
	})
}

func (m *tui) withCatalog(work func(context.Context, Catalog) selectionResult) tea.Cmd {
	s := m.selection
	name, key, connect := s.provider, s.apiKey, m.actions.Connect
	if name == "copilot" && s.explicit && m.actions.ConnectCopilot != nil {
		connect := m.actions.ConnectCopilot
		return m.startDeviceTask(func(ctx context.Context, display io.Writer) selectionResult {
			catalog, err := connect(ctx, display)
			if err != nil {
				return selectionResult{err: err}
			}
			return work(ctx, catalog)
		})
	}
	if s.step == restoreModel || name == "copilot" {
		connect = m.actions.WithoutLogin
	}
	return m.startSelectionTask(func(ctx context.Context) selectionResult {
		catalog, err := connect(ctx, name, key)
		if err != nil {
			return selectionResult{err: err}
		}
		return work(ctx, catalog)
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
	task := &selectionTask{ctx: ctx, cancel: cancel}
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
	s.deviceNotice = ""
	if s.step == enterKey {
		candidate := s.keyInput
		if result.err != nil {
			s.problem = statusText(withoutKey(result.err.Error(), candidate))
			return nil
		}
		if err := saveStoredKey(s.provider, candidate); err != nil {
			s.problem = statusText(withoutKey(err.Error(), candidate))
			return nil
		}
		s.keyInput = ""
		s.apiKey = candidate
		s.keyResolved = true
		s.step = selectModel
		s.problem = ""
		m.showModels(result.catalog)
		return nil
	}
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
	if s.provider == "copilot" {
		switch {
		case result.err != nil && !errors.Is(result.err, agent.ErrModelUnavailable):
			m.copilotVerified = false
		case result.err == nil && (result.catalog != nil || result.agent != nil):
			m.copilotVerified = result.agent != nil || len(result.catalog.models) != 0
		}
	}
	if result.err != nil {
		if errors.Is(result.err, provider.ErrKeyRejected) && s.step == selectModel && s.explicit && m.keyPolicy(s.provider).Mode != provider.KeyNone {
			m.promptForProviderKey(statusText(withoutKey(result.err.Error(), s.apiKey)))
			return nil
		}
		return m.selectionFailed(result.err)
	}
	if result.agent != nil {
		if s.step == directModel {
			s.catalog = result.catalog
		}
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
		s.problem = "The saved model is no longer available."
	}
	return nil
}

func (m *tui) selectionFailed(err error) tea.Cmd {
	s := m.selection
	if s.step == directModel {
		m.startupErr, m.quitting = err, true
		return tea.Quit
	}
	problem := statusText(withoutKey(err.Error(), s.apiKey))
	if s.step == restoreModel {
		missing := errors.Is(err, agent.ErrModelUnavailable)
		accessFailed := !missing && (s.provider == "copilot" || m.keyPolicy(s.provider).Mode != provider.KeyNone)
		if s.catalog == nil || accessFailed {
			cmd := m.chooseProvider()
			if s.provider == "openai" {
				problem = "OpenAI access unavailable. Select OpenAI to try again."
			}
			m.selection.problem = problem
			return cmd
		}
		if missing {
			s.catalog.models = slices.DeleteFunc(slices.Clone(s.catalog.models), func(id string) bool { return id == s.chosen })
			if s.provider == "copilot" && len(s.catalog.models) == 0 {
				m.copilotVerified = false
			}
			m.showModels(s.catalog)
		}
	}
	s.step, s.problem, s.chosen = selectModel, problem, ""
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
	changedDestination := m.agent != a
	forwardInstructions := changedDestination && m.agent != nil && m.conversation.Files.Active()
	resetAutoCompact := m.autoCompact != nil && changedDestination
	if resetAutoCompact {
		m.autoCompact = nil
	}
	if changedDestination {
		m.conversation.Estimate = nil
		m.inspection = ""
		m.reasoning = agent.ReasoningDefault
		m.clearStatusNotice()
		// À la reprise au lancement, restaurer le niveau mémorisé pour ce
		// couple exact seulement s’il est encore proposé pour ce modèle.
		if s.step == restoreModel && m.lastChoice.Provider == s.provider && m.lastChoice.Model == s.chosen &&
			slices.Contains(a.ReasoningEfforts(), m.lastChoice.Reasoning) {
			m.reasoning = m.lastChoice.Reasoning
		}
	}
	m.agent = a
	m.catalog = s.catalog
	m.session.Provider, m.session.Model = s.provider, s.chosen
	if s.provider == "copilot" {
		m.copilotSignedOut = false
	}
	m.model = m.session.modelLabel()
	m.selection = nil
	if changedDestination && m.conversation.HasToolData() {
		m.addLocalNotice("Context retained, including tool results. Use /clear before sending a message if you do not want to share them.")
	} else if changedProvider {
		m.addLocalNotice("Switched provider to: " + m.session.providerLabel() + ". Context retained.")
	} else {
		m.reflow()
	}
	if forwardInstructions {
		m.addLocalNotice("AGENTS.md instructions remain active for this model, even after /clear. See /context.")
	}
	if resetAutoCompact {
		m.addLocalNotice(autoCompactDeactivated + " Confirm again with /autocompact if needed.")
	}
	if s.step == selectModel && slices.Contains(providerChoices, s.provider) && m.saveChoice != nil && m.saveChoice(modelChoice{Provider: s.provider, Model: s.chosen, Reasoning: m.reasoning}) != nil {
		m.addLocalNotice("Could not save the selected provider and model.")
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
		case enterKey:
			return m.cancelKeyEntry()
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
	case enterKey:
		return m.keyEntryKey(key)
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
				return m.logoutProvider()
			}
		}
	case selectModel:
		return m.modelKey(key)
	}
	return nil
}

func (m *tui) cancelKeyEntry() tea.Cmd {
	s := m.selection
	if s.task != nil {
		s.task.cancel()
		s.task = nil
	}
	s.keyInput, s.apiKey, s.keyResolved = "", "", false
	s.step, s.problem, s.catalog = selectProvider, "", nil
	s.cursor = max(0, slices.Index(providerChoices, s.provider))
	return nil
}

func (m *tui) keyEntryKey(key tea.KeyMsg) tea.Cmd {
	s := m.selection
	changed := false
	switch key.Type {
	case tea.KeyEnter:
		return m.submitKey()
	case tea.KeyRunes:
		for _, r := range key.Runes {
			if r < 0x20 || r == 0x7f || len(s.keyInput)+utf8.RuneLen(r) > maxKeyInput {
				continue
			}
			s.keyInput += string(r)
			changed = true
		}
	case tea.KeySpace:
		if len(s.keyInput) < maxKeyInput {
			s.keyInput += " "
			changed = true
		}
	case tea.KeyBackspace:
		if s.keyInput != "" {
			_, size := utf8.DecodeLastRuneInString(s.keyInput)
			s.keyInput = s.keyInput[:len(s.keyInput)-size]
			changed = true
		}
	case tea.KeyCtrlU:
		if s.keyInput != "" {
			s.keyInput = ""
			changed = true
		}
	}
	if changed {
		s.problem = ""
	}
	return nil
}

func (m *tui) submitKey() tea.Cmd {
	s := m.selection
	raw := s.keyInput
	if strings.TrimSpace(raw) == "" {
		s.problem = "API key is empty."
		return nil
	}
	policy := m.keyPolicy(s.provider)
	if !policy.Validate(raw) {
		s.problem = KeyLabel(s.provider) + ": invalid API key format."
		return nil
	}
	connect := m.actions.Connect
	if connect == nil {
		s.problem = "provider connection unavailable"
		return nil
	}
	name, key := s.provider, raw
	return m.startSelectionTask(func(ctx context.Context) selectionResult {
		catalog, err := connect(ctx, name, key)
		if err != nil {
			return selectionResult{err: err}
		}
		return listModels(ctx, catalog)
	})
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
		// Une sélection explicite de Copilot vérifie une nouvelle connexion,
		// même si le modèle est déjà actif (le compte peut avoir changé).
		if !(s.provider == "copilot" && s.explicit) && m.agent != nil && s.provider == m.session.Provider && s.chosen == m.session.Model {
			m.applySelection(m.agent)
			return nil
		}
		picked := s.catalog.Pick(s.chosen)
		if picked.NeedsCheckOnPick() && s.catalog.Open != nil {
			return m.verifyModel()
		}
		m.applySelection(picked)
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
