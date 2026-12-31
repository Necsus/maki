package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/acp"
	"github.com/necsus/maki/internal/agent"
	journal "github.com/necsus/maki/internal/session"
	"github.com/necsus/maki/internal/update"
)

func runTUI(ctx context.Context, a *agent.Agent, session SessionInfo, color bool, actions ProviderActions) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newTUI(ctx, a, session, color)
	defer m.closeRecording()
	m.actions = actions
	m.loadUserFiles()
	// Resolve before replacing the running executable (notably /proc/self/exe).
	path, pathErr := os.Executable()
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(os.Stdin),
		tea.WithOutput(newEnhancedKeysOutput(os.Stdout)),
		tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	// Une fermeture externe du terminal peut court-circuiter les touches de sortie.
	if m.turn != nil {
		m.turn.cancel()
		for range m.turn.fragments {
		}
	}
	if m.acpTurn != nil {
		m.acpTurn.cancel()
		for range m.acpTurn.events {
		}
	}
	m.closeAntigravity()
	m.updates.stop()
	if err == nil && m.updates.restart {
		m.closeRecording()
		if pathErr != nil {
			return pathErr
		}
		cmd := exec.Command(path, os.Args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	if err != nil {
		return err
	}
	return m.startupErr
}

type tui struct {
	ctx      context.Context
	agent    *agent.Agent
	editor   textarea.Model
	viewport viewport.Model
	styles   palette
	session  SessionInfo
	model    string
	dir      string
	width    int
	height   int

	input             inputHistory
	mark              textSelection
	copyText          func(context.Context, string) error
	now               func() time.Time
	downloadDir       func() (string, error)
	copying           bool
	copyFailed        bool
	copiedUntil       time.Time
	statusNotice      string
	statusNoticeUntil time.Time
	reasoning         agent.ReasoningEffort
	conversation      *agent.Conversation
	cost              sessionCost
	usage             usageTotal
	stats             sessionStats
	cache             cacheHistory
	inspection        string
	inspectedContext  []contextBlock
	inspectedStats    *statsSnapshot
	exchanges         []*exchange
	history           string // rendu jusqu’à la dernière question incluse
	historyRows       int
	rows              textRows
	turn              *turn
	acpTurn           *acpTurn
	harness           activeHarness
	acp               acpSession
	makiSaved         *makiSnapshot
	harnessUI         *harnessPanel
	acpModel          *acpModelPanel
	acpConsent        *acpConsent
	startAntigravity  func(context.Context, string) (acpSession, error)
	compactConsent    compactConsent
	toolConsent       *toolConsent
	mode              agent.ToolMode
	autoCompact       *agent.Agent // Accord en mémoire pour cette instance du destinataire.
	activity          activity
	quitting          bool
	lastCtrlC         time.Time
	actions           ProviderActions
	openAI            openAIAccess
	copilotSignedOut  bool // Reste bloqué tant qu’un modèle n’a pas été validé après déconnexion.
	startupErr        error
	catalog           *modelCatalog // catalogue du fournisseur actif, jamais celui d’un changement en attente
	selection         *selection
	lastChoice        modelChoice
	saveChoice        func(modelChoice) error
	commands          commandMenu
	updates           updatePanel
	recording         *journal.Writer
	recordingErr      error
	projectErr        error
}

func newTUI(ctx context.Context, a *agent.Agent, session SessionInfo, color bool) *tui {
	m := &tui{ctx: ctx, agent: a, session: session, styles: newPalette(color)}
	if a != nil && session.Provider == "openai" {
		m.openAI = openAIVerified
	}
	if runtime.GOOS == "darwin" {
		m.copyText = pbcopy
	}
	m.now = time.Now
	m.downloadDir = systemDownloadDir
	m.updates.client = update.New()
	m.startAntigravity = defaultStartAntigravity
	m.conversation = initialContext(true)
	m.model = session.modelLabel()
	m.dir = launchDir()
	m.viewport = viewport.New(0, 0)
	m.editor = textarea.New()
	m.editor.ShowLineNumbers = false
	m.editor.Prompt = ""
	m.editor.FocusedStyle = textarea.Style{}
	m.editor.BlurredStyle = textarea.Style{}
	m.editor.Cursor.SetMode(cursor.CursorStatic)
	if lipgloss.ColorProfile().Name() == "Ascii" {
		// Un terminal sans couleur neutralise aussi la vidéo inverse du curseur de Bubbles.
		m.editor.Cursor.Style = lipgloss.NewStyle().Transform(tint("7").paint)
	}
	m.editor.KeyMap.InsertNewline.SetKeys("ctrl+j", "alt+enter")
	m.editor.MaxWidth = 0
	m.editor.Focus()
	m.resize(80, 24)
	m.initRecordedSession()
	return m
}

func (m *tui) loadUserFiles() {
	m.useChoiceFile()
	m.conversation.Files = agent.LoadInstructionFiles(m.ctx, makiDir())
	m.reflow()
}

func (m *tui) resize(width, height int) {
	if m.width == width && m.height == height {
		return
	}
	m.mark = textSelection{}
	width = max(1, width)
	if m.toolConsent != nil {
		m.toolConsent.cursor = -1
	}
	if m.acpConsent != nil {
		m.acpConsent.cursor = -1
	}
	m.activity.resize(m.width, width)
	m.width, m.height = width, max(1, height)
	m.editor.SetWidth(m.width)
	m.viewport.Width = m.width
	m.layout(true)
	m.reflow()
}

// LineInfo utilise le découpage réel de Bubbles. Parcourir les lignes logiques
// sur une copie préserve la position du curseur, même au milieu du brouillon.
func editorRows(e textarea.Model, limit int) int {
	if e.LineCount() >= limit {
		return limit
	}
	if e.Line() != 0 {
		e, _ = e.Update(tea.KeyMsg{Type: tea.KeyCtrlHome})
	}
	rows := e.LineInfo().Height
	for i := 1; i < e.LineCount() && rows < limit; i++ {
		e.CursorEnd()
		e.CursorDown()
		rows += e.LineInfo().Height
	}
	return min(rows, limit)
}

func (m *tui) layout(resized bool) {
	follow := m.viewport.AtBottom()
	limit := max(1, m.height*3/10)
	// Une ligne de plus distingue le texte qui tient exactement dans
	// l’éditeur de celui qui doit encore défiler après un effacement.
	rows := editorRows(m.editor, limit+1)
	height := min(rows, limit)
	changed := resized || height != m.editor.Height()
	m.editor.SetHeight(height)
	if m.editor.Focused() && (changed || rows == limit) {
		// SetHeight ne recale pas le défilement interne de Bubbles. Repartir
		// du haut puis restaurer la position logique, pas la colonne à l’écran.
		row, info := m.editor.Line(), m.editor.LineInfo()
		m.editor, _ = m.editor.Update(tea.KeyMsg{Type: tea.KeyCtrlHome})
		for range row {
			m.editor.CursorEnd()
			m.editor.CursorDown()
		}
		m.editor.SetCursor(info.StartColumn + info.ColumnOffset)
	}
	if rows > limit {
		// View alimente le viewport interne. Après un collage ou un
		// repli, Update peut alors atteindre la nouvelle ligne du curseur.
		m.editor.View()
		m.editor, _ = m.editor.Update(nil)
	}
	m.layoutViewport(follow)
	if changed && !resized && len(m.exchanges) == 0 && m.inspection == "" {
		// Un brouillon multiligne peut réduire la place disponible pour le logo.
		m.reflow()
	}
}

func launchDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return "Directory unavailable"
	}
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, dir); err == nil && filepath.IsLocal(rel) {
			dir = filepath.Join("~", rel)
		}
	}
	return statusText(dir)
}

func statusText(s string) string {
	return strings.NewReplacer("\n", " ", "\t", " ").Replace(terminalSafe(s))
}

func (m *tui) Init() tea.Cmd {
	start := m.initSelection()
	if m.updates.client.Automatic() {
		return tea.Batch(start, m.checkUpdate(true))
	}
	return start
}

func (m *tui) initSelection() tea.Cmd {
	if m.agent != nil || m.actions.Connect == nil {
		return nil
	}
	if m.session.Provider != "" {
		if m.session.Model != "" {
			return m.openDirectModel()
		}
		return m.chooseModel(m.session.Provider, true)
	}
	if m.lastChoice.Provider != "" && m.actions.WithoutLogin != nil {
		m.selection = &selection{step: restoreModel, provider: m.lastChoice.Provider}
		return m.loadCatalog()
	}
	return m.chooseProvider()
}

func (m *tui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	msg = decodeExtendedKey(msg)
	if msg == nil {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		// Windows ne signale pas les redimensionnements via SIGWINCH.
		if runtime.GOOS == "windows" {
			return m, tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return tea.WindowSize()() })
		}
		return m, nil
	case updateResult:
		return m, m.receiveUpdate(msg)
	case tea.MouseMsg:
		return m, m.mouse(msg)
	case clipboardResult:
		m.copying, m.copyFailed = false, msg.err != nil
		if m.copyFailed {
			m.copiedUntil = time.Time{}
			return m, nil
		}
		const duration = 1500 * time.Millisecond
		m.copiedUntil = time.Now().Add(duration)
		return m, tea.Tick(duration, func(now time.Time) tea.Msg { return copyNoticeExpired{now} })
	case copyNoticeExpired:
		if !msg.now.Before(m.copiedUntil) {
			m.copiedUntil = time.Time{}
		}
		return m, nil
	case statusNoticeExpired:
		if !msg.now.Before(m.statusNoticeUntil) {
			m.clearStatusNotice()
		}
		return m, nil
	case deviceNotice:
		if m.selection != nil && m.selection.task == msg.task && !m.quitting {
			m.selection.deviceNotice = msg.text
		}
		return m, nil
	case selectionResult:
		return m, m.receiveSelection(msg)
	case harnessStartMsg:
		return m, m.receiveHarnessStart(msg)
	case acpModelResultMsg:
		return m, m.receiveACPModelResult(msg)
	case tea.KeyMsg:
		m.mark, m.copyFailed = textSelection{}, false
		if m.acpConsent != nil && msg.Type != tea.KeyCtrlC {
			m.acpConsentKey(msg)
			return m, nil
		}
		if m.harnessUI != nil && msg.Type != tea.KeyCtrlC {
			return m, m.harnessKey(msg)
		}
		if m.acpModel != nil && msg.Type != tea.KeyCtrlC {
			return m, m.acpModelKey(msg)
		}
		if m.toolConsent != nil && msg.Type != tea.KeyCtrlC {
			m.toolConsentKey(msg)
			return m, nil
		}
		if m.compactConsent != noCompactConsent && msg.Type != tea.KeyCtrlC {
			return m, m.compactConsentKey(msg)
		}
		if m.updates.open {
			return m, m.updateKey(msg.Type)
		}
		if m.selection != nil {
			return m, m.selectionKey(msg)
		}
		if m.turn == nil && m.acpTurn == nil && !m.quitting && m.commandMenuKey(msg.Type) {
			return m, nil
		}
		switch msg.Type {
		case tea.KeyShiftTab:
			if m.turn == nil && m.acpTurn == nil && !m.quitting && m.inspection == "" {
				if rows, _ := m.commandMenuSize(); rows == 0 {
					return m, m.cycleReasoning()
				}
			}
			return m, nil
		case tea.KeyPgUp:
			m.viewport.PageUp()
			return m, nil
		case tea.KeyPgDown:
			m.viewport.PageDown()
			return m, nil
		case tea.KeyCtrlC:
			if m.acpConsent != nil || m.harnessUI != nil || m.acpModel != nil || m.toolConsent != nil || m.compactConsent != noCompactConsent || m.quitting {
				return m, m.quit()
			}
			return m, m.clearOrQuit(time.Now())
		case tea.KeyCtrlS:
			if msg.Alt || msg.Paste || !m.canExportContext() {
				return m, nil
			}
			return m, m.exportContext()
		case tea.KeyEsc:
			if m.turn != nil {
				m.turn.cancel()
			} else if m.acpTurn != nil {
				m.acpTurn.cancel()
			} else if m.inspection != "" {
				m.inspection = ""
				m.reflow()
				if len(m.exchanges) > 0 {
					m.viewport.GotoBottom()
				}
				return m, nil
			}
		case tea.KeyEnter:
			if !msg.Alt && m.turn == nil && m.acpTurn == nil && !m.quitting {
				return m, m.submit()
			}
		}
	case tickMsg:
		if msg.turn != m.turn || !m.animating() {
			return m, nil
		}
		m.activity.step(m.width)
		return m, m.activityTick()
	case acpTickMsg:
		if msg.turn != m.acpTurn || !m.animating() {
			return m, nil
		}
		m.activity.step(m.width)
		return m, m.activityTick()
	case fragmentMsg:
		if m.turn != nil && msg.turn == m.turn {
			return m, m.receive(msg)
		}
		return m, nil
	case acpEventMsg:
		return m, m.receiveACPEvent(msg)
	}
	if m.turn != nil || m.acpTurn != nil || m.quitting {
		return m, nil
	}
	var cmd tea.Cmd
	if key, ok := msg.(tea.KeyMsg); !ok || key.Alt || !m.recall(key.Type) {
		m.editor, cmd = m.editor.Update(msg)
	}
	m.refreshCommandMenu()
	m.layout(false)
	return m, cmd
}

func (m *tui) clearOrQuit(now time.Time) tea.Cmd {
	if !m.lastCtrlC.IsZero() && now.Sub(m.lastCtrlC) < 500*time.Millisecond {
		return m.quit()
	}
	m.lastCtrlC = now
	m.editor.Reset()
	m.input.offset, m.input.draft = 0, ""
	m.commands = commandMenu{}
	m.layout(false)
	return nil
}

func (m *tui) quit() tea.Cmd {
	m.quitting = true
	m.cancelHarnessStartup()
	if m.acpConsent != nil {
		m.acpConsent.request.Respond(acp.PermissionDecision{Cancelled: true})
		m.acpConsent = nil
	}
	if m.turn == nil && m.acpTurn == nil {
		m.closeAntigravity()
		return tea.Quit
	}
	if m.turn != nil {
		m.turn.cancel()
	}
	if m.acpTurn != nil {
		m.acpTurn.cancel()
	}
	return nil
}

func (m *tui) submit() tea.Cmd {
	question := m.editor.Value()
	if rows, _ := m.commandMenuSize(); rows > 0 {
		question = m.commands.matches[m.commands.cursor].name
	}
	m.commands = commandMenu{}
	command := strings.TrimSpace(question)
	if command == "" {
		return nil
	}
	m.input.offset, m.input.draft = 0, ""
	switch command {
	case "/quit":
		return m.quit()
	case "/harness":
		m.editor.Reset()
		m.layout(false)
		m.openHarnessMenu()
		return nil
	}
	if m.harness == harnessAntigravity {
		if words := strings.Fields(command); len(words) > 0 && words[0] == "/model" {
			m.editor.Reset()
			m.layout(false)
			m.openACPModelMenu()
			return nil
		}
		if cmd, ok := makiOnlyCommand(question); ok {
			m.handleMakiOnlyUnderAntigravity(cmd)
			return nil
		}
		return m.startACPExchange(question)
	}
	switch command {
	case "/update":
		m.editor.Reset()
		m.layout(false)
		return m.checkUpdate(false)
	case "/provider":
		m.editor.Reset()
		m.layout(false)
		return m.chooseProvider()
	case "/context":
		m.editor.Reset()
		m.layout(false)
		heading := "Context · Esc to return"
		if m.agent == nil || m.agent.NeedsModelCheck() {
			heading += "\n\nThe model and its capabilities will be checked on the next request."
		}
		tools := m.session.offeredTools().Definitions(m.agent)
		m.inspect(heading, contextContentBlocks(m.conversation, tools)...)
		return nil
	case "/clear":
		m.editor.Reset()
		m.layout(false)
		oldID := ""
		if m.recording != nil {
			oldID = m.recording.ID()
		}
		m.closeRecording()
		contextCommand(m.conversation, question, nil)
		m.stats.clear()
		m.cache.restart("/clear")
		m.exchanges = nil
		m.history, m.inspection = "", ""
		if m.session.Record {
			if err := m.startRecording(); err != nil {
				m.recordingErr = err
				note := "Context cleared."
				if oldID != "" {
					note += " Previous session " + oldID + " remains on disk and cannot be extended because no new session could be recorded."
				} else {
					note += " No previous session was recorded on disk."
				}
				note += " Session recording unavailable: " + statusText(err.Error())
				m.addLocalNotice(note)
			} else {
				m.recordingErr = nil
				if oldID == "" {
					note := "Context cleared. No previous session was recorded on disk. New session: " + m.recording.ID() + "."
					m.addLocalNotice(note)
				} else {
					m.addLocalNotice("Context cleared. Previous session " + oldID + " remains on disk. New session: " + m.recording.ID() + ".")
				}
			}
		} else {
			m.addLocalNotice("Context cleared. Memory only: this conversation is not saved and cannot be resumed from disk.")
		}
		return nil
	case "/stats":
		m.editor.Reset()
		m.layout(false)
		m.inspectStats(m.statsSnapshot())
		return nil
	case "/cost":
		m.editor.Reset()
		m.layout(false)
		m.inspect(m.cost.detail())
		return nil
	case "/session":
		m.editor.Reset()
		m.layout(false)
		m.inspect(m.sessionDetail())
		return nil
	case "/compact":
		m.requestCompact()
		return nil
	case "/autocompact":
		m.requestAutoCompact()
		return nil
	case "/model":
		m.editor.Reset()
		m.layout(false)
		if m.requiresLogin() {
			m.showLoginNotice()
			return nil
		}
		return m.chooseModel(m.session.Provider, false)
	}
	if words := permissionsCommand(question); words != nil {
		m.editor.Reset()
		m.layout(false)
		m.inspect("Tool approvals · Esc to return\n\n" + m.managePermissions(words))
		return nil
	}
	if words := yoloCommand(question); words != nil {
		m.editor.Reset()
		m.layout(false)
		m.handleYoloCommand(words)
		return nil
	}
	if text := m.session.toolsCommand(m.agent, question, true); text != "" {
		m.editor.Reset()
		m.layout(false)
		m.inspect("Tools · Esc to return\n\n" + text)
		return nil
	}
	if m.requiresLogin() {
		m.showLoginNotice()
		return nil
	}
	m.input.sent = append(m.input.sent, question)
	m.editor.Reset()
	return m.startExchange(question, false)
}

func (m *tui) inspectStats(stats statsSnapshot) {
	m.inspectedContext = nil
	m.inspectedStats = &stats
	m.inspection = stats.detailWidth(m.width)
	m.reflow()
	m.viewport.GotoTop()
}

func (m *tui) inspect(text string, blocks ...contextBlock) {
	m.inspectedContext = nil
	m.inspectedStats = nil
	m.inspection = text
	if len(blocks) > 0 {
		m.inspectedContext = append([]contextBlock{{body: text}}, blocks...)
		m.inspection = contextText(m.inspectedContext)
	}
	m.reflow()
	m.viewport.GotoTop()
}

func (m *tui) startExchange(question string, compact bool) tea.Cmd {
	wasInspecting := m.inspection != ""
	if !compact {
		m.stats.attempt = nil
	}
	m.inspection = ""
	m.clearStatusNotice()
	m.editor.Blur()
	m.layout(false)
	m.exchanges = append(m.exchanges, &exchange{question: terminalSafe(question), local: compact})
	m.activity = activity{direction: 1}
	m.reflow()
	if compact || wasInspecting || len(m.exchanges) == 1 {
		m.viewport.GotoBottom()
	}
	meta := m.currentTurnMeta()
	m.turn = startTurn(m.ctx, m.agent, m.conversation, question, compact, m.session.offeredTools(), m.mode, m.reasoning, meta)
	return tea.Batch(m.activityTick(), m.turn.next)
}

func (m *tui) header() string {
	if m.harness == harnessAntigravity {
		return m.antigravityHeader()
	}
	badge := ""
	if m.mode == agent.ToolModeYOLO {
		badge = " YOLO"
	}
	if badge != "" && m.width <= lipgloss.Width(badge) {
		return m.styles.red.paint(lipgloss.NewStyle().MaxWidth(m.width).Render("YOLO"))
	}
	modelWidth := m.width
	if badge != "" {
		modelWidth = max(0, m.width-lipgloss.Width(badge)-2)
	}
	model := m.modelHeaderLabel(modelWidth)
	cost := " " + m.cost.session.label(true)
	available := m.width - lipgloss.Width(model) - lipgloss.Width(badge)
	left := ""
	if lipgloss.Width(cost)+2 <= available {
		left = cost
	}
	gap := max(0, available-lipgloss.Width(left))
	return m.styles.red.paint(badge) + m.styles.gray.paint(left+strings.Repeat(" ", gap)+model)
}

func (m *tui) antigravityHeader() string {
	left := " Antigravity"
	if m.width < lipgloss.Width(left) {
		return m.styles.green.paint(lipgloss.NewStyle().MaxWidth(m.width).Render("Antigravity"))
	}
	plan := "Google AI Pro"
	model := ""
	if m.acp != nil {
		info := m.acp.Info()
		if info.TierName != "" {
			plan = statusText(info.TierName)
		}
		model = antigravityModelLabel(info)
	}
	right := plan
	if model != "" {
		right = plan + " · " + model
	}
	available := m.width - lipgloss.Width(left)
	if lipgloss.Width(right)+2 > available {
		switch {
		case model != "" && lipgloss.Width(model)+2 <= available:
			right = model
		case lipgloss.Width(plan)+2 <= available:
			right = plan
		case model != "" && available >= 6:
			right = lipgloss.NewStyle().MaxWidth(available-3).Render(model) + "…"
		default:
			right = ""
		}
	}
	gap := max(0, available-lipgloss.Width(right))
	return m.styles.green.paint(left) + m.styles.gray.paint(strings.Repeat(" ", gap)+right)
}

func (m *tui) footer() string {
	if m.copyFailed {
		return m.styles.red.paint(lipgloss.NewStyle().MaxWidth(m.width).Render("Clipboard copy failed (pbcopy)."))
	}
	if m.harness == harnessAntigravity {
		return m.antigravityFooter()
	}
	u := m.conversation.Usage
	counts := "  ↑ " + shortCount(u.Input) + "  ↓ " + shortCount(u.Output) + "  ◈ " + shortCount(u.Cached)
	label := m.versionLabel(m.styles.gray)
	available := m.width - lipgloss.Width(label)
	yoloInFooter := m.mode == agent.ToolModeYOLO && m.height < m.editor.Height()+4
	left, color := m.dir, m.styles.gray
	reserved := 3
	if yoloInFooter {
		color = m.styles.red
		reserved = len("YOLO") + 2
	}
	noticeActive := !m.copiedUntil.IsZero() || !m.statusNoticeUntil.IsZero()
	if !m.copiedUntil.IsZero() {
		left, color = "Copied", m.styles.green
		reserved = len(left) + 2
	} else if !m.statusNoticeUntil.IsZero() {
		left, color = m.statusNotice, m.styles.yellow
		reserved = min(lipgloss.Width(left), max(3, available)) + 2
	}
	if available < reserved {
		if !m.copiedUntil.IsZero() || !m.statusNoticeUntil.IsZero() {
			shown := left
			if m.copiedUntil.IsZero() {
				shown = fitNotice(shown, m.width)
			}
			label = color.paint(shown)
		} else if yoloInFooter {
			label = m.styles.red.paint("YOLO")
		}
		return lipgloss.NewStyle().MaxWidth(m.width).Render(label)
	}
	stats := "  " + indicators(m.conversation)
	if lipgloss.Width(counts+stats)+reserved <= available {
		stats = counts + stats
	} else if lipgloss.Width(stats)+reserved > available {
		stats = ""
	}
	space := available - lipgloss.Width(stats) - 2
	if yoloInFooter && !noticeActive {
		const prefix = "YOLO · "
		if space < lipgloss.Width(prefix)+3 {
			left = "YOLO"
		} else if lipgloss.Width(prefix+left) > space {
			left = prefix + filepath.Join("…", filepath.Base(left))
		} else {
			left = prefix + left
		}
	} else if !noticeActive && lipgloss.Width(left) > space {
		left = filepath.Join("…", filepath.Base(left))
	} else if noticeActive && m.copiedUntil.IsZero() && lipgloss.Width(left) > space {
		left = fitNotice(left, space)
	}
	left = lipgloss.NewStyle().MaxWidth(space).Render(left)
	padding := strings.Repeat(" ", max(0, space-lipgloss.Width(left)))
	return color.paint(left+padding+"  ") + label + m.styles.gray.paint(stats)
}

func (m *tui) antigravityFooter() string {
	label := m.versionLabel(m.styles.gray)
	available := m.width - lipgloss.Width(label)
	inFooter := m.height < m.editor.Height()+4
	left, color := m.dir, m.styles.gray
	reserved := 3
	if inFooter {
		color = m.styles.green
		reserved = len("Antigravity") + 2
	}
	noticeActive := !m.copiedUntil.IsZero() || !m.statusNoticeUntil.IsZero()
	if !m.copiedUntil.IsZero() {
		left, color = "Copied", m.styles.green
		reserved = len(left) + 2
	} else if !m.statusNoticeUntil.IsZero() {
		left, color = m.statusNotice, m.styles.yellow
		reserved = min(lipgloss.Width(left), max(3, available)) + 2
	}
	if available < reserved {
		if noticeActive {
			shown := left
			if m.copiedUntil.IsZero() {
				shown = fitNotice(shown, m.width)
			}
			label = color.paint(shown)
		} else if inFooter {
			label = m.styles.green.paint("Antigravity")
		}
		return lipgloss.NewStyle().MaxWidth(m.width).Render(label)
	}
	space := available - 2
	if inFooter && !noticeActive {
		const prefix = "Antigravity · "
		if space < lipgloss.Width(prefix)+3 {
			left = "Antigravity"
		} else if lipgloss.Width(prefix+left) > space {
			left = prefix + filepath.Join("…", filepath.Base(left))
		} else {
			left = prefix + left
		}
	} else if !noticeActive && lipgloss.Width(left) > space {
		left = filepath.Join("…", filepath.Base(left))
	} else if noticeActive && m.copiedUntil.IsZero() && lipgloss.Width(left) > space {
		left = fitNotice(left, space)
	}
	left = lipgloss.NewStyle().MaxWidth(space).Render(left)
	padding := strings.Repeat(" ", max(0, space-lipgloss.Width(left)))
	return color.paint(left+padding+"  ") + label
}

func (m *tui) View() string {
	if m.quitting && m.turn == nil && m.acpTurn == nil {
		return ""
	}
	if m.updates.open {
		return m.updateView()
	}
	if m.selection != nil {
		return m.screenWithPanel(m.selectionView())
	}
	if m.acpConsent != nil {
		panel, _ := m.acpConsentView()
		return m.screenWithPanel(panel)
	}
	if m.harnessUI != nil {
		panel, _ := m.harnessView()
		return m.screenWithPanel(panel)
	}
	if m.acpModel != nil {
		return m.screenWithPanel(m.acpModelView())
	}
	if m.toolConsent != nil {
		panel, _ := m.toolConsentView()
		return m.screenWithPanel(panel)
	}
	if m.compactConsent != noCompactConsent {
		view, _ := m.compactConsentView()
		return view
	}
	editor := m.editor.View()
	if m.height == 1 {
		return editor
	}
	footer := m.footer()
	if menu := m.commandMenuView(); menu != "" {
		footer = menu + "\n" + footer
	}
	rule := m.styles.rule.paint(strings.Repeat("━", m.width))
	if m.height >= 3 {
		footer = rule + "\n" + footer
	}
	if m.height >= 4 {
		top := rule
		if m.animating() {
			top = m.activity.rule(m.width, m.styles)
		}
		editor = top + "\n" + editor
	}
	if m.height >= m.editor.Height()+4 {
		editor = m.header() + "\n" + editor
	}
	if m.viewport.Height > 0 {
		editor = m.conversationView() + "\n" + editor
	}
	return editor + "\n" + footer
}
