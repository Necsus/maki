package copilot

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

const (
	maxCalls     = agent.MaxToolCallsPerInference
	maxCallField = 256
	maxArguments = 8 << 10
)

type pendingCall struct {
	key    int
	id     string
	name   string
	args   strings.Builder
	inline string
	closed bool
	broken bool
}

type streamedCalls struct {
	ordered    []*pendingCall
	missingKey bool
	overflow   bool
}

func (c *streamedCalls) hasAny() bool {
	return len(c.ordered) > 0 || c.missingKey || c.overflow
}

func (c *streamedCalls) find(index *int) *pendingCall {
	if index == nil || *index < 0 {
		c.missingKey = true
		return nil
	}
	for _, p := range c.ordered {
		if p.key == *index {
			return p
		}
	}
	if len(c.ordered) == maxCalls {
		c.overflow = true
		return nil
	}
	p := &pendingCall{key: *index}
	c.ordered = append(c.ordered, p)
	return p
}

func (c *streamedCalls) startBlock(index int, id, name string, input json.RawMessage) *pendingCall {
	if len(c.ordered) == maxCalls {
		c.overflow = true
		return nil
	}
	p := &pendingCall{key: index}
	p.merge(&p.id, id)
	p.merge(&p.name, name)
	trimmed := bytes.TrimSpace(input)
	if len(trimmed) > 0 {
		if len(trimmed) > maxArguments || trimmed[0] != '{' || !json.Valid(trimmed) {
			p.broken = true
		} else {
			p.inline = string(trimmed)
		}
	}
	c.ordered = append(c.ordered, p)
	return p
}

// Chat Completions peut entrelacer les fragments. Les index définissent l’ordre du lot.
func (c *streamedCalls) closeAll() {
	slices.SortFunc(c.ordered, func(a, b *pendingCall) int { return a.key - b.key })
	for index, p := range c.ordered {
		p.closed = true
		p.broken = p.broken || p.key != index
	}
}

func (p *pendingCall) merge(field *string, value string) {
	if value == "" {
		return
	}
	if len(value) > maxCallField || (*field != "" && *field != value) {
		p.broken = true
		return
	}
	*field = value
}

func (p *pendingCall) append(delta string) {
	if delta == "" {
		return
	}
	if p.inline != "" && p.inline != "{}" {
		p.broken = true
		return
	}
	if len(delta) > maxArguments-p.args.Len() {
		p.broken = true
		return
	}
	p.args.WriteString(delta)
}

func (c *streamedCalls) result(cause error) error {
	if !c.hasAny() {
		return cause
	}
	r := &agent.ToolRequests{Overflow: c.overflow, Cause: cause}
	for _, p := range c.ordered {
		args := p.args.String()
		if args == "" {
			args = p.inline
		}
		r.Calls = append(r.Calls, agent.ToolCall{
			CallID: p.id, Name: p.name, Arguments: args,
			Incomplete: cause != nil || p.broken || !p.closed || p.id == "" || p.name == "",
		})
	}
	if c.missingKey {
		r.Calls = append(r.Calls, agent.ToolCall{Incomplete: true})
	}
	return r
}
