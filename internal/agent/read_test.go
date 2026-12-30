package agent

import (
	"encoding/json"
	"runtime"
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
	absPath := "/tmp/main.go"
	if runtime.GOOS == "windows" {
		absPath = "C:/tmp/main.go"
	}
	for raw, want := range map[string]ReadRequest{
		`{"path":"test.md"}`:                  {Path: "test.md", Start: 1, End: 200},
		`{"path":"a/b/c.txt","start_line":2}`: {Path: "a/b/c.txt", Start: 2, End: 201},
		`{"path":"test.md","line_count":3}`:   {Path: "test.md", Start: 1, End: 3},
		`{"path":"Makefile"}`:                 {Path: "Makefile", Start: 1, End: 200},
		`{"path":"` + absPath + `"}`:          {Path: absPath, Start: 1, End: 200},
	} {
		if got := parseReadArguments(raw); got != want {
			t.Errorf("%s : plage %+v, attendu %+v", raw, got, want)
		}
	}
	for _, path := range []string{"", "../x", "docs/../x", "/tmp/../x", "./x", "docs//x", "docs/", "docs/\x00"} {
		raw, err := json.Marshal(map[string]any{"path": path, "start_line": 1, "line_count": 1})
		if err != nil || parseReadArguments(string(raw)) != (ReadRequest{}) {
			t.Errorf("chemin %q : erreur %v ou chemin accepté", path, err)
		}
	}
	for _, args := range []string{
		`null`, `[]`, `{}`, `{"start_line":1}`, `{"path":""}`, `{"path":"x.md","line_count":null}`, `{"path":"x.md","start_line":9223372036854775807}`, `{"Path":"x","start_line":1,"line_count":1}`,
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
