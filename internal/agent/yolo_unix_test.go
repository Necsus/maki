//go:build (darwin && !ios) || (linux && !android)

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runScopedTestMode(t *testing.T, tool Tool, args map[string]any, mode ToolMode, approve func(ToolConsent) ToolDecision) (string, error) {
	t.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	parsed := tool.parseArguments(string(data))
	if parsed == nil {
		t.Fatalf("arguments invalides : %s", data)
	}
	return runTool(t.Context(), tool, parsed, string(data), ToolHooks{Mode: mode, Approve: approve})
}

func TestYOLOAllowsOutsideLaunchDirectoryAndBatches(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	launch := filepath.Join(parent, "projet")
	outside := filepath.Join(parent, "voisin")
	for _, dir := range []string{launch, outside} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(launch)
	writeReadFile(t, "local.txt", "TEMOIN_LOCAL\n")
	writeReadFile(t, filepath.Join(outside, "visible.txt"), "TEMOIN_EXTERNE\n")

	cases := []struct {
		tool Tool
		args map[string]any
		want string
	}{
		{lsDefinition(), map[string]any{"path": outside}, `"visible.txt"`},
		{findDefinition(), map[string]any{"path": outside, "pattern": "*.txt"}, filepath.Join(outside, "visible.txt")},
		{grepDefinition(), map[string]any{"path": outside, "pattern": "TEMOIN_EXTERNE"}, "TEMOIN_EXTERNE"},
		{readDefinition(), map[string]any{"path": filepath.Join(outside, "visible.txt")}, "TEMOIN_EXTERNE"},
		{editDefinition(), map[string]any{"path": filepath.Join(outside, "visible.txt"), "old_text": "TEMOIN_EXTERNE", "new_text": "MODIFIE_EXTERNE"}, editApplied},
		{writeDefinition(), map[string]any{"path": filepath.Join(outside, "cree.txt"), "operation": writeCreate, "content": "NEUF\n"}, writeCreated},
	}

	for _, tc := range cases {
		// En mode normal, tout accès hors dossier exige un accord.
		asked := 0
		if _, err := runScopedTestMode(t, tc.tool, tc.args, ToolModeNormal, func(ToolConsent) ToolDecision {
			asked++
			return ToolRefused
		}); err == nil || asked != 1 {
			t.Fatalf("normal %s : err=%v asked=%d", tc.tool.Name, err, asked)
		}
		// En mode YOLO, l’accès hors dossier aboutit sans confirmation.
		asked = 0
		got, err := runScopedTestMode(t, tc.tool, tc.args, ToolModeYOLO, func(ToolConsent) ToolDecision {
			asked++
			return ToolRefused
		})
		if err != nil || asked != 0 || !strings.Contains(got, tc.want) {
			t.Fatalf("YOLO %s : err=%v asked=%d got=%q", tc.tool.Name, err, asked, got)
		}
	}

	// Lot de lectures mêlant dossier de lancement et cible extérieure en YOLO.
	selection, err := SelectTools([]Tool{readDefinition()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	extArgs, _ := json.Marshal(map[string]any{"path": filepath.Join(outside, "cree.txt")})
	var outputs []string
	sends := 0
	p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
		InferenceDispatched(ctx)
		sends++
		if sends == 1 {
			return Usage{}, &ToolRequests{Calls: []ToolCall{
				{CallID: "c1", Name: readName, Arguments: `{"path":"local.txt"}`},
				{CallID: "c2", Name: readName, Arguments: string(extArgs)},
			}}
		}
		for _, ex := range prompt.Messages[1].Batch.Exchanges {
			outputs = append(outputs, ex.Output)
		}
		_, err := io.WriteString(out, "Fait.")
		return Usage{}, err
	})
	asked := 0
	if _, err := NewFromCatalog(p, "fictif").AskWithTools(t.Context(), NewConversation(), "Lot", io.Discard, selection, ToolHooks{
		Mode: ToolModeYOLO,
		Approve: func(ToolConsent) ToolDecision {
			asked++
			return ToolRefused
		},
	}); err != nil || asked != 0 || len(outputs) != 2 || !strings.Contains(outputs[0], "TEMOIN_LOCAL") || !strings.Contains(outputs[1], "NEUF") {
		t.Fatalf("lot YOLO : err=%v asked=%d outputs=%v", err, asked, outputs)
	}
}

func TestYOLOPreservesAgentIgnoreExclusionsInsideAndOutside(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	launch := filepath.Join(parent, "projet")
	outside := filepath.Join(parent, "voisin")
	for _, dir := range []string{launch, filepath.Join(launch, "ferme"), outside} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(launch)
	writeReadFile(t, ".agentignore", "secret.txt\nferme/\n")
	writeReadFile(t, "visible.txt", "TEMOIN_VISIBLE\n")
	writeReadFile(t, "secret.txt", "SECRET_INTERNE\n")
	writeReadFile(t, "ferme/cache.txt", "SECRET_FERME\n")
	writeReadFile(t, filepath.Join(outside, ".agentignore"), "secret.txt\n")
	writeReadFile(t, filepath.Join(outside, "visible.txt"), "EXTERNE_VISIBLE\n")
	writeReadFile(t, filepath.Join(outside, "secret.txt"), "SECRET_EXTERNE\n")

	// grep dans "." et dans le dossier extérieur saute les fichiers exclus sans divulguer leur contenu.
	for _, start := range []string{".", outside} {
		got, err := runScopedTestMode(t, grepDefinition(), map[string]any{"path": start, "pattern": "SECRET"}, ToolModeYOLO, nil)
		if err != nil || got != grepEmpty {
			t.Fatalf("grep YOLO %q a divulgué des secrets : %q / %v", start, got, err)
		}
	}

	// Un accès explicite à un fichier exclu ou à .agentignore (interne ou externe) exige toujours un accord.
	blocked := []struct {
		name       string
		tool       Tool
		args       map[string]any
		ignoreRule bool
	}{
		{"read interne exclu", readDefinition(), map[string]any{"path": "secret.txt"}, false},
		{"edit interne exclu", editDefinition(), map[string]any{"path": "secret.txt", "old_text": "SECRET_INTERNE", "new_text": "X"}, false},
		{"write interne exclu", writeDefinition(), map[string]any{"path": "secret.txt", "operation": writeReplace, "content": "X"}, false},
		{"grep dossier exclu", grepDefinition(), map[string]any{"path": "ferme", "pattern": "SECRET"}, false},
		{"edit .agentignore interne", editDefinition(), map[string]any{"path": ".agentignore", "old_text": "secret.txt", "new_text": ""}, true},
		{"write .AGENTIGNORE interne", writeDefinition(), map[string]any{"path": ".AGENTIGNORE", "operation": writeReplace, "content": ""}, true},
		{"read externe exclu", readDefinition(), map[string]any{"path": filepath.Join(outside, "secret.txt")}, false},
		{"edit externe exclu", editDefinition(), map[string]any{"path": filepath.Join(outside, "secret.txt"), "old_text": "SECRET_EXTERNE", "new_text": "X"}, false},
		{"write externe exclu", writeDefinition(), map[string]any{"path": filepath.Join(outside, "secret.txt"), "operation": writeReplace, "content": "X"}, false},
		{"edit .agentignore externe", editDefinition(), map[string]any{"path": filepath.Join(outside, ".agentignore"), "old_text": "secret.txt", "new_text": ""}, true},
	}

	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := runScopedTestMode(t, tc.tool, tc.args, ToolModeYOLO, nil); err == nil || got != "" {
				t.Fatalf("YOLO sans Approve a autorisé %s : %q / %v", tc.name, got, err)
			}
			asked := 0
			if got, err := runScopedTestMode(t, tc.tool, tc.args, ToolModeYOLO, func(c ToolConsent) ToolDecision {
				asked++
				if tc.ignoreRule && !c.Scope.IgnoreRule || !tc.ignoreRule && !c.Scope.Ignored {
					t.Errorf("motif de consentement inattendu : %+v", c.Scope)
				}
				return ToolRefused
			}); err == nil || got != "" || asked != 1 {
				t.Fatalf("YOLO avec refus a contourné .agentignore : asked=%d got=%q err=%v", asked, got, err)
			}
		})
	}

	// Un .agentignore illisible bloque sans proposer d’accord, même en YOLO.
	writeReadFile(t, ".agentignore", "# invalide \xff\n")
	asked := false
	if _, err := runScopedTestMode(t, readDefinition(), map[string]any{"path": "visible.txt"}, ToolModeYOLO, func(ToolConsent) ToolDecision {
		asked = true
		return ToolApproved
	}); !errors.Is(err, errReadIgnoreRules) || asked {
		t.Fatalf(".agentignore illisible en YOLO : err=%v asked=%v", err, asked)
	}
}
