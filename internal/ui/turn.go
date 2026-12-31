package ui

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

// Le fournisseur ne touche jamais au terminal. Un envoi en attente est
// débloqué par l’annulation, même si la boucle TUI s’est arrêtée.
const maxReasoningDisplay = 64 << 10

type turn struct {
	ctx         context.Context
	cancel      context.CancelFunc
	fragments   chan fragmentMsg
	compact     bool
	costStarted bool // Lu et modifié uniquement par la boucle TUI.
	meta        turnMeta
	// Ces compteurs ne sont lus que par la goroutine du tour.
	reasoningBytes int
	reasoningFull  bool
	// Ces champs ne sont lus qu’après fermeture du canal.
	result         *agent.Conversation
	err            error
	report         *agent.TurnReport
	tool           *agent.ToolExecution // Dernier statut local, même si sa livraison a été annulée.
	toolUnposted   bool
	pendingEncoded *agent.EncodedRequest
	unposted       []inferencePost
}

type inferencePost struct {
	inference agent.Inference
	encoded   *agent.EncodedRequest
}

func startTurn(ctx context.Context, a *agent.Agent, current *agent.Conversation, question string, compact bool, tools *agent.ToolSelection, mode agent.ToolMode, reasoning agent.ReasoningEffort, meta turnMeta) *turn {
	ctx, cancel := context.WithCancel(ctx)
	t := &turn{ctx: ctx, cancel: cancel, fragments: make(chan fragmentMsg), compact: compact, meta: meta}
	go func() {
		ctx := agent.ObserveEncodedRequest(ctx, t.observeEncoded)
		ctx = agent.ObserveInferences(ctx, t.observeInference)
		ctx = agent.ObserveTurn(ctx, t.observeTurn)
		if !compact {
			ctx = agent.ObserveReasoning(ctx, t.writeReasoning)
		}
		if compact {
			t.result, t.err = a.Compact(ctx, current, tools, reasoning)
		} else {
			hooks := agent.ToolHooks{Mode: mode, Reasoning: reasoning, Observe: t.observeTool, Approve: t.approveTool, Progress: t.observeProgress}
			t.result, t.err = a.AskWithTools(ctx, current, question, t, tools, hooks)
		}
		close(t.fragments)
	}()
	return t
}

func (t *turn) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if err := t.ctx.Err(); err != nil {
		return 0, err
	}
	select {
	case t.fragments <- fragmentMsg{turn: t, text: string(data)}:
		return len(data), nil
	case <-t.ctx.Done():
		return 0, t.ctx.Err()
	}
}

// writeReasoning borne l’affichage sans interrompre ni retarder la réponse.
func (t *turn) writeReasoning(text string) error {
	if text == "" {
		return nil
	}
	if err := t.ctx.Err(); err != nil {
		return err
	}
	if t.reasoningFull {
		return nil
	}
	msg := fragmentMsg{turn: t}
	remaining := maxReasoningDisplay - t.reasoningBytes
	if len(text) > remaining {
		msg.reasoning = validPrefix(text, remaining)
		t.reasoningBytes = maxReasoningDisplay
		t.reasoningFull = true
		msg.reasoningTruncated = true
	} else {
		msg.reasoning = text
		t.reasoningBytes += len(text)
	}
	select {
	case t.fragments <- msg:
		return nil
	case <-t.ctx.Done():
		return t.ctx.Err()
	}
}

func validPrefix(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	cut := text[:limit]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}

func (t *turn) observeEncoded(encoded agent.EncodedRequest) {
	copy := encoded
	copy.Segments = append([]agent.EncodedSegment(nil), encoded.Segments...)
	t.pendingEncoded = &copy
}

func (t *turn) observeInference(inference agent.Inference) {
	encoded := t.pendingEncoded
	t.pendingEncoded = nil
	// Après annulation, garder l’ordre jusqu’à la fermeture du canal.
	if t.ctx.Err() == nil {
		select {
		case t.fragments <- fragmentMsg{turn: t, inference: &inference, encoded: encoded}:
			return
		case <-t.ctx.Done():
		}
	}
	t.unposted = append(t.unposted, inferencePost{inference: inference, encoded: encoded})
}

func (t *turn) observeTurn(report agent.TurnReport) {
	copy := report
	t.report = &copy
}

func (t *turn) observeProgress(progress agent.ToolProgress) {
	if t.ctx.Err() != nil {
		return
	}
	select {
	case t.fragments <- fragmentMsg{turn: t, progress: &progress}:
	case <-t.ctx.Done():
	}
}

type fragmentMsg struct {
	turn               *turn
	text               string
	reasoning          string
	reasoningTruncated bool
	tool               *agent.ToolExecution
	progress           *agent.ToolProgress
	consent            *toolConsent
	inference          *agent.Inference
	encoded            *agent.EncodedRequest
	done               bool
}

func (t *turn) next() tea.Msg {
	if msg, ok := <-t.fragments; ok {
		return msg
	}
	return fragmentMsg{turn: t, done: true}
}

func (m *tui) receive(msg fragmentMsg) tea.Cmd {
	t := m.turn
	x := m.current()
	if !msg.done {
		if msg.inference != nil {
			m.addInference(t, *msg.inference, msg.encoded)
		} else if msg.tool != nil {
			x.liveTool = nil
			x.addTools(m.styles.executionTrace(*msg.tool))
			m.refresh()
		} else if t.ctx.Err() == nil {
			if msg.reasoning != "" || msg.reasoningTruncated {
				x.appendReasoning(terminalSafe(msg.reasoning), msg.reasoningTruncated)
			} else if msg.consent != nil {
				m.receiveToolConsent(msg.consent)
			} else if msg.progress != nil {
				x.liveTool = m.styles.progressTrace(*msg.progress)
			} else {
				x.answer.WriteString(terminalSafe(msg.text))
			}
			m.refresh()
		}
		return t.next
	}
	return m.finishTurn(t, x)
}

func (m *tui) finishTurn(t *turn, x *exchange) tea.Cmd {
	previous := m.conversation
	for _, post := range t.unposted {
		m.addInference(t, post.inference, post.encoded)
	}
	if !t.compact && t.report != nil {
		m.stats.record(t.report, t.err == nil && t.ctx.Err() == nil)
	}
	m.toolConsent = nil
	x.liveTool = nil
	completedQuestion := false
	observed := m.finishToolTrace(t, x)
	err := t.err
	var failed *agent.ToolTurnError
	var transfer agent.ToolTransfer
	if errors.As(err, &failed) {
		err, transfer = failed.Cause, failed.Transfer
	}
	mutationProcessed := t.tool != nil && t.tool.Mutation != nil
	shellProcessed := t.tool != nil && agent.IsShellTool(t.tool.Name) && t.tool.Err == nil
	if t.result != nil && t.tool != nil && (mutationProcessed || shellProcessed || t.err != nil) {
		// En cas d’erreur, l’agent ne rend un contexte que pour une opération
		// déjà exécutée, même si l’appel suivant vient d’être refusé.
		m.conversation = t.result
	}
	if t.ctx.Err() != nil {
		message := "Generation interrupted."
		if t.compact {
			message = "Compaction interrupted."
		}
		x.notice = m.styles.gray.paint(message)
		if t.result != nil {
			// Échap a été pris en compte après la réponse et avant son adoption.
			transfer.Confirmed = t.result.LastToolResultCount()
		}
	} else if err != nil {
		if !observed {
			message := terminalSafe(err.Error())
			if x.answer.Len() > 0 {
				message = "Partial response: " + message
			}
			x.notice = m.styles.red.paint(message)
		}
	} else {
		m.conversation = t.result
		completedQuestion = !t.compact && !mutationProcessed
		if t.compact {
			m.cache.restart("compaction")
			x.notice = m.styles.gray.paint(compactDone)
		}
	}
	success := t.ctx.Err() == nil && err == nil && t.result != nil && m.conversation == t.result
	if recordErr := m.recordCompletion(t, previous, success); recordErr != nil {
		x.appendNotice(m.styles.red.paint("Session not saved: " + statusText(recordErr.Error())))
	}
	if mutationProcessed && t.tool.Mutation.Preview != "" && (err != nil || t.ctx.Err() != nil) {
		x.appendNotice(m.styles.gray.paint("The change remains on disk. No automatic retry or rollback."))
	} else if shellProcessed && !t.tool.ShellDirect && (err != nil || t.ctx.Err() != nil) {
		x.appendNotice(m.styles.gray.paint("Command effects are not undone. No automatic retry."))
	}
	if notice := transfer.Notice(); notice != "" {
		x.appendNotice(m.styles.gray.paint(notice))
	}
	t.cancel()
	m.turn = nil
	if m.quitting {
		return tea.Quit
	}
	if completedQuestion && m.ctx.Err() == nil {
		ready, notice := compactAfterTurn(m.autoCompact, m.agent, m.conversation)
		if ready {
			cmd := m.startExchange(autoCompactStarted, true)
			m.turn.costStarted = true // Le compactage automatique appartient au tour qui le déclenche.
			return cmd
		}
		if notice != "" {
			x.notice = m.styles.gray.paint(notice)
		}
	}
	m.editor.Focus()
	m.refresh()
	return nil
}

func (m *tui) addInference(t *turn, inference agent.Inference, encoded *agent.EncodedRequest) {
	if !t.costStarted {
		m.cost.last = costTotal{}
		t.costStarted = true
	}
	m.cost.add(costRoute{provider: m.session.Provider, model: m.session.Model}, inference)
	m.usage.add(inference.Usage)
	if encoded != nil {
		m.cache.record(m.session.Provider, m.session.Model, *encoded, inference.Usage)
	}
}

// Rapporte les demandes que la boucle n’a pas exécutées et indique si
// l’erreur de fin est déjà expliquée dans la trace.
func (m *tui) finishToolTrace(t *turn, x *exchange) bool {
	if t.toolUnposted {
		x.addTools(m.styles.executionTrace(*t.tool))
	}
	var failed *agent.ToolTurnError
	if errors.As(t.err, &failed) && len(failed.Skipped) > 0 {
		var lines []traceLine
		for _, call := range failed.Skipped {
			lines = append(lines, m.styles.skippedCall(call.Name, call.Arguments))
		}
		x.addTools(append(lines, traceReason("Batch stopped before these calls.")))
	}
	var requests *agent.ToolRequests
	if !errors.As(t.err, &requests) {
		return t.tool != nil && t.tool.Err != nil
	}
	reason := ""
	if t.compact {
		reason = "Compaction does not run tools."
	}
	x.addTools(m.styles.skippedTrace(requests, reason))
	return true
}

// Les données du modèle ne doivent pas piloter le curseur du terminal.
func terminalSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
