package responses

import (
	"encoding/json"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestNewRequestEncodesToolsAndHistory(t *testing.T) {
	one := 1
	prompt := agent.Prompt{
		SessionID: "transport-only", Instructions: "instruction",
		Messages: []agent.Message{
			{Role: "user", Content: "question"},
			{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{
				{Call: agent.ToolCall{CallID: "call_1", Name: "sample", Arguments: `{"a":1,"b":"mot"}`}},
			}}},
		},
		Tools: []agent.ToolDefinition{{Name: "sample", Description: "description", Parameters: map[string]agent.ToolParameter{
			"b": {Type: "string"}, "a": {Type: "integer", Minimum: &one},
		}}},
	}
	body, err := json.Marshal(NewRequest("test", prompt))
	const want = `{"model":"test","instructions":"instruction","input":[{"role":"user","content":"question"},` +
		`{"type":"function_call","call_id":"call_1","name":"sample","arguments":"{\"a\":1,\"b\":\"mot\"}"},` +
		`{"type":"function_call_output","call_id":"call_1","output":""}],` +
		`"tools":[{"type":"function","name":"sample","description":"description","parameters":{"type":"object",` +
		`"properties":{"a":{"type":"integer","minimum":1},"b":{"type":"string"}},"required":["a","b"],"additionalProperties":false}}],"stream":true}`
	if err != nil || string(body) != want {
		t.Fatalf("requête Responses : %s (%v)", body, err)
	}
}
