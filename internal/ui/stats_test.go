package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

func TestStatsFormattingMissingValuesAndThroughput(t *testing.T) {
	d := func(value time.Duration) *time.Duration { return &value }
	i := func(value int) *int { return &value }
	confirmed := agent.Inference{
		Usage:     agent.Usage{Input: i(1200), Output: i(80), Cached: i(600)},
		Confirmed: true,
		FirstText: d(300 * time.Millisecond),
		Duration:  d(2 * time.Second),
	}
	noText := agent.Inference{
		Usage:     agent.Usage{Input: i(600), Output: i(80)},
		Confirmed: true,
		Duration:  d(2 * time.Second),
	}
	interrupted := agent.Inference{
		Usage:     agent.Usage{Input: i(300), Output: i(10)},
		Confirmed: false,
		FirstText: d(300 * time.Millisecond),
	}
	zeroDuration := agent.Inference{
		Usage:     agent.Usage{Input: i(100), Output: i(5)},
		Confirmed: true,
		FirstText: d(0),
		Duration:  d(0),
	}
	zeroOutput := agent.Inference{
		Usage:     agent.Usage{Input: i(100), Output: i(0)},
		Confirmed: true,
		Duration:  d(time.Second),
	}
	missing := agent.Inference{Confirmed: true, Duration: d(time.Second)}

	if got := throughputText(&confirmed); got != "40.0 tokens/s" {
		t.Fatalf("débit : %q", got)
	}
	if got := throughputText(&noText); got != "40.0 tokens/s" {
		t.Fatalf("débit sans texte : %q", got)
	}
	if got := throughputText(&interrupted); got != "—" {
		t.Fatalf("débit interrompu : %q", got)
	}
	if got := throughputText(&zeroDuration); got != "—" {
		t.Fatalf("débit durée nulle : %q", got)
	}
	if got := throughputText(&zeroOutput); got != "0.0 tokens/s" {
		t.Fatalf("débit sortie nulle : %q", got)
	}
	if got := throughputText(&missing); got != "—" {
		t.Fatalf("débit compteur absent : %q", got)
	}
	if got := durationText(nil); got != "—" {
		t.Fatalf("durée absente : %q", got)
	}
	if got := durationText(d(1500 * time.Microsecond)); got != "2 ms" {
		t.Fatalf("arrondi ms : %q", got)
	}

	report := &agent.TurnReport{Stop: agent.StopComplete, Steps: []agent.TurnStep{
		{Inference: &confirmed},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleAutomatic, Outcome: agent.ToolOutcomeSucceeded,
			Execution: d(3 * time.Millisecond), ResultBytes: 2, Truncated: true, Delivery: agent.DeliveryConfirmed}},
		{Inference: &noText},
		{Inference: &missing},
	}}
	stats := sessionStats{attempt: report, success: report}
	text := stats.detail()
	for _, want := range []string{
		"Last attempt", "Last successful turn",
		"Inference 1 · confirmed · duration 2000 ms · first text 300 ms · throughput 40.0 tokens/s",
		"Inference 2 · confirmed · duration 2000 ms · first text — · throughput 40.0 tokens/s",
		"Inference 3 · confirmed · duration 1000 ms · first text — · throughput —",
		"Tool: read", "Rule: automatic", "Approval wait: — (not applicable)", "Execution: 3 ms",
		"Result: sent (2 bytes, truncated, confirmed)",
		"Stop: final answer",
		"Turn total · Inferences: 3 · Input: 1800 (cache 600) · Output: 160",
		"Missing data · input: 1 · cache: 2 · output: 1",
		"Context after last inference: —",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q absent :\n%s", want, text)
		}
	}
	if strings.Contains(text, "Input: 2100") {
		t.Fatalf("cache additionné à l’entrée :\n%s", text)
	}

	other := sessionStats{attempt: &agent.TurnReport{Stop: agent.StopInterrupted, Steps: []agent.TurnStep{
		{Inference: &interrupted}, {Inference: &zeroDuration}, {Inference: &zeroOutput},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleRefused, Outcome: agent.ToolOutcomeNotExecuted, Delivery: agent.DeliveryNotSent}},
	}}}
	otherText := other.detail()
	for _, want := range []string{
		"No successful turn since startup.",
		"Inference 1 · incomplete · duration — · first text 300 ms · throughput —",
		"Inference 2 · confirmed · duration 0 ms · first text 0 ms · throughput —",
		"Inference 3 · confirmed · duration 1000 ms · first text — · throughput 0.0 tokens/s",
		"Tool: read", "Rule: refused", "Execution: none", "Result: not sent", "Stop: interrupted",
	} {
		if !strings.Contains(otherText, want) {
			t.Fatalf("%q absent :\n%s", want, otherText)
		}
	}
}

func TestStatsRendersResultStatesAndRules(t *testing.T) {
	d := func(value time.Duration) *time.Duration { return &value }
	report := &agent.TurnReport{Stop: agent.StopProviderErrorAfterExecution, Steps: []agent.TurnStep{
		{Inference: &agent.Inference{Confirmed: true, Duration: d(time.Second), Usage: agent.Usage{Input: new(int), Output: new(int), Cached: new(int)}}},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleAutomatic, Outcome: agent.ToolOutcomeSucceeded,
			Execution: d(time.Millisecond), ResultBytes: 0, ResultEmpty: true, Delivery: agent.DeliveryConfirmed}},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleAutomatic, Outcome: agent.ToolOutcomeSucceeded,
			Execution: d(time.Millisecond), ResultBytes: 4, Delivery: agent.DeliveryUnconfirmed}},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleAutomatic, Outcome: agent.ToolOutcomeSucceeded,
			Execution: d(time.Millisecond), ResultBytes: 0, ResultEmpty: true, Delivery: agent.DeliveryNotSent}},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleNotEvaluated, Outcome: agent.ToolOutcomeNotExecuted, Delivery: agent.DeliveryNotSent}},
		{Tool: &agent.ToolRecord{Name: "read", Rule: agent.ToolRuleAutomatic, Outcome: agent.ToolOutcomeFailed,
			Execution: d(time.Millisecond), Delivery: agent.DeliveryNotSent}},
	}}
	stats := sessionStats{attempt: report}
	text := stats.detail()
	for _, want := range []string{
		"Result: sent (0 bytes, empty, confirmed)",
		"Result: delivery unconfirmed (4 bytes prepared)",
		"Rule: not evaluated", "Execution: none", "Result: not sent",
		"Rule: automatic", "Execution: failed locally (1 ms)",
		"Stop: provider error after execution",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q absent :\n%s", want, text)
		}
	}
	if strings.Contains(text, "Result: delivery unconfirmed (0 bytes prepared, empty)") ||
		strings.Count(text, "Result: not sent") != 3 {
		t.Fatalf("distinction résultat vide et absence d'envoi :\n%s", text)
	}
}

func TestStatsViewHierarchyAndNoColor(t *testing.T) {
	d := func(value time.Duration) *time.Duration { return &value }
	i := func(value int) *int { return &value }
	report := &agent.TurnReport{Stop: agent.StopComplete, Steps: []agent.TurnStep{
		{Inference: &agent.Inference{Confirmed: true, Duration: d(time.Second), FirstText: d(300 * time.Millisecond), Usage: agent.Usage{Input: i(1200), Output: i(80), Cached: i(600)}}},
		{Tool: &agent.ToolRecord{Name: "powershell", Rule: agent.ToolRuleApprovalOnce, Outcome: agent.ToolOutcomeSucceeded,
			ApprovalWait: d(2 * time.Second), Execution: d(350 * time.Millisecond), ResultBytes: 12, Delivery: agent.DeliveryConfirmed}},
	}}
	refused := &agent.TurnReport{Stop: agent.StopProviderErrorAfterExecution, Steps: []agent.TurnStep{
		{Tool: &agent.ToolRecord{Name: "powershell", Rule: agent.ToolRuleRefused, Outcome: agent.ToolOutcomeNotExecuted, Delivery: agent.DeliveryNotSent}},
		{Tool: &agent.ToolRecord{Name: "powershell", Rule: agent.ToolRuleYOLO, Outcome: agent.ToolOutcomeFailed, Execution: d(time.Millisecond), Delivery: agent.DeliveryNotSent}},
	}}
	detail := (&sessionStats{attempt: refused, success: report}).detail()

	plain := newPalette(false).statsView(detail, 80)
	for _, want := range []string{
		"│ Rule: approved once", "│ Approval wait: 2000 ms", "│ Execution: 350 ms",
		"│ Result: sent (12 bytes, confirmed)", "│ Rule: refused", "│ Result: not sent",
		"│ Execution: failed locally (1 ms)", "│ Rule: YOLO", "Stop: provider error after execution",
		strings.Repeat("─", 80),
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("%q absent :\n%s", want, plain)
		}
	}

	narrow := newPalette(false).statsView(detail, 32)
	if strings.Contains(narrow, "\x1b") {
		t.Fatalf("couleur sans palette : %q", narrow)
	}
	for _, line := range strings.Split(narrow, "\n") {
		if ansi.StringWidth(line) > 32 {
			t.Fatalf("ligne trop large (%d) : %q", ansi.StringWidth(line), line)
		}
	}
	if !strings.Contains(narrow, "│ Rule: refused") {
		t.Fatalf("barre absente :\n%s", narrow)
	}

	color := palette{command: tint("35"), green: tint("32"), blue: tint("34"), yellow: tint("33"), red: tint("31"), gray: tint("90"), rule: tint("90")}
	colored := color.statsView(detail, 80)
	if ansi.Strip(colored) != plain {
		t.Fatalf("la couleur modifie le texte :\n%s\n---\n%s", colored, plain)
	}
	for _, want := range []string{
		"\x1b[32mconfirmed\x1b[0m", "\x1b[34mRule: approved once\x1b[0m",
		"\x1b[31mRule: refused\x1b[0m", "\x1b[33mRule: YOLO\x1b[0m",
		"\x1b[31mStop: provider error after execution\x1b[0m",
	} {
		if !strings.Contains(colored, want) {
			t.Fatalf("%q absent :\n%s", want, colored)
		}
	}
}

func TestStatsCommandLocalAndNoRequests(t *testing.T) {
	backend := &modelBackend{models: []string{"first"}}
	m := selectionTestTUI(t, "ollama", backend)
	submitModelTest(m, "/stats")
	if m.turn != nil || len(backend.requests) != 0 || !strings.Contains(m.inspection, "No turn recorded since startup.") {
		t.Fatalf("vue initiale : %s (%d requêtes)", m.inspection, len(backend.requests))
	}
	found := false
	for _, command := range localCommands {
		if command.name == "/stats" {
			found = true
		}
	}
	if !found {
		t.Fatal("/stats absent du menu")
	}
	if cmd, ok := makiOnlyCommand("/stats"); !ok || cmd != "/stats" {
		t.Fatal("commande non interceptée sous Antigravity")
	}
	finishModelTurn(t, m, "Question")
	submitModelTest(m, "/stats")
	if len(backend.requests) != 1 || !strings.Contains(m.inspection, "Inference 1 · confirmed") ||
		!strings.Contains(m.inspection, "Input: 42   Output: 8") || !strings.Contains(m.inspection, "Stop: final answer") {
		t.Fatalf("après tour : %s", m.inspection)
	}
	submitModelTest(m, "/clear")
	submitModelTest(m, "/stats")
	if len(backend.requests) != 1 || !strings.Contains(m.inspection, "No turn recorded since startup.") ||
		strings.Contains(m.inspection, "Inference 1") {
		t.Fatalf("après /clear : %s", m.inspection)
	}
}
