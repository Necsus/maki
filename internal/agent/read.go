package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

const (
	readName     = "read"
	maxReadLines = 200
)

var readTool = fmt.Sprintf(`{
  "type": "function",
  "name": %q,
  "description": "Demander la lecture d’une plage de lignes d’un fichier.",
  "parameters": {
    "type": "object",
    "properties": {
      "path": {"type": "string", "description": "Chemin relatif au répertoire courant, séparateur /. Segments vides, . et .., caractères de contrôle, : et \\ interdits."},
      "start_line": {"type": "integer", "minimum": 1, "description": "Première ligne à partir de 1."},
      "line_count": {"type": "integer", "minimum": 1, "maximum": %d}
    },
    "required": ["path", "start_line", "line_count"],
    "additionalProperties": false
  }
}`, readName, maxReadLines)

// ToolRequests signale un tour sans résultat d’outil, qui ne peut pas rejoindre l’historique.
// Les champs Name et Arguments proviennent du modèle et ne sont pas fiables.
type ToolRequests struct {
	Calls    []ToolCall
	Overflow bool
	Cause    error
}

func (*ToolRequests) Error() string { return "demande d’outil : non exécuté" }

func (r *ToolRequests) Unwrap() error { return r.Cause }

type ToolCall struct {
	Name, Arguments string
	Incomplete      bool
}

func (c ToolCall) Problem() string {
	switch {
	case c.Incomplete:
		return "demande incomplète"
	case c.Name != readName:
		return "outil inconnu"
	case !validReadArguments(c.Arguments):
		return "arguments invalides"
	default:
		return ""
	}
}

func validReadArguments(raw string) bool {
	if !json.Valid([]byte(raw)) {
		return false
	}
	d := json.NewDecoder(strings.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	var path string
	var start, count int
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return false
		}
		switch {
		case key == "path" && path == "":
			if d.Decode(&path) != nil || !validReadPath(path) {
				return false
			}
		case key == "start_line" && start == 0:
			if d.Decode(&start) != nil || start < 1 {
				return false
			}
		case key == "line_count" && count == 0:
			if d.Decode(&count) != nil || count < 1 || count > maxReadLines {
				return false
			}
		default:
			return false
		}
	}
	return path != "" && start != 0 && count != 0
}

func validReadPath(path string) bool {
	if strings.ContainsAny(path, `\:`) || strings.ContainsFunc(path, unicode.IsControl) {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
