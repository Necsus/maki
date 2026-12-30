package ui

import (
	"context"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/pricing"
)

func TestNormalizeUsageSharedRules(t *testing.T) {
	i := func(value int) *int { return &value }
	for _, tc := range []struct {
		name                                 string
		usage                                agent.Usage
		input, output, read, write, uncached string
		rate, pricingInput                   string
		invalid                              bool
	}{
		{
			name:  "complets",
			usage: agent.Usage{Input: i(1000), Cached: i(500), CacheWrite: i(200), Output: i(100)},
			input: "1000", output: "100", read: "500", write: "200", uncached: "300", rate: "50.0%", pricingInput: "1000",
		},
		{
			name:  "Chat Completions sans écriture",
			usage: agent.Usage{Input: i(1000), Cached: i(500), Output: i(100)},
			input: "1000", output: "100", read: "500", write: "—", uncached: "500", rate: "50.0%", pricingInput: "1000",
		},
		{
			name:  "absents",
			usage: agent.Usage{},
			input: "—", output: "—", read: "—", write: "—", uncached: "—", rate: "—", pricingInput: "—",
		},
		{
			name:  "zéros déclarés",
			usage: agent.Usage{Input: i(1000), Cached: i(0), CacheWrite: i(0), Output: i(0)},
			input: "1000", output: "0", read: "0", write: "0", uncached: "1000", rate: "0.0%", pricingInput: "1000",
		},
		{
			name:  "Messages ventilé",
			usage: agent.Usage{Input: i(1000), Uncached: i(300), Cached: i(500), CacheWrite: i(200), Output: i(100)},
			input: "1000", output: "100", read: "500", write: "200", uncached: "300", rate: "50.0%", pricingInput: "1000",
		},
		{
			name:  "Messages incomplet",
			usage: agent.Usage{Input: i(800), Uncached: i(300), Cached: i(500), Output: i(100)},
			input: "800", output: "100", read: "500", write: "—", uncached: "300", rate: "—", pricingInput: "—",
		},
		{
			name:  "compteurs incohérents",
			usage: agent.Usage{Input: i(1000), Cached: i(600), CacheWrite: i(500), Output: i(100)},
			input: "1000", output: "100", read: "600", write: "500", uncached: "—", rate: "—", pricingInput: "—", invalid: true,
		},
		{
			name:  "négatifs ignorés",
			usage: agent.Usage{Input: i(-1), Cached: i(-2), Output: i(5)},
			input: "—", output: "5", read: "—", write: "—", uncached: "—", rate: "—", pricingInput: "—",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeUsage(tc.usage)
			if count(got.input) != tc.input || count(got.output) != tc.output ||
				count(got.cacheRead) != tc.read || count(got.cacheWrite) != tc.write ||
				count(got.uncached) != tc.uncached || cacheRateText(got.cacheRate) != tc.rate ||
				count(got.pricingInput) != tc.pricingInput || got.invalid != tc.invalid {
				t.Fatalf("normalisation : %+v (entrée %s, sortie %s, lecture %s, écriture %s, hors cache %s, taux %s, seuil %s, invalide %v)",
					got, count(got.input), count(got.output), count(got.cacheRead), count(got.cacheWrite),
					count(got.uncached), cacheRateText(got.cacheRate), count(got.pricingInput), got.invalid)
			}
		})
	}
}

func TestCostSharesMissingCacheWriteRules(t *testing.T) {
	i := func(value int) *int { return &value }
	withoutWrite := pricing.Decode([]byte(`{"text":{"input":{"price":2,"cache":{"read":0.4}},"output":{"price":8}}}`), "fictif", "2026-01-02", "", false)
	entry := priceInference(agent.Usage{Input: i(1000), Cached: i(500), Output: i(100)}, withoutWrite, false)
	if entry.partial || entry.counts[pricing.Write] != nil || entry.amounts[pricing.Write] != nil {
		t.Fatalf("écriture absente assimilée à zéro : %+v", entry)
	}
	var total costTotal
	total.add(entry)
	assertUSD(t, total.amount, 0.002)
	if entry.saving == nil {
		t.Fatal("économie sur lecture absente")
	}
	assertUSD(t, *entry.saving, 0.0008)

	var session sessionCost
	session.add(costRoute{"copilot", "fictif"}, agent.Inference{Usage: agent.Usage{Input: i(1000), Cached: i(500), Output: i(100)}, Tariff: withoutWrite})
	detail := session.detail()
	if strings.Contains(detail, "Cache write: 0") || !strings.Contains(detail, "Cache write: — tokens · —") {
		t.Fatalf("écriture absente affichée comme zéro :\n%s", detail)
	}
}

func TestStructuredPromptSizes(t *testing.T) {
	conversation := agent.NewConversation()
	conversation.Files = agent.InstructionFiles{Global: agent.InstructionFile{Text: "consigne é", Status: "active"}}
	conversation.Messages = []agent.Message{
		{Role: "user", Content: "é漢"},
		{Role: "assistant", Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{{
			Call:   agent.ToolCall{Name: "read", Arguments: `{"path":"é"}`},
			Output: "résultat 漢",
		}}}},
	}
	tools := []agent.ToolDefinition{{
		Name:        "read",
		Description: "Lire é",
		Parameters: map[string]agent.ToolParameter{
			"path":  {Type: "string", Description: "chemin"},
			"limit": {Type: "integer"},
		},
	}}
	prompt := conversation.NextPrompt(tools)
	sizes := structuredPromptSizes(conversation, tools)
	if sizes.instructions != len(prompt.Instructions) || sizes.instructions <= len(agent.SystemInstructions) {
		t.Fatalf("octets des instructions : %d", sizes.instructions)
	}
	raw, err := json.Marshal(tools)
	if err != nil {
		t.Fatal(err)
	}
	if sizes.tools != len(raw) || !strings.Contains(string(raw), `"limit"`) ||
		strings.Index(string(raw), `"limit"`) > strings.Index(string(raw), `"path"`) {
		t.Fatalf("octets des outils : %d (%s)", sizes.tools, raw)
	}
	expectedMessages := len("é漢") + len("read") + len(`{"path":"é"}`) + len("résultat 漢")
	if sizes.messages != expectedMessages {
		t.Fatalf("octets des messages : %d, attendu %d", sizes.messages, expectedMessages)
	}
	if sizes.messages == len([]rune("é漢"))+len("read")+len(`{"path":"é"}`)+len("résultat 漢") {
		t.Fatal("les octets UTF-8 ont été comptés comme des runes")
	}
	if empty := structuredPromptSizes(conversation, nil); empty.tools != 0 {
		t.Fatalf("aucun outil proposé : %d octets", empty.tools)
	}
}

func TestStatsContextSessionPeakClearAndNoSideEffects(t *testing.T) {
	clock := newStatsClock()
	provider := &statsProvider{scripts: []statsScript{
		func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			_, err := io.WriteString(out, "Réponse longue")
			return statsUsage(1000, 100, 0), err
		},
		func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			_, err := io.WriteString(out, "Résumé.")
			return statsUsage(500, 50, 0), err
		},
		func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			_, err := io.WriteString(out, "Réponse courte")
			return statsUsage(200, 20, 0), err
		},
	}}
	m, provider := newStatsTUI(t, clock, provider, nil, "")
	finishModelTurn(t, m, "Long tour")
	before := m.conversation
	messages, requests := append([]agent.Message(nil), before.Messages...), len(provider.requests)
	costDetail := m.cost.detail()
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Current occupancy: 1100 tokens · Window: 65536 · Usage: 1.7% · Estimated remaining: 64436",
		"Peak occupancy: 1100 tokens",
		"Last inference",
		"  Input: 1000   Output: 100",
		"  Cache read: 0   Cache write: —   Uncached input: 1000",
		"  Cache rate: 0.0%",
		"Session total · Inferences: 1",
		"  Input: 1000   Output: 100",
		"  Missing counts · input: 0 · output: 0 · cache read: 0 · cache write: 1 · uncached: 0",
		"Structured prompt bytes (agent.Prompt, before protocol encoding)",
		"  Instructions: " + strconv.Itoa(len(agent.SystemInstructions)) + " bytes   Tools: 0 bytes   Messages: " + strconv.Itoa(len("Long tour")+len("Réponse longue")) + " bytes",
		"Turn total · Inferences: 1 · Input: 1000 (cache 0) · Output: 100",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent de /stats :\n%s", want, m.inspection)
		}
	}
	for _, forbidden := range []string{"Long tour", "Réponse longue"} {
		if strings.Contains(m.inspection, forbidden) {
			t.Fatalf("contenu dans /stats : %q", forbidden)
		}
	}
	if len(provider.requests) != requests || m.conversation != before || len(m.conversation.Messages) != len(messages) || m.cost.detail() != costDetail {
		t.Fatal("/stats a modifié le contexte, les compteurs ou émis une requête")
	}
	key(m, tea.KeyEsc)

	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Current occupancy: —",
		"Peak occupancy: 1100 tokens",
		"Session total · Inferences: 2",
		"Turn total · Inferences: 1 · Input: 1000 (cache 0) · Output: 100",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent après compactage :\n%s", want, m.inspection)
		}
	}
	if strings.Contains(m.inspection, "Current occupancy: 1100") || strings.Contains(m.inspection, "Inference 2") {
		t.Fatalf("compactage confondu avec un tour :\n%s", m.inspection)
	}
	key(m, tea.KeyEsc)

	finishModelTurn(t, m, "Court")
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Current occupancy: 220 tokens · Window: 65536 · Usage: 0.3% · Estimated remaining: 65316",
		"Peak occupancy: 1100 tokens",
		"  Input: 200   Output: 20",
		"Session total · Inferences: 3",
		"  Input: 1700   Output: 170",
		"Turn total · Inferences: 1 · Input: 200 (cache 0) · Output: 20",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent après tour court :\n%s", want, m.inspection)
		}
	}
	key(m, tea.KeyEsc)

	submitModelTest(m, "/clear")
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Current occupancy: —",
		"Peak occupancy: —",
		"  Input: —   Output: —",
		"  Cache read: —   Cache write: —   Uncached input: —",
		"Session total · Inferences: 3",
		"  Input: 1700   Output: 170",
		"  Cache read: 0   Cache write: —   Uncached input: 1700",
		"Missing counts · input: 0 · output: 0 · cache read: 0 · cache write: 3 · uncached: 0",
		"No turn recorded since startup.",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent après /clear :\n%s", want, m.inspection)
		}
	}
	if len(provider.requests) != 3 {
		t.Fatalf("/clear ou /stats a émis une requête : %d", len(provider.requests))
	}
}

func TestStatsSnapshotPresentAbsentCountersAndNarrowView(t *testing.T) {
	i := func(value int) *int { return &value }
	chat := agent.Inference{Confirmed: true, Usage: agent.Usage{Input: i(1000), Cached: i(500), Output: i(100)}}
	report := &agent.TurnReport{Stop: agent.StopComplete, Steps: []agent.TurnStep{{Inference: &chat}}}
	var usage usageTotal
	usage.add(chat.Usage)
	usage.add(agent.Usage{Input: i(1000), Uncached: i(300), Cached: i(500), CacheWrite: i(200), Output: i(100)})
	snapshot := statsSnapshot{
		turns:    sessionStats{attempt: report, success: report, peakOccupied: i(13200)},
		usage:    usage,
		estimate: &agent.Estimate{Occupied: i(13200), Window: i(10000)},
		prompt:   promptSizes{instructions: 12, tools: 34, messages: 56},
	}
	detail := snapshot.detail()
	for _, want := range []string{
		"Current occupancy: 13200 tokens · Window: 10000 · Usage: 132.0% · Estimated overflow: 3200",
		"Peak occupancy: 13200 tokens",
		"Last inference",
		"  Input: 1000   Output: 100",
		"  Cache read: 500   Cache write: —   Uncached input: 500",
		"  Cache rate: 50.0%",
		"Session total · Inferences: 2",
		"  Input: 2000   Output: 200",
		"  Cache read: 1000   Cache write: 200   Uncached input: 800",
		"Missing counts · input: 0 · output: 0 · cache read: 0 · cache write: 1 · uncached: 0",
		"  Instructions: 12 bytes   Tools: 34 bytes   Messages: 56 bytes",
	} {
		if !strings.Contains(detail, want) {
			t.Fatalf("%q absent :\n%s", want, detail)
		}
	}

	empty := statsSnapshot{}.detail()
	for _, want := range []string{
		"Current occupancy: — · Window: — · Usage: — · Estimated remaining: —",
		"Peak occupancy: —",
		"  Input: —   Output: —",
		"  Cache read: —   Cache write: —   Uncached input: —",
		"  Cache rate: —",
		"Session total · Inferences: 0",
		"  Instructions: 0 bytes   Tools: 0 bytes   Messages: 0 bytes",
	} {
		if !strings.Contains(empty, want) {
			t.Fatalf("%q absent :\n%s", want, empty)
		}
	}

	plain := newPalette(false).statsView(detail, 32)
	if strings.Contains(plain, "\x1b") {
		t.Fatalf("couleur sans palette : %q", plain)
	}
	for _, line := range strings.Split(plain, "\n") {
		if ansi.StringWidth(line) > 32 {
			t.Fatalf("ligne trop large (%d) : %q", ansi.StringWidth(line), line)
		}
	}
	for _, want := range []string{"Current occupancy:", "Peak occupancy:", "Session total", "Structured prompt bytes", "Cache write:"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("%q absent en largeur étroite :\n%s", want, plain)
		}
	}
	if !strings.Contains(plain, "—") {
		t.Fatalf("valeurs absentes illisibles en largeur étroite :\n%s", plain)
	}
	color := palette{command: tint("35"), green: tint("32"), blue: tint("34"), yellow: tint("33"), red: tint("31"), gray: tint("90"), rule: tint("90")}
	colored := color.statsView(detail, 80)
	if ansi.Strip(colored) != newPalette(false).statsView(detail, 80) {
		t.Fatalf("la couleur modifie le texte :\n%s", colored)
	}
	if !strings.Contains(colored, "\x1b[35mSession total") {
		t.Fatalf("titre non coloré : %q", colored)
	}
}
