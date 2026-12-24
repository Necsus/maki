package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type fakeBashExecutor struct {
	run func(context.Context, BashRequest) (BashResult, error)
}

func (f fakeBashExecutor) Run(ctx context.Context, req BashRequest) (BashResult, error) {
	return f.run(ctx, req)
}

func TestBashArgumentValidation(t *testing.T) {
	tool := NewBashTool(fakeBashExecutor{run: func(context.Context, BashRequest) (BashResult, error) {
		return BashResult{Output: "ok\n"}, nil
	}}, "")
	if args := tool.parseArguments(`{"command":"echo ok"}`); args == nil || args["timeout"] != defaultBashTimeoutSec {
		t.Fatalf("défaut timeout manquant : %+v", args)
	}
	if args := tool.parseArguments(`{"command":"echo ok","timeout":12}`); args == nil || args["timeout"] != 12 {
		t.Fatalf("timeout explicite refusé : %+v", args)
	}
	for _, raw := range []string{
		`{}`, `{"command":123}`, `{"command":"echo ok","timeout":0}`,
		`{"command":"echo ok","timeout":301}`, `{"command":"echo ok","extra":true}`,
	} {
		if args := tool.parseArguments(raw); args != nil {
			t.Errorf("arguments invalides acceptés : %s", raw)
		}
	}
	for _, bad := range []string{"", "   \n\t ", "echo \x00", strings.Repeat("a", maxBashCommandBytes+1)} {
		if _, err := runBashTool(t.Context(), fakeBashExecutor{run: func(context.Context, BashRequest) (BashResult, error) {
			t.Fatal("ne doit pas exécuter une commande invalide")
			return BashResult{}, nil
		}}, map[string]any{"command": bad, "timeout": 10}); !errors.Is(err, errBashInvalidCommand) {
			t.Errorf("commande invalide %q : err=%v", bad[:min(len(bad), 20)], err)
		}
	}
}

func TestBashOutputBufferTailAndUTF8(t *testing.T) {
	t.Run("troncature par nombre de lignes", func(t *testing.T) {
		buf := newBashOutputBuffer(nil)
		for i := 1; i <= maxBashOutputLines+150; i++ {
			fmt.Fprintf(buf, "ligne-%04d\n", i)
		}
		got := buf.snapshot()
		if !got.Truncated || got.PartialLine || got.TotalLines != maxBashOutputLines+150 || got.KeptLines != maxBashOutputLines {
			t.Fatalf("troncature lignes : %+v", got)
		}
		if strings.Contains(got.Output, "ligne-0001") || !strings.Contains(got.Output, fmt.Sprintf("ligne-%04d", maxBashOutputLines+150)) {
			t.Fatal("la fin des lignes n’a pas été conservée")
		}
	})

	t.Run("ligne géante UTF-8 sans couper de rune", func(t *testing.T) {
		buf := newBashOutputBuffer(nil)
		// Écrire des fragments décalés sur des runes multi-octets ("é" = 2 octets, "€" = 3 octets).
		chunk := []byte(strings.Repeat("é€", 4096))
		for range 12 {
			_, _ = buf.Write(chunk[:7])
			_, _ = buf.Write(chunk[7:])
		}
		got := buf.snapshot()
		if !got.Truncated || !got.PartialLine || got.KeptBytes > maxBashOutputBytes || !utf8.ValidString(got.Output) {
			t.Fatalf("troncature UTF-8 invalide : truncated=%v partial=%v kept=%d valid=%v",
				got.Truncated, got.PartialLine, got.KeptBytes, utf8.ValidString(got.Output))
		}
	})

	t.Run("octets invalides et NUL neutralisés", func(t *testing.T) {
		buf := newBashOutputBuffer(nil)
		_, _ = buf.Write([]byte("avant\x00\xffaprès\n"))
		got := buf.snapshot()
		if !utf8.ValidString(got.Output) || strings.ContainsRune(got.Output, 0) || !strings.Contains(got.Output, "avant") || !strings.Contains(got.Output, "après") {
			t.Fatalf("sortie non assainie : %q", got.Output)
		}
	})
}

func TestBashTwoSuccessiveCommandsInOneTurn(t *testing.T) {
	var launches int
	var progressSeen []string
	tool := NewBashTool(fakeBashExecutor{run: func(_ context.Context, req BashRequest) (BashResult, error) {
		launches++
		if req.OnOutput != nil {
			req.OnOutput("progression-intermediaire")
		}
		if launches == 1 {
			if req.Timeout != 15*time.Second {
				t.Errorf("timeout 1 = %v", req.Timeout)
			}
			return BashResult{Output: "JETON_ETAPE_1\n"}, nil
		}
		return BashResult{Output: "ETAPE_2:" + req.Command + "\n"}, nil
	}}, "")
	selection, err := SelectTools([]Tool{tool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []Prompt
	p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
		InferenceDispatched(ctx)
		prompts = append(prompts, prompt)
		switch len(prompts) {
		case 1:
			return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: bashName, Arguments: `{"command":"echo JETON_ETAPE_1","timeout":15}`}}}
		case 2:
			return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c2", Name: bashName, Arguments: `{"command":"echo suite-JETON_ETAPE_1"}`}}}
		default:
			_, err := io.WriteString(out, "Terminé.")
			return Usage{}, err
		}
	})
	a := NewFromCatalog(p, "fictif")
	conv, err := a.AskWithTools(t.Context(), NewConversation(), "Deux commandes", io.Discard, selection, ToolHooks{
		Progress: func(tp ToolProgress) { progressSeen = append(progressSeen, tp.Output) },
	})
	if err != nil || launches != 2 || len(prompts) != 3 || len(progressSeen) != 2 {
		t.Fatalf("err=%v launches=%d prompts=%d progress=%v", err, launches, len(prompts), progressSeen)
	}
	// Aucun fragment de progression en double dans les requêtes envoyées au modèle.
	lastMsg := prompts[2].Messages
	if len(lastMsg) != 3 || lastMsg[1].Batch == nil || lastMsg[2].Batch == nil {
		t.Fatalf("historique inattendu : %+v", lastMsg)
	}
	out1 := lastMsg[1].Batch.Exchanges[0].Output
	out2 := lastMsg[2].Batch.Exchanges[0].Output
	if !strings.Contains(out1, "JETON_ETAPE_1") || strings.Contains(out1, "progression-intermediaire") ||
		!strings.Contains(out2, "ETAPE_2:echo suite-JETON_ETAPE_1") || len(conv.Messages) != 4 {
		t.Fatalf("résultats inattendus : %q / %q", out1, out2)
	}
}

func TestBashDisallowedInBatch(t *testing.T) {
	launches := 0
	tool := NewBashTool(fakeBashExecutor{run: func(context.Context, BashRequest) (BashResult, error) {
		launches++
		return BashResult{}, nil
	}}, "")
	selection, err := SelectTools([]Tool{tool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := loopProvider(func(ctx context.Context, _ Prompt, _ io.Writer) (Usage, error) {
		InferenceDispatched(ctx)
		return Usage{}, &ToolRequests{Calls: []ToolCall{
			{CallID: "c1", Name: bashName, Arguments: `{"command":"echo 1"}`},
			{CallID: "c2", Name: bashName, Arguments: `{"command":"echo 2"}`},
		}}
	})
	a := NewFromCatalog(p, "fictif")
	if _, err := a.AskWithTools(t.Context(), NewConversation(), "Lot", io.Discard, selection, ToolHooks{}); err == nil || launches != 0 {
		t.Fatalf("lot non bloqué : err=%v launches=%d", err, launches)
	}
}

func TestBashOutcomesAndNoReplay(t *testing.T) {
	for _, tc := range []struct {
		name           string
		result         BashResult
		runErr         error
		providerFail2  bool
		wantErr        bool
		wantInOutput   string
		wantSends      int
		wantContextKept bool
	}{
		{"code non nul", BashResult{Output: "err\n", ExitCode: 2, Outcome: BashCompleted}, nil, false, false, "exit code 2", 2, true},
		{"délai dépassé arrêté", BashResult{Output: "partiel\n", Outcome: BashTimedOut}, nil, false, false, "timed out after 5s (descendants stopped)", 2, true},
		{"délai dépassé arrêt incertain", BashResult{Outcome: BashTimedOut, StopUncertain: true}, nil, false, true, "", 1, false},
		{"interruption", BashResult{Outcome: BashInterrupted}, nil, false, true, "", 1, false},
		{"perte de confinement", BashResult{}, errBashSandboxUnavailable, false, true, "", 1, false},
		{"erreur fournisseur sans rejeu", BashResult{Output: "fait\n"}, nil, true, true, "", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			launches, sends := 0, 0
			tool := NewBashTool(fakeBashExecutor{run: func(context.Context, BashRequest) (BashResult, error) {
				launches++
				return tc.result, tc.runErr
			}}, "")
			selection, err := SelectTools([]Tool{tool}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var gotOutput string
			p := loopProvider(func(ctx context.Context, prompt Prompt, out io.Writer) (Usage, error) {
				InferenceDispatched(ctx)
				sends++
				if sends == 1 {
					return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: bashName, Arguments: `{"command":"test","timeout":5}`}}}
				}
				gotOutput = prompt.Messages[1].Batch.Exchanges[0].Output
				if tc.providerFail2 {
					return Usage{}, io.ErrUnexpectedEOF
				}
				_, err := io.WriteString(out, "OK")
				return Usage{}, err
			})
			a := NewFromCatalog(p, "fictif")
			conv, err := a.AskWithTools(t.Context(), NewConversation(), "Essai", io.Discard, selection, ToolHooks{})
			if (err != nil) != tc.wantErr || launches != 1 || sends != tc.wantSends {
				t.Fatalf("err=%v (wantErr=%v), launches=%d, sends=%d (want %d)", err, tc.wantErr, launches, sends, tc.wantSends)
			}
			if tc.wantInOutput != "" && !strings.Contains(gotOutput, tc.wantInOutput) {
				t.Fatalf("sortie %q sans %q", gotOutput, tc.wantInOutput)
			}
			if tc.wantContextKept && conv == nil || !tc.wantContextKept && conv != nil {
				t.Fatalf("contexte=%v, attendu conservé=%v", conv != nil, tc.wantContextKept)
			}
		})
	}
}

func TestBashUnavailableNeverOfferedEvenIfSelected(t *testing.T) {
	tool := NewBashTool(nil, "confinement indisponible")
	opt := bashName
	selection, err := SelectTools([]Tool{tool}, &opt)
	if err != nil {
		t.Fatal(err)
	}
	a := &Agent{}
	a.capabilities.Store(&ModelCapabilities{Tools: ToolsSupported})
	if defs := selection.Definitions(a); len(defs) != 0 {
		t.Fatalf("bash proposé sans confinement validé : %+v", defs)
	}
	status := selection.Status(a, "")
	if len(status) != 1 || !strings.Contains(status[0], "confinement indisponible") {
		t.Fatalf("motif local absent : %v", status)
	}
}

func TestBashGitignoreToSBPLTranslator(t *testing.T) {
	rules, err := parseReadIgnore(t.Context(), "*.txt\nferme/\n!ok.txt\n", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	subRules, err := parseReadIgnore(t.Context(), "local.env\n", len("sub")+1, nil)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := buildSeatbeltProfile(bashSandboxConfig{
		rootPath: "/private/tmp/proj",
		tempDir:  "/private/tmp/maki-tmp",
		ignoreFiles: []bashIgnoreFile{
			{dir: "", rules: rules},
			{dir: "sub", rules: subRules},
		},
		excludedDirs: []string{"ferme"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"(deny default)",
		"(deny network*)",
		`(subpath "/private/tmp/proj")`,
		`(deny file-write-unlink (regex #"^/[pP][rR][iI][vV][aA][tT][eE]/[tT][mM][pP]/[pP][rR][oO][jJ]/[sS][uU][bB]$"))`,
		`(deny file-write* (regex #"^/[pP][rR][iI][vV][aA][tT][eE]/[tT][mM][pP]/[pP][rR][oO][jJ](/[^/]+)*/\.[gG][iI][tT][iI][gG][nN][oO][rR][eE]$"))`,
		`(allow file-read* file-write* (regex #"^/private/tmp/proj(/[^/]+)*/ok\.txt$"))`,
	} {
		if !strings.Contains(profile, want) {
			t.Fatalf("%q absent du profil :\n%s", want, profile)
		}
	}
	// La règle de ré-interdiction du dossier exclu doit apparaître APRÈS la négation !ok.txt.
	allowIdx := strings.Index(profile, `ok\.txt$`)
	reDenyIdx := strings.LastIndex(profile, `[fF][eE][rR][mM][eE](/.*)?$`)
	if allowIdx < 0 || reDenyIdx <= allowIdx {
		t.Fatalf("un dossier exclu pourrait être rouvert par !ok.txt :\n%s", profile)
	}

	// Refus fermé sur négation de dossier et classe de caractères non-ASCII.
	for _, unsupported := range []string{"!ferme/\n", "caf[éè].txt\n"} {
		parsed, err := parseReadIgnore(t.Context(), unsupported, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := translateGitignoreToSBPL("/private/tmp/proj", []bashIgnoreFile{{rules: parsed}}, nil); !errors.Is(err, errBashIgnoreUnsupported) {
			t.Errorf("%q : erreur attendue %v, obtenu %v", unsupported, errBashIgnoreUnsupported, err)
		}
	}
}
