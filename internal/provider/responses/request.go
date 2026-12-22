package responses

import (
	"slices"

	"github.com/necsus/maki/internal/agent"
)

type Request struct {
	Model        string               `json:"model"`
	Instructions string               `json:"instructions,omitempty"`
	Input        []InputItem          `json:"input"`
	Tools        []functionDefinition `json:"tools,omitempty"`
	// nil omet l’option ; false doit être transmis explicitement.
	Store  *bool `json:"store,omitempty"`
	Think  *bool `json:"think,omitempty"`
	Stream bool  `json:"stream"`
}

type InputItem struct {
	Role      string  `json:"role,omitempty"`
	Content   string  `json:"content,omitempty"`
	Type      string  `json:"type,omitempty"`
	CallID    string  `json:"call_id,omitempty"`
	Name      string  `json:"name,omitempty"`
	Arguments string  `json:"arguments,omitempty"`
	Output    *string `json:"output,omitempty"`
}

type functionDefinition struct {
	Type        string       `json:"type"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Parameters  ObjectSchema `json:"parameters"`
}

type ObjectSchema struct {
	Type                 string                     `json:"type"`
	Properties           map[string]ParameterSchema `json:"properties"`
	Required             []string                   `json:"required"`
	AdditionalProperties bool                       `json:"additionalProperties"`
}

type ParameterSchema struct {
	Type        string `json:"type"`
	Minimum     *int   `json:"minimum,omitempty"`
	Maximum     *int   `json:"maximum,omitempty"`
	DefaultInt  *int   `json:"default,omitempty"`
	Description string `json:"description,omitempty"`
}

func NewRequest(model string, prompt agent.Prompt) Request {
	r := Request{Model: model, Instructions: prompt.Instructions, Stream: true}
	if prompt.Messages != nil {
		r.Input = make([]InputItem, 0, len(prompt.Messages))
	}
	for _, msg := range prompt.Messages {
		switch {
		case msg.Call != nil:
			call := msg.Call
			r.Input = append(r.Input, InputItem{Type: "function_call", CallID: call.CallID, Name: call.Name, Arguments: call.Arguments})
		case msg.Result != nil:
			result := msg.Result
			r.Input = append(r.Input, InputItem{Type: "function_call_output", CallID: result.CallID, Output: &result.Output})
		default:
			r.Input = append(r.Input, InputItem{Role: msg.Role, Content: msg.Content})
		}
	}
	for _, def := range prompt.Tools {
		r.Tools = append(r.Tools, encodeDefinition(def))
	}
	return r
}

func encodeDefinition(def agent.ToolDefinition) functionDefinition {
	return functionDefinition{
		Type: "function", Name: def.Name, Description: def.Description,
		Parameters: EncodeParameters(def.Parameters),
	}
}

func EncodeParameters(params map[string]agent.ToolParameter) ObjectSchema {
	properties := make(map[string]ParameterSchema, len(params))
	required := make([]string, 0, len(params))
	for name, parameter := range params {
		properties[name] = ParameterSchema(parameter)
		if parameter.DefaultInt == nil {
			required = append(required, name)
		}
	}
	slices.Sort(required)
	return ObjectSchema{Type: "object", Properties: properties, Required: required}
}
