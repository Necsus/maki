package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/necsus/maki/internal/agent"
	journal "github.com/necsus/maki/internal/session"
)

type turnMeta struct {
	provider, model, profile string
	reasoning                agent.ReasoningEffort
	files                    agent.InstructionFiles
	tools                    []string
}

func copyInt(value *int) *int {
	if value == nil {
		return nil
	}
	v := *value
	return &v
}

func recordUsage(usage agent.Usage) journal.Usage {
	return journal.Usage{
		Input:      copyInt(usage.Input),
		Output:     copyInt(usage.Output),
		Cached:     copyInt(usage.Cached),
		CacheWrite: copyInt(usage.CacheWrite),
		Uncached:   copyInt(usage.Uncached),
	}
}

func recordToolUsages(usages []agent.ToolUsage) []journal.ToolUsage {
	if len(usages) == 0 {
		return nil
	}
	out := make([]journal.ToolUsage, len(usages))
	for i, usage := range usages {
		out[i] = journal.ToolUsage{Name: usage.Name, Calls: usage.Calls, Usage: recordUsage(usage.Usage)}
	}
	return out
}

func recordEstimate(estimate *agent.Estimate) *journal.Estimate {
	if estimate == nil {
		return nil
	}
	return &journal.Estimate{Occupied: copyInt(estimate.Occupied), Window: copyInt(estimate.Window)}
}

func recordInstructions(files agent.InstructionFiles) journal.Instructions {
	return journal.Instructions{
		Global: journal.Instruction{Text: files.Global.Text, Status: files.Global.Status},
		Local:  journal.Instruction{Text: files.Local.Text, Status: files.Local.Status},
	}
}

func recordContext(meta turnMeta) journal.Context {
	tools := make([]string, len(meta.tools))
	copy(tools, meta.tools)
	return journal.Context{
		Provider:     meta.provider,
		Model:        meta.model,
		Profile:      meta.profile,
		Reasoning:    string(meta.reasoning),
		Instructions: recordInstructions(meta.files),
		Tools:        tools,
	}
}

func recordMessages(messages []agent.Message) []journal.Message {
	out := make([]journal.Message, 0, len(messages))
	for _, message := range messages {
		if message.Batch == nil {
			out = append(out, journal.Message{Role: message.Role, Content: message.Content})
			continue
		}
		exchanges := make([]journal.Exchange, 0, len(message.Batch.Exchanges))
		for _, exchange := range message.Batch.Exchanges {
			exchanges = append(exchanges, journal.Exchange{
				Call:   journal.Call{ID: exchange.Call.CallID, Name: exchange.Call.Name, Arguments: exchange.Call.Arguments},
				Output: exchange.Output,
			})
		}
		out = append(out, journal.Message{Batch: &journal.Batch{Exchanges: exchanges}})
	}
	return out
}

func addedMessages(previous, next *agent.Conversation) ([]agent.Message, error) {
	if next == nil {
		return nil, errors.New("missing conversation")
	}
	start := 0
	if previous != nil {
		start = len(previous.Messages)
	}
	if start > len(next.Messages) {
		return nil, errors.New("conversation shorter than previous state")
	}
	return next.Messages[start:], nil
}

func (m *tui) currentTurnMeta() turnMeta {
	defs := m.session.offeredTools().Definitions(m.agent)
	names := make([]string, len(defs))
	for i, def := range defs {
		names[i] = def.Name
	}
	var files agent.InstructionFiles
	if m.conversation != nil {
		files = m.conversation.Files
	}
	return turnMeta{
		provider:  m.session.Provider,
		model:     m.session.Model,
		profile:   m.session.Profile,
		reasoning: m.reasoning,
		files:     files,
		tools:     names,
	}
}

func (m *tui) startRecording() error {
	dir := makiDir()
	if dir == "" {
		return errors.New("configuration directory unavailable")
	}
	store := journal.NewStore(filepath.Join(dir, "sessions"))
	store.Now = func() time.Time { return m.currentTime() }
	writer, err := store.Create()
	if err != nil {
		return err
	}
	m.projectErr = nil
	if cwd, err := os.Getwd(); err != nil {
		m.projectErr = err
	} else if err := journal.WriteProject(store.Dir, writer.ID(), cwd); err != nil {
		m.projectErr = err
	}
	m.recording = writer
	return nil
}

func (m *tui) initRecordedSession() {
	if !m.session.Record || m.harness == harnessAntigravity {
		return
	}
	if err := m.startRecording(); err != nil {
		m.recordingErr = err
		m.addLocalNotice("Session recording unavailable: " + statusText(err.Error()))
		return
	}
	m.recordingErr = nil
	id := m.recording.ID()
	m.addLocalNotice("Session recording enabled · " + id + " · plain-text journal, /session for status.")
}

func (m *tui) closeRecording() {
	if m.recording == nil {
		return
	}
	if err := m.recording.Close(); err != nil && m.recordingErr == nil {
		m.recordingErr = err
	}
	m.recording = nil
}

func (m *tui) recordTurn(t *turn, previous *agent.Conversation) error {
	if m.recording == nil {
		return nil
	}
	next := m.conversation
	added, err := addedMessages(previous, next)
	if err != nil {
		return m.recordingFailed(err)
	}
	err = m.recording.AppendTurn(journal.Turn{
		Context:          recordContext(t.meta),
		Messages:         recordMessages(added),
		UsageBeforeTools: recordToolUsages(next.UsageBeforeTools),
		Usage:            recordUsage(next.Usage),
		Estimate:         recordEstimate(next.Estimate),
		HasToolData:      next.HasToolData(),
		HasSummary:       next.HasSummary(),
	})
	if err != nil {
		return m.recordingFailed(err)
	}
	return nil
}

func (m *tui) recordCompact(t *turn, previous *agent.Conversation) error {
	if m.recording == nil {
		return nil
	}
	next := m.conversation
	replaced := 0
	if previous != nil {
		replaced = len(previous.Messages)
	}
	summary := ""
	if next != nil && len(next.Messages) > 0 {
		summary = next.Messages[0].Content
	}
	if err := m.recording.AppendCompact(journal.Compact{
		Context:     recordContext(t.meta),
		Summary:     summary,
		Replaced:    replaced,
		HasToolData: next.HasToolData(),
		HasSummary:  next.HasSummary(),
	}); err != nil {
		return m.recordingFailed(err)
	}
	return nil
}

func (m *tui) recordRetained(t *turn, previous *agent.Conversation) error {
	if m.recording == nil {
		return nil
	}
	next := m.conversation
	added, err := addedMessages(previous, next)
	if err != nil {
		return m.recordingFailed(err)
	}
	if err := m.recording.AppendRetained(journal.Retained{
		Context:          recordContext(t.meta),
		Messages:         recordMessages(added),
		UsageBeforeTools: recordToolUsages(next.UsageBeforeTools),
		Usage:            recordUsage(next.Usage),
		Estimate:         recordEstimate(next.Estimate),
		HasToolData:      next.HasToolData(),
		HasSummary:       next.HasSummary(),
	}); err != nil {
		return m.recordingFailed(err)
	}
	return nil
}

// recordingFailed conserve l'état divergé du rédacteur et renvoie l'erreur à signaler.
func (m *tui) recordingFailed(err error) error {
	if m.recordingErr == nil {
		m.recordingErr = err
	}
	return err
}

func (m *tui) recordCompletion(t *turn, previous *agent.Conversation, success bool) error {
	if m.recording == nil {
		return nil
	}
	switch {
	case success && t.compact:
		return m.recordCompact(t, previous)
	case success:
		return m.recordTurn(t, previous)
	case m.conversation != previous && m.conversation != nil:
		return m.recordRetained(t, previous)
	default:
		return nil
	}
}

func (m *tui) sessionDetail() string {
	var b strings.Builder
	b.WriteString("Session · Esc to return\n\n")
	switch {
	case m.recording == nil && !m.session.Record:
		b.WriteString("Mode: memory only\n\nThis conversation is not saved to disk and cannot be resumed from disk.\nLaunch Maki in full-screen mode with -record to save a new conversation.")
	case m.recording == nil:
		b.WriteString("Mode: recording unavailable\n\nNothing in this conversation is saved to disk.\n")
		if m.recordingErr != nil {
			b.WriteString("Error: " + statusText(m.recordingErr.Error()) + "\n")
		}
	default:
		status := m.recording.Status()
		b.WriteString("Mode: recorded\n")
		b.WriteString("Session ID: " + status.ID + "\n")
		b.WriteString("Journal: " + statusText(status.Path) + "\n")
		if status.Turns == 0 {
			b.WriteString("No confirmed turn yet.\n")
		} else {
			fmt.Fprintf(&b, "Last confirmed turn: %d (record %d)\n", status.Turns, status.LastTurnSeq)
		}
		fmt.Fprintf(&b, "Journal records: %d\n", status.LastSeq)
		if status.Diverged {
			b.WriteString("Status: diverged; no further records will be appended.\n")
			if status.Err != "" {
				b.WriteString("Error: " + statusText(status.Err) + "\n")
			}
		} else {
			b.WriteString("Status: recording\n")
		}
		if m.projectErr != nil {
			b.WriteString("Local project binding: unavailable (" + statusText(m.projectErr.Error()) + ")\n")
		} else {
			b.WriteString("Local project binding: separate local file, never copied with the journal\n")
		}
		b.WriteString("\nThe journal is stored in plain text and may contain messages, instructions, and tool results, including secrets.")
	}
	return b.String()
}
