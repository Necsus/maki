package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReadArguments(t *testing.T) {
	const good = `{"path":"docs/fichier fictif.txt","start_line":1,"line_count":200}`
	tool := readDefinition()
	parseReadArguments := func(raw string) ReadRequest { return readRange(tool.parseArguments(raw)) }
	if parseReadArguments(good) != (ReadRequest{Path: "docs/fichier fictif.txt", Start: 1, End: 200}) {
		t.Fatal("arguments valides refusés")
	}
	for _, path := range []string{"", "/tmp/fichier", `C:\fichier`, "C:fichier", `docs\x`, "../x", "docs/../x", "./x", "docs//x", "docs/", "docs/\x1b"} {
		raw, err := json.Marshal(map[string]any{"path": path, "start_line": 1, "line_count": 1})
		if err != nil || parseReadArguments(string(raw)) != (ReadRequest{}) {
			t.Errorf("chemin %q : erreur %v ou chemin accepté", path, err)
		}
	}
	for _, args := range []string{
		`null`, `[]`, `{"path":"x"}`, `{"Path":"x","start_line":1,"line_count":1}`,
		good + ` {}`, strings.Replace(good, `:200`, `:201`, 1), strings.Replace(good, `:200`, `:0`, 1),
		strings.Replace(good, `:1`, `:0`, 1), strings.Replace(good, `:1`, `:1.5`, 1),
		strings.Replace(good, `:1`, `:null`, 1), strings.Replace(good, `:1`, `:"1"`, 1),
		strings.TrimSuffix(good, "}") + `,"path":"x"}`, strings.TrimSuffix(good, "}") + `,"extra":false}`,
	} {
		if parseReadArguments(args) != (ReadRequest{}) {
			t.Errorf("arguments invalides acceptés : %s", args)
		}
	}
}
