package responses

import (
	"encoding/json"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

const (
	maxCalls     = agent.MaxToolCallsPerInference
	maxCallField = 256
	maxArguments = 8 << 10
)

type outputItem struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	CallID    string          `json:"call_id"`
	Name      string          `json:"name"`
	Namespace string          `json:"namespace"`
	Status    string          `json:"status"`
	Arguments json.RawMessage `json:"arguments"`
}

type pendingCall struct {
	id, callID, name string
	deltas           strings.Builder
	final            *string
	broken           bool
}

type functionCalls struct {
	ordered   []*pendingCall
	missingID bool
	overflow  bool
}

func (c *functionCalls) find(id string) *pendingCall {
	if strings.TrimSpace(id) == "" || len(id) > maxCallField {
		c.missingID = true
		return nil
	}
	for _, p := range c.ordered {
		if p.id == id {
			return p
		}
	}
	if len(c.ordered) == maxCalls {
		c.overflow = true
		return nil
	}
	p := &pendingCall{id: id}
	c.ordered = append(c.ordered, p)
	return p
}

func (c *functionCalls) record(e event) {
	switch e.Type {
	case "response.output_item.added", "response.output_item.done":
		c.recordItem(e.Item, e.Type == "response.output_item.done")
	case "response.function_call_arguments.delta", "response.function_call_arguments.done":
		// item_id désigne item.id, pas l’identifiant call_id du futur résultat.
		if p := c.find(e.ItemID); p != nil {
			if e.Type == "response.function_call_arguments.delta" {
				p.append(e.Delta)
			} else {
				p.finish(e.Arguments)
			}
		}
	case "response.completed", "response.incomplete", "response.failed":
		c.recordOutput(e.Response.Output)
	}
}

func (c *functionCalls) recordOutput(output []outputItem) {
	var ordered []*pendingCall
	seen := make(map[*pendingCall]bool)
	for _, item := range output {
		if p := c.recordItem(item, true); p != nil {
			if seen[p] {
				p.broken = true
				continue
			}
			seen[p] = true
			ordered = append(ordered, p)
		}
	}
	// Des serveurs omettent l’instantané : garder alors l’ordre des événements.
	if len(output) != 0 {
		for _, p := range c.ordered {
			if !seen[p] {
				p.broken = true
				ordered = append(ordered, p)
			}
		}
		c.ordered = ordered
	}
}

func (c *functionCalls) recordItem(item outputItem, done bool) *pendingCall {
	if item.Type != "function_call" {
		return nil
	}
	p := c.find(item.ID)
	if p == nil {
		return nil
	}
	name := item.Name
	if item.Namespace != "" {
		name = item.Namespace + "." + name
	}
	p.merge(&p.name, name)
	p.merge(&p.callID, item.CallID)
	if done {
		if item.Status != "" && item.Status != "completed" {
			p.broken = true
		}
		p.finish(item.Arguments)
	} else if len(item.Arguments) != 0 {
		var start string
		if err := json.Unmarshal(item.Arguments, &start); err != nil {
			p.broken = true
		} else if start != "" {
			p.append(start)
		}
	}
	return p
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
	if p.final != nil || len(delta) > maxArguments-p.deltas.Len() {
		p.broken = true
		return
	}
	p.deltas.WriteString(delta)
}

func (p *pendingCall) finish(raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var args *string
	if err := json.Unmarshal(raw, &args); err != nil || args == nil || len(*args) > maxArguments {
		p.broken = true
		return
	}
	if p.deltas.Len() > 0 && p.deltas.String() != *args || p.final != nil && *p.final != *args {
		p.broken = true
		return
	}
	p.final = args
}

func (c *functionCalls) result(cause error) error {
	if len(c.ordered) == 0 && !c.missingID && !c.overflow {
		return cause
	}
	r := &agent.ToolRequests{Overflow: c.overflow, Cause: cause}
	for _, p := range c.ordered {
		args := p.deltas.String()
		if p.final != nil {
			args = *p.final
		}
		r.Calls = append(r.Calls, agent.ToolCall{
			CallID: p.callID, Name: p.name, Arguments: args,
			Incomplete: cause != nil || p.broken || p.final == nil || p.name == "" || p.callID == "",
		})
	}
	if c.missingID {
		r.Calls = append(r.Calls, agent.ToolCall{Incomplete: true})
	}
	return r
}
