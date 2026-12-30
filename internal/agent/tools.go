package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Run reçoit les arguments validés, valeurs par défaut comprises.
// Les restrictions d’accès restent propres à l’outil.
type Tool struct {
	ToolDefinition
	Unavailable string // Restriction locale, jamais envoyée au modèle.
	Run         ToolRun
	mutate      func(context.Context, map[string]any, ToolAuthorize) (MutationResult, error)
	// Les outils sans mutation disposant de cette validation sans accès acceptent les lots séquentiels.
	preflight func(map[string]any) error
}

// ToolDefinition ne contient que le contrat visible par le modèle.
// Un paramètre sans valeur par défaut est obligatoire. Aucune autre clé n’est admise.
type ToolDefinition struct {
	Name, Description string
	Parameters        map[string]ToolParameter
}

type ToolParameter struct {
	Type        string
	Minimum     *int
	Maximum     *int
	DefaultInt  *int
	Description string
}

type catalogTool struct {
	Tool
	enabled bool
}

// ToolSelection appartient à la session, pas au destinataire. Une bascule
// produit une copie : un tour garde la sélection avec laquelle il a commencé.
type ToolSelection struct{ entries []catalogTool }

func NativeTools() []Tool {
	return []Tool{readDefinition(), shellDefinition(), lsDefinition(), findDefinition(), grepDefinition(), editDefinition(), writeDefinition()}
}

const (
	filePathDescription      = "Relative to launch directory or absolute if external. No symlinks or .. traversal."
	directoryPathDescription = "Directory (. for launch directory). " + filePathDescription
)

var toolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func selectedByDefault(name string) bool {
	return name == readName || IsShellTool(name) || name == editName || name == writeName
}

func SelectTools(tools []Tool, option *string) (*ToolSelection, error) {
	var selection ToolSelection
	known := make(map[string]int, len(tools))
	for i, tool := range tools {
		if _, ok := known[tool.Name]; ok {
			return nil, fmt.Errorf("catalog: tool %q defined more than once", tool.Name)
		}
		entry, err := compileTool(tool)
		if err != nil {
			return nil, err
		}
		known[tool.Name] = i
		entry.enabled = option == nil && selectedByDefault(tool.Name)
		selection.entries = append(selection.entries, entry)
	}
	if option == nil || *option == "" {
		return &selection, nil
	}
	for part := range strings.SplitSeq(*option, ",") {
		name := strings.TrimSpace(part)
		i, ok := known[name]
		if !ok {
			return nil, fmt.Errorf("-tools: unknown tool %q", name)
		}
		selection.entries[i].enabled = true
	}
	return &selection, nil
}

func compileTool(tool Tool) (catalogTool, error) {
	if !toolName.MatchString(tool.Name) || strings.TrimSpace(tool.Description) == "" || (tool.Run == nil) == (tool.mutate == nil) || tool.Parameters == nil {
		return catalogTool{}, fmt.Errorf("catalog: incomplete or invalid definition for %q", tool.Name)
	}
	for name, p := range tool.Parameters {
		if !toolName.MatchString(name) || !p.valid() {
			return catalogTool{}, fmt.Errorf("catalog: invalid parameter %q for %q", name, tool.Name)
		}
	}
	tool.ToolDefinition = tool.ToolDefinition.clone()
	return catalogTool{Tool: tool}, nil
}

func (def ToolDefinition) clone() ToolDefinition {
	params := make(map[string]ToolParameter, len(def.Parameters))
	for name, p := range def.Parameters {
		if p.Minimum != nil {
			v := *p.Minimum
			p.Minimum = &v
		}
		if p.Maximum != nil {
			v := *p.Maximum
			p.Maximum = &v
		}
		if p.DefaultInt != nil {
			v := *p.DefaultInt
			p.DefaultInt = &v
		}
		params[name] = p
	}
	def.Parameters = params
	return def
}

func (p ToolParameter) valid() bool {
	switch p.Type {
	case "string":
		return p.Minimum == nil && p.Maximum == nil && p.DefaultInt == nil
	case "integer":
		if p.DefaultInt != nil {
			return p.inRange(*p.DefaultInt)
		}
		return p.Minimum == nil || p.Maximum == nil || *p.Minimum <= *p.Maximum
	default:
		return false
	}
}

func (tool Tool) parseArguments(raw string) map[string]any {
	if !json.Valid([]byte(raw)) {
		return nil
	}
	d := json.NewDecoder(strings.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil
	}
	args := make(map[string]any, len(tool.Parameters))
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil
		}
		name, _ := key.(string) // json.Valid garantit des clés de type chaîne.
		p, ok := tool.Parameters[name]
		if !ok || args[name] != nil {
			return nil
		}
		value := p.decode(d)
		if value == nil {
			return nil
		}
		args[name] = value
	}
	for name, p := range tool.Parameters {
		if _, present := args[name]; present {
			continue
		}
		if p.DefaultInt == nil {
			return nil
		}
		args[name] = *p.DefaultInt
	}
	return args
}

func (p ToolParameter) inRange(value int) bool {
	return (p.Minimum == nil || value >= *p.Minimum) && (p.Maximum == nil || value <= *p.Maximum)
}

func (p ToolParameter) decode(d *json.Decoder) any {
	switch p.Type {
	case "string":
		var value *string
		if d.Decode(&value) == nil && value != nil {
			return *value
		}
	case "integer":
		var value *int
		if d.Decode(&value) == nil && value != nil && p.inRange(*value) {
			return *value
		}
	}
	return nil
}

func (s *ToolSelection) all() []catalogTool {
	if s == nil {
		return nil
	}
	return s.entries
}

func (s *ToolSelection) SetEnabled(name string, enabled bool) (*ToolSelection, error) {
	for i, tool := range s.all() {
		if tool.Name == name {
			entries := slices.Clone(s.entries)
			entries[i].enabled = enabled
			return &ToolSelection{entries: entries}, nil
		}
	}
	return s, fmt.Errorf("unknown tool %q", name)
}

func (a *Agent) toolRestriction() string {
	var capabilities *ModelCapabilities
	if a != nil {
		capabilities = a.capabilities.Load()
	}
	switch {
	case capabilities == nil:
		return "model capabilities will be checked on the next request"
	case capabilities.Tools == ToolsSupported:
		return ""
	case capabilities.Tools == ToolsUnsupported:
		return "provider or model does not support tools"
	default:
		return "tool support unknown"
	}
}

func (s *ToolSelection) Status(a *Agent, modeRestriction string) []string {
	modelRestriction := a.toolRestriction()
	var lines []string
	for _, tool := range s.all() {
		state := "enabled"
		if !tool.enabled {
			state = "disabled"
		}
		reason := modeRestriction
		if reason == "" {
			reason = tool.Unavailable
		}
		if reason == "" {
			reason = modelRestriction
		}
		if reason != "" {
			state += " · unavailable (" + reason + ")"
		}
		lines = append(lines, tool.Name+": "+state)
	}
	return lines
}

func (s *ToolSelection) offered(a *Agent) []catalogTool {
	if a.toolRestriction() != "" {
		return nil
	}
	var offered []catalogTool
	for _, tool := range s.all() {
		if tool.enabled && tool.Unavailable == "" {
			offered = append(offered, tool)
		}
	}
	return offered
}

func (s *ToolSelection) Definitions(a *Agent) []ToolDefinition { return definitions(s.offered(a)) }

func definitions(tools []catalogTool) []ToolDefinition {
	var result []ToolDefinition
	for _, tool := range tools {
		result = append(result, tool.ToolDefinition.clone())
	}
	return result
}
