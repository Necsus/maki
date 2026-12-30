package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

const (
	contextExportFormat  = "maki-context"
	contextExportVersion = 1
	maxExportNameTries   = 1000
)

type contextExportDocument struct {
	Format       string                 `json:"format"`
	Version      int                    `json:"version"`
	Instructions string                 `json:"instructions"`
	Agents       []contextExportAgent   `json:"agents"`
	Tools        []contextExportTool    `json:"tools"`
	Messages     []contextExportMessage `json:"messages"`
}

type contextExportAgent struct {
	Scope   string  `json:"scope"`
	Source  string  `json:"source"`
	Status  string  `json:"status"`
	Content *string `json:"content"`
}

type contextExportTool struct {
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Parameters  []contextExportParameter `json:"parameters"`
}

type contextExportParameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Default     *int   `json:"default,omitempty"`
	Minimum     *int   `json:"minimum,omitempty"`
	Maximum     *int   `json:"maximum,omitempty"`
	Description string `json:"description"`
}

type contextExportMessage struct {
	Role      string              `json:"role,omitempty"`
	Content   *string             `json:"content,omitempty"`
	ToolBatch *contextExportBatch `json:"tool_batch,omitempty"`
}

type contextExportBatch struct {
	Calls []contextExportCall `json:"calls"`
}

type contextExportCall struct {
	Name      string          `json:"name"`
	ID        string          `json:"id"`
	Arguments json.RawMessage `json:"arguments"`
	Result    string          `json:"result"`
}

func buildContextExport(c *agent.Conversation, tools []agent.ToolDefinition) ([]byte, error) {
	if c == nil {
		c = &agent.Conversation{}
	}
	doc := contextExportDocument{
		Format:       contextExportFormat,
		Version:      contextExportVersion,
		Instructions: agent.SystemInstructions,
		Agents:       contextExportAgents(c.Files),
		Tools:        contextExportTools(tools),
		Messages:     contextExportMessages(c.Messages),
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func optionalText(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func contextExportAgents(files agent.InstructionFiles) []contextExportAgent {
	return []contextExportAgent{
		{Scope: "global", Source: "~/.maki/AGENTS.md", Status: files.Global.Status, Content: optionalText(files.Global.Text)},
		{Scope: "project", Source: "./AGENTS.md", Status: files.Local.Status, Content: optionalText(files.Local.Text)},
	}
}

func contextExportTools(definitions []agent.ToolDefinition) []contextExportTool {
	if len(definitions) == 0 {
		return nil
	}
	tools := make([]contextExportTool, 0, len(definitions))
	for _, definition := range definitions {
		parameters := make([]contextExportParameter, 0, len(definition.Parameters))
		for _, name := range slices.Sorted(maps.Keys(definition.Parameters)) {
			p := definition.Parameters[name]
			parameters = append(parameters, contextExportParameter{
				Name:        name,
				Type:        p.Type,
				Required:    p.DefaultInt == nil,
				Default:     p.DefaultInt,
				Minimum:     p.Minimum,
				Maximum:     p.Maximum,
				Description: p.Description,
			})
		}
		tools = append(tools, contextExportTool{
			Name:        definition.Name,
			Description: definition.Description,
			Parameters:  parameters,
		})
	}
	return tools
}

func contextExportMessages(messages []agent.Message) []contextExportMessage {
	result := make([]contextExportMessage, 0, len(messages))
	for _, message := range messages {
		if message.Batch == nil {
			content := message.Content
			result = append(result, contextExportMessage{Role: message.Role, Content: &content})
			continue
		}
		calls := make([]contextExportCall, 0, len(message.Batch.Exchanges))
		for _, exchange := range message.Batch.Exchanges {
			calls = append(calls, contextExportCall{
				Name:      exchange.Call.Name,
				ID:        exchange.Call.CallID,
				Arguments: contextExportArguments(exchange.Call.Arguments),
				Result:    exchange.Output,
			})
		}
		result = append(result, contextExportMessage{ToolBatch: &contextExportBatch{Calls: calls}})
	}
	return result
}

func contextExportArguments(raw string) json.RawMessage {
	if json.Valid([]byte(raw)) {
		return json.RawMessage(raw)
	}
	quoted, _ := json.Marshal(raw)
	return quoted
}

func writeContextExport(dir string, now time.Time, data []byte) (string, error) {
	if dir == "" {
		return "", errors.New("download folder unavailable")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("download folder unavailable: %w", err)
	}
	if !info.IsDir() {
		return "", errors.New("download folder unavailable: not a directory")
	}
	stamp := now.Format("20060102-150405")
	for attempt := 1; attempt <= maxExportNameTries; attempt++ {
		name := "maki-context-" + stamp
		if attempt > 1 {
			name += fmt.Sprintf("-%d", attempt)
		}
		path := filepath.Join(dir, name+".json")
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("cannot create export file: %w", err)
		}
		if err := writeExportFile(file, path, data); err != nil {
			return "", err
		}
		return path, nil
	}
	return "", errors.New("no available filename for context export")
}

func writeExportFile(file *os.File, path string, data []byte) error {
	fail := func(err error) error {
		closeErr := file.Close()
		removeErr := os.Remove(path)
		return errors.Join(err, closeErr, removeErr)
	}
	if err := file.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := file.Write(data); err != nil {
		return fail(err)
	}
	if err := file.Close(); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func fitNotice(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(text) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	head := (width - 1) / 2
	tail := width - 1 - head
	total := ansi.StringWidth(text)
	return ansi.Cut(text, 0, head) + "…" + ansi.Cut(text, total-tail, total)
}

func (m *tui) currentTime() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *tui) exportDownloadDir() (string, error) {
	if m.downloadDir != nil {
		return m.downloadDir()
	}
	return systemDownloadDir()
}

func (m *tui) canExportContext() bool {
	return m.harness == harnessMaki && m.turn == nil && m.acpTurn == nil && !m.quitting &&
		m.inspectedStats == nil && len(m.inspectedContext) > 0
}

func (m *tui) exportContext() tea.Cmd {
	data, err := buildContextExport(m.conversation, m.session.offeredTools().Definitions(m.agent))
	if err != nil {
		return m.showStatusNotice("Export failed: context could not be encoded.")
	}
	dir, err := m.exportDownloadDir()
	if err != nil {
		return m.showStatusNotice("Export failed: " + statusText(err.Error()))
	}
	path, err := writeContextExport(dir, m.currentTime(), data)
	if err != nil {
		return m.showStatusNotice("Export failed: " + statusText(err.Error()))
	}
	return m.showStatusNotice("Exported " + filepath.Base(path))
}
