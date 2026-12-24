package agent

import (
	"strings"
	"testing"
)

func TestToolCatalogRejectsAmbiguousDefinitions(t *testing.T) {
	for _, tc := range []struct {
		label  string
		modify func(*Tool)
	}{
		{"nom invalide", func(tool *Tool) { tool.Name = "read read" }},
		{"description absente", func(tool *Tool) { tool.Description = " " }},
		{"contrat absent", func(tool *Tool) { tool.Parameters = nil }},
		{"type inconnu", func(tool *Tool) { tool.Parameters["path"] = ToolParameter{Type: "objet"} }},
		{"défaut hors limites", func(tool *Tool) { *tool.Parameters["line_count"].DefaultInt = 0 }},
		{"défaut de mauvais type", func(tool *Tool) { tool.Parameters["path"] = ToolParameter{Type: "string", DefaultInt: new(int)} }},
		{"traitement absent", func(tool *Tool) { tool.Run = nil }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			tools := NativeTools()
			tc.modify(&tools[0])
			none := ""
			if selection, err := SelectTools(tools, &none); err == nil || selection != nil {
				t.Fatalf("définition invalide acceptée : %v", err)
			}
		})
	}
	duplicated := append(NativeTools(), NativeTools()...)
	if selection, err := SelectTools(duplicated, nil); err == nil || !strings.Contains(err.Error(), "more than once") || selection != nil {
		t.Fatalf("nom dupliqué accepté : %v", err)
	}
}

func TestToolSelectionKeepsCompiledContractAndSnapshot(t *testing.T) {
	tools := []Tool{readDefinition()}
	tools[0].Unavailable = ""
	s, err := SelectTools(tools, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := &Agent{}
	a.capabilities.Store(&ModelCapabilities{Tools: ToolsSupported})
	disabled, err := s.SetEnabled(readName, false)
	if err != nil || len(disabled.Definitions(a)) != 0 || len(s.Definitions(a)) != 1 {
		t.Fatalf("bascule non isolée : %v", err)
	}
	*tools[0].Parameters["line_count"].Maximum = 1
	*s.Definitions(a)[0].Parameters["line_count"].Maximum = 1
	tool := s.offered(a)[0]
	if tool.parseArguments(`{"path":"maki-read/fictif.txt","start_line":1,"line_count":2}`) == nil ||
		*s.Definitions(a)[0].Parameters["line_count"].Maximum != 200 {
		t.Fatal("le contrat validé ne doit pas suivre les modifications de la déclaration ou de sa copie")
	}
}
