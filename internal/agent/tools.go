package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Tool décrit un outil natif. Tous ses paramètres sont requis ; Run ne reçoit
// que des arguments conformes au schéma et reste responsable des permissions.
type Tool struct {
	Name, Description string
	Parameters        map[string]ToolParameter
	Unavailable       string // Restriction locale, jamais envoyée au modèle.
	Run               func(context.Context, map[string]any, func(ReadRequest) bool) (string, error)
}

type ToolParameter struct {
	Type        string `json:"type"`
	Minimum     *int   `json:"minimum,omitempty"`
	Maximum     *int   `json:"maximum,omitempty"`
	Description string `json:"description,omitempty"`
}

type catalogTool struct {
	Tool
	definition string
	enabled    bool
}

// ToolSelection appartient à la session, pas au destinataire. Une bascule
// produit une copie : un tour garde la sélection avec laquelle il a commencé.
type ToolSelection struct{ entries []catalogTool }

func NativeTools() []Tool { return []Tool{readDefinition()} }

var toolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func SelectTools(tools []Tool, option *string) (*ToolSelection, error) {
	var selection ToolSelection
	known := make(map[string]bool, len(tools))
	for _, tool := range tools {
		if known[tool.Name] {
			return nil, fmt.Errorf("catalogue : outil %q défini plusieurs fois", tool.Name)
		}
		entry, err := compileTool(tool)
		if err != nil {
			return nil, err
		}
		known[tool.Name] = true
		selection.entries = append(selection.entries, entry)
	}
	chosen := known
	if option != nil {
		chosen = make(map[string]bool)
		if *option != "" {
			for part := range strings.SplitSeq(*option, ",") {
				name := strings.TrimSpace(part)
				if !known[name] {
					return nil, fmt.Errorf("-tools : outil %q inconnu", name)
				}
				chosen[name] = true
			}
		}
	}
	for i := range selection.entries {
		entry := &selection.entries[i]
		entry.enabled = chosen[entry.Name]
	}
	return &selection, nil
}

func compileTool(tool Tool) (catalogTool, error) {
	if !toolName.MatchString(tool.Name) || strings.TrimSpace(tool.Description) == "" || tool.Run == nil || tool.Parameters == nil {
		return catalogTool{}, fmt.Errorf("catalogue : définition incomplète ou invalide pour %q", tool.Name)
	}
	params := make(map[string]ToolParameter, len(tool.Parameters))
	for name, p := range tool.Parameters {
		if !toolName.MatchString(name) || !p.valid() {
			return catalogTool{}, fmt.Errorf("catalogue : paramètre %q invalide pour %q", name, tool.Name)
		}
		if p.Minimum != nil {
			v := *p.Minimum
			p.Minimum = &v
		}
		if p.Maximum != nil {
			v := *p.Maximum
			p.Maximum = &v
		}
		params[name] = p
	}
	tool.Parameters = params
	wire := struct {
		Type        string `json:"type"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Parameters  struct {
			Type                 string                   `json:"type"`
			Properties           map[string]ToolParameter `json:"properties"`
			Required             []string                 `json:"required"`
			AdditionalProperties bool                     `json:"additionalProperties"`
		} `json:"parameters"`
	}{Type: "function", Name: tool.Name, Description: tool.Description}
	wire.Parameters.Type = "object"
	wire.Parameters.Properties = params
	wire.Parameters.Required = slices.AppendSeq([]string{}, maps.Keys(params))
	slices.Sort(wire.Parameters.Required)
	definition, err := json.MarshalIndent(wire, "", "  ")
	if err != nil {
		return catalogTool{}, fmt.Errorf("catalogue : encoder %q : %w", tool.Name, err)
	}
	return catalogTool{Tool: tool, definition: string(definition)}, nil
}

func (p ToolParameter) valid() bool {
	switch p.Type {
	case "string":
		return p.Minimum == nil && p.Maximum == nil
	case "integer":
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
	if len(args) != len(tool.Parameters) {
		return nil
	}
	return args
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
		if d.Decode(&value) == nil && value != nil &&
			(p.Minimum == nil || *value >= *p.Minimum) && (p.Maximum == nil || *value <= *p.Maximum) {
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
	return s, fmt.Errorf("outil %q inconnu", name)
}

func (tool catalogTool) unavailable(a *Agent) string {
	if tool.Unavailable != "" {
		return tool.Unavailable
	}
	if a == nil || a.NeedsModelCheck() {
		return "capacités du modèle à vérifier au prochain envoi"
	}
	if !a.capabilities.Load().tools {
		return "fournisseur ou modèle sans outils"
	}
	return ""
}

func (s *ToolSelection) Status(a *Agent, modeRestriction string) []string {
	var lines []string
	for _, tool := range s.all() {
		state := "activé"
		if !tool.enabled {
			state = "désactivé"
		}
		reason := modeRestriction
		if reason == "" {
			reason = tool.unavailable(a)
		}
		if reason != "" {
			unavailable := "indisponible (" + reason + ")"
			if tool.enabled {
				state = unavailable
			} else {
				state += " · " + unavailable
			}
		}
		lines = append(lines, tool.Name+" : "+state)
	}
	return lines
}

func (s *ToolSelection) offered(a *Agent) []catalogTool {
	var offered []catalogTool
	for _, tool := range s.all() {
		if tool.enabled && tool.unavailable(a) == "" {
			offered = append(offered, tool)
		}
	}
	return offered
}

func (s *ToolSelection) Definitions(a *Agent) []string { return definitions(s.offered(a)) }

func definitions(tools []catalogTool) []string {
	var result []string
	for _, tool := range tools {
		result = append(result, tool.definition)
	}
	return result
}
