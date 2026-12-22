package ui

import (
	"context"
	"io"

	tea "github.com/charmbracelet/bubbletea"
)

type deviceNotice struct {
	task *selectionTask
	text string
}

type deviceDisplay struct {
	ctx    context.Context
	notice chan<- string
}

// Le fournisseur écrit un seul message validé. Ce canal ne touche ni stderr ni les traces.
func (d deviceDisplay) Write(p []byte) (int, error) {
	select {
	case d.notice <- string(p):
		return len(p), nil
	case <-d.ctx.Done():
		return 0, d.ctx.Err()
	}
}

func (m *tui) startDeviceTask(work func(context.Context, io.Writer) selectionResult) tea.Cmd {
	notice := make(chan string, 1)
	run := m.startSelectionTask(func(ctx context.Context) selectionResult {
		return work(ctx, deviceDisplay{ctx, notice})
	})
	task := m.selection.task
	return tea.Batch(run, func() tea.Msg {
		select {
		case text := <-notice:
			return deviceNotice{task, statusText(text)}
		case <-task.ctx.Done():
			return nil
		}
	})
}
