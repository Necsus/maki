package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

type statsClock struct{ now time.Time }

func newStatsClock() *statsClock              { return &statsClock{now: time.Unix(1000, 0)} }
func (c *statsClock) Now() time.Time          { return c.now }
func (c *statsClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

type statsScript func(context.Context, agent.Prompt, io.Writer) (agent.Usage, error)

type statsProvider struct {
	clock            *statsClock
	scripts          []statsScript
	requests         []agent.Prompt
	checks           int
	reasoningEfforts []agent.ReasoningEffort
	meta             func(context.Context, agent.Prompt)
}

func (p *statsProvider) CheckModel(context.Context, string) (agent.ModelCapabilities, error) {
	p.checks++
	return agent.ModelCapabilities{Tools: agent.ToolsSupported, StaticWindow: 65536, ReasoningEfforts: p.reasoningEfforts}, nil
}

func (p *statsProvider) Chat(ctx context.Context, _ string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	if p.meta != nil {
		p.meta(ctx, prompt)
	}
	index := len(p.requests)
	p.requests = append(p.requests, prompt)
	if index >= len(p.scripts) {
		return agent.Usage{}, errors.New("script épuisé")
	}
	return p.scripts[index](ctx, prompt, out)
}

func statsUsage(input, output, cached int) agent.Usage {
	var usage agent.Usage
	if input >= 0 {
		usage.Input = &input
	}
	if output >= 0 {
		usage.Output = &output
	}
	if cached >= 0 {
		usage.Cached = &cached
	}
	return usage
}

func statsTool(name string, params map[string]agent.ToolParameter, run func(context.Context, map[string]any, agent.ToolAuthorize) (string, error)) agent.Tool {
	return agent.Tool{
		ToolDefinition: agent.ToolDefinition{Name: name, Description: "outil synthétique " + name, Parameters: params},
		Run:            run,
	}
}

func newStatsTUI(t *testing.T, clock *statsClock, provider *statsProvider, tools []agent.Tool, option string) (*tui, *statsProvider) {
	t.Helper()
	t.Chdir(t.TempDir())
	if provider.clock == nil {
		provider.clock = clock
	}
	a, err := agent.New(t.Context(), provider, "test")
	if err != nil {
		t.Fatal(err)
	}
	selection, err := agent.SelectTools(tools, &option)
	if err != nil {
		t.Fatal(err)
	}
	ctx := agent.WithClock(t.Context(), clock.Now)
	m := newTUI(ctx, a, SessionInfo{Provider: "ollama", Model: "test", Tools: selection}, false)
	m.resize(100, 25)
	return m, provider
}

func statsFindReadTools(clock *statsClock) []agent.Tool {
	return []agent.Tool{
		statsTool("find", map[string]agent.ToolParameter{
			"path": {Type: "string"}, "pattern": {Type: "string"},
		}, func(context.Context, map[string]any, agent.ToolAuthorize) (string, error) {
			clock.Advance(12 * time.Millisecond)
			return "\"docs/fictif.txt\"\n", nil
		}),
		statsTool("read", map[string]agent.ToolParameter{
			"path": {Type: "string"},
		}, func(context.Context, map[string]any, agent.ToolAuthorize) (string, error) {
			clock.Advance(3 * time.Millisecond)
			return "extrait synthétique é\n", nil
		}),
	}
}

func TestStatsTimingDirectAnswerWithControlledClock(t *testing.T) {
	clock := newStatsClock()
	provider := &statsProvider{scripts: []statsScript{func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
		agent.InferenceDispatched(ctx)
		clock.Advance(300 * time.Millisecond)
		if _, err := io.WriteString(out, "Bonjour"); err != nil {
			return agent.Usage{}, err
		}
		clock.Advance(1700 * time.Millisecond)
		return statsUsage(1200, 80, 600), nil
	}}}
	m, _ := newStatsTUI(t, clock, provider, nil, "")
	finishModelTurn(t, m, "Question")
	submitModelTest(m, "/stats")
	t.Logf("/stats réponse directe :\n%s", m.inspection)
	for _, want := range []string{
		"Inference 1 · confirmed · duration 2000 ms · first text 300 ms · throughput 40.0 tokens/s",
		"Input: 1200   Output: 80",
		"Cached: 600   Cache rate: 50.0%   Uncached: 600",
		"Turn total · Inferences: 1 · Input: 1200 (cache 600) · Output: 80",
		"Context after last inference: 1280 tokens",
		"Stop: final answer",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent :\n%s", want, m.inspection)
		}
	}
	if len(provider.requests) != 1 {
		t.Fatalf("/stats a déclenché une requête : %d", len(provider.requests))
	}
}

func TestStatsToolTurnFindThenRead(t *testing.T) {
	clock := newStatsClock()
	provider := &statsProvider{scripts: []statsScript{
		func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			clock.Advance(500 * time.Millisecond)
			return statsUsage(100, 3, 0), &agent.ToolRequests{Calls: []agent.ToolCall{
				{CallID: "c1", Name: "find", Arguments: `{"path":".","pattern":"*.txt"}`},
			}}
		},
		func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			clock.Advance(700 * time.Millisecond)
			return statsUsage(300, 4, 100), &agent.ToolRequests{Calls: []agent.ToolCall{
				{CallID: "c2", Name: "read", Arguments: `{"path":"docs/fictif.txt"}`},
			}}
		},
		func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			clock.Advance(300 * time.Millisecond)
			if _, err := io.WriteString(out, "La réponse finale."); err != nil {
				return agent.Usage{}, err
			}
			clock.Advance(1700 * time.Millisecond)
			return statsUsage(600, 80, 200), nil
		},
	}}
	m, _ := newStatsTUI(t, clock, provider, statsFindReadTools(clock), "find,read")
	finishModelTurn(t, m, "Explore")
	if len(provider.requests) != 3 {
		t.Fatalf("inférences : %d", len(provider.requests))
	}
	submitModelTest(m, "/stats")
	t.Logf("/stats tour avec outils :\n%s", m.inspection)
	for _, want := range []string{
		"Inference 1 · confirmed · duration 500 ms · first text — · throughput 6.0 tokens/s",
		"Inference 2 · confirmed · duration 700 ms · first text — · throughput 5.7 tokens/s",
		"Inference 3 · confirmed · duration 2000 ms · first text 300 ms · throughput 40.0 tokens/s",
		"Tool: find",
		"Tool: read",
		"Rule: automatic",
		"Approval wait: — (not applicable)",
		"Execution: 12 ms",
		"Execution: 3 ms",
		"Result: sent (18 bytes, confirmed)",
		"Result: sent (24 bytes, confirmed)",
		"Turn total · Inferences: 3 · Input: 1000 (cache 300) · Output: 87",
		"Stop: final answer",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent :\n%s", want, m.inspection)
		}
	}
	attemptPart, successPart, found := strings.Cut(m.inspection, "Last successful turn")
	if !found || strings.Count(attemptPart, "Rule: automatic") != 2 || strings.Count(successPart, "Rule: automatic") != 2 {
		t.Fatalf("décisions :\n%s", m.inspection)
	}
	for _, forbidden := range []string{"docs/fictif.txt", "*.txt", "extrait synthétique"} {
		if strings.Contains(m.inspection, forbidden) {
			t.Fatalf("contenu dans /stats : %q\n%s", forbidden, m.inspection)
		}
	}
	if len(provider.requests) != 3 {
		t.Fatalf("/stats a déclenché une requête : %d", len(provider.requests))
	}
}

func TestStatsRefusalKeepsLastSuccessAndContext(t *testing.T) {
	clock := newStatsClock()
	find := statsTool("find", map[string]agent.ToolParameter{
		"path": {Type: "string"}, "pattern": {Type: "string"},
	}, func(ctx context.Context, _ map[string]any, authorize agent.ToolAuthorize) (string, error) {
		if err := authorize(agent.ToolConsent{Scope: agent.ToolScope{Tool: "find", Path: "/outside", Pattern: "*.txt", Outside: true}}); err != nil {
			return "", err
		}
		return "résultat", nil
	})
	provider := &statsProvider{scripts: []statsScript{
		func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			clock.Advance(120 * time.Millisecond)
			_, err := io.WriteString(out, "La réponse finale.")
			return statsUsage(20, 2, 0), err
		},
		func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			clock.Advance(80 * time.Millisecond)
			return statsUsage(30, 3, 0), &agent.ToolRequests{Calls: []agent.ToolCall{
				{CallID: "c1", Name: "find", Arguments: `{"path":"/outside","pattern":"*.txt"}`},
			}}
		},
	}}
	m, _ := newStatsTUI(t, clock, provider, []agent.Tool{find}, "find")
	finishModelTurn(t, m, "Tour réussi")
	previous := m.conversation
	submitModelTest(m, "Cherche dehors")
	awaitToolConsent(t, m, "find")
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	if len(provider.requests) != 2 || m.conversation != previous {
		t.Fatalf("refus : %d requêtes, contexte %v", len(provider.requests), m.conversation == previous)
	}
	submitModelTest(m, "/stats")
	attemptPart, successPart, found := strings.Cut(m.inspection, "Last successful turn")
	if !found || len(provider.requests) != 2 {
		t.Fatalf("sections :\n%s", m.inspection)
	}
	for _, want := range []string{
		"Last attempt", "Tool: find", "Rule: refused", "Approval wait:",
		"Execution: none", "Result: not sent", "Stop: approval refused",
	} {
		if !strings.Contains(attemptPart, want) {
			t.Fatalf("%q absent du dernier essai :\n%s", want, attemptPart)
		}
	}
	if strings.Contains(attemptPart, "/outside") || strings.Contains(attemptPart, "*.txt") {
		t.Fatalf("argument dans le bilan :\n%s", attemptPart)
	}
	for _, want := range []string{"Inference 1 · confirmed", "Stop: final answer", "Input: 20"} {
		if !strings.Contains(successPart, want) {
			t.Fatalf("%q absent du dernier succès :\n%s", want, successPart)
		}
	}
	if strings.Contains(successPart, "Tool:") || strings.Contains(successPart, "Inference 2") {
		t.Fatalf("tentative refusée mêlée au succès :\n%s", successPart)
	}
	submitModelTest(m, "/context")
	if !strings.Contains(m.inspection, "Tour réussi") || !strings.Contains(m.inspection, "La réponse finale.") {
		t.Fatalf("/context sans le succès :\n%s", m.inspection)
	}
}

func TestStatsApprovalOnceWaitAndYOLO(t *testing.T) {
	t.Run("accord ponctuel", func(t *testing.T) {
		clock := newStatsClock()
		tool := statsTool("find", map[string]agent.ToolParameter{
			"path": {Type: "string"}, "pattern": {Type: "string"},
		}, func(ctx context.Context, _ map[string]any, authorize agent.ToolAuthorize) (string, error) {
			if err := authorize(agent.ToolConsent{Scope: agent.ToolScope{Tool: "find", Path: "/outside", Outside: true}}); err != nil {
				return "", err
			}
			clock.Advance(9 * time.Millisecond)
			return "ok", nil
		})
		provider := &statsProvider{scripts: []statsScript{
			func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				clock.Advance(50 * time.Millisecond)
				return statsUsage(10, 2, 0), &agent.ToolRequests{Calls: []agent.ToolCall{
					{CallID: "c1", Name: "find", Arguments: `{"path":"/outside","pattern":"*.txt"}`},
				}}
			},
			func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				clock.Advance(50 * time.Millisecond)
				_, err := io.WriteString(out, "fini")
				return statsUsage(20, 2, 0), err
			},
		}}
		m, _ := newStatsTUI(t, clock, provider, []agent.Tool{tool}, "find")
		submitModelTest(m, "Cherche dehors")
		awaitToolConsent(t, m, "find")
		clock.Advance(1200 * time.Millisecond)
		key(m, tea.KeyCtrlY)
		finishToolTurnWithoutPrompt(t, m)
		submitModelTest(m, "/stats")
		for _, want := range []string{"Rule: approved once", "Approval wait: 12", "Execution: 9 ms", "Result: sent (2 bytes, confirmed)"} {
			if !strings.Contains(m.inspection, want) {
				t.Fatalf("%q absent :\n%s", want, m.inspection)
			}
		}
	})
	t.Run("YOLO", func(t *testing.T) {
		clock := newStatsClock()
		tool := statsTool("find", map[string]agent.ToolParameter{
			"path": {Type: "string"}, "pattern": {Type: "string"},
		}, func(ctx context.Context, _ map[string]any, authorize agent.ToolAuthorize) (string, error) {
			if err := authorize(agent.ToolConsent{Scope: agent.ToolScope{Tool: "find", Path: "/outside", Outside: true}}); err != nil {
				return "", err
			}
			clock.Advance(4 * time.Millisecond)
			return "ok", nil
		})
		provider := &statsProvider{scripts: []statsScript{
			func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				return statsUsage(10, 2, 0), &agent.ToolRequests{Calls: []agent.ToolCall{
					{CallID: "c1", Name: "find", Arguments: `{"path":"/outside","pattern":"*.txt"}`},
				}}
			},
			func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				_, err := io.WriteString(out, "fini")
				return statsUsage(20, 2, 0), err
			},
		}}
		m, _ := newStatsTUI(t, clock, provider, []agent.Tool{tool}, "find")
		submitModelTest(m, "/yolo")
		finishModelTurn(t, m, "Cherche")
		submitModelTest(m, "/stats")
		for _, want := range []string{"Rule: YOLO", "Approval wait: — (not applicable)", "Execution: 4 ms"} {
			if !strings.Contains(m.inspection, want) {
				t.Fatalf("%q absent :\n%s", want, m.inspection)
			}
		}
	})
}

func TestStatsCompactionClearAndNarrow(t *testing.T) {
	clock := newStatsClock()
	provider := &statsProvider{scripts: []statsScript{
		func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			clock.Advance(300 * time.Millisecond)
			_, err := io.WriteString(out, "La réponse finale.")
			return statsUsage(20, 2, 0), err
		},
		func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
			agent.InferenceDispatched(ctx)
			_, err := io.WriteString(out, "Résumé de l’essai.")
			return statsUsage(10, 1, 0), err
		},
	}}
	m, _ := newStatsTUI(t, clock, provider, nil, "")
	finishModelTurn(t, m, "Tour initial")
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	if len(provider.requests) != 2 {
		t.Fatalf("compactage : %d requêtes", len(provider.requests))
	}
	submitModelTest(m, "/stats")
	attemptPart, successPart, found := strings.Cut(m.inspection, "Last successful turn")
	if !found {
		t.Fatalf("sections :\n%s", m.inspection)
	}
	for _, part := range []string{attemptPart, successPart} {
		if !strings.Contains(part, "Inference 1 · confirmed") || !strings.Contains(part, "Stop: final answer") ||
			strings.Contains(part, "Inference 2") || strings.Contains(part, "Tool:") {
			t.Fatalf("bilan remplacé par le compactage :\n%s", m.inspection)
		}
	}
	submitModelTest(m, "/clear")
	submitModelTest(m, "/stats")
	if len(provider.requests) != 2 || !strings.Contains(m.inspection, "No turn recorded since startup.") {
		t.Fatalf("après /clear :\n%s", m.inspection)
	}
	// Un tour échoué ne remplace pas le dernier succès.
	provider.scripts = append(provider.scripts, func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
		agent.InferenceDispatched(ctx)
		return agent.Usage{}, errors.New("échec fournisseur")
	})
	finishModelTurn(t, m, "Essai en échec")
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Stop: provider error") || !strings.Contains(m.inspection, "No successful turn since startup.") {
		t.Fatalf("échec :\n%s", m.inspection)
	}
	// La vue reste lisible sans couleur et sur largeur étroite.
	m.styles = newPalette(false)
	m.resize(32, 12)
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Inference 1") || strings.Contains(m.inspection, "\x1b") {
		t.Fatalf("rendu étroit : %q", m.inspection)
	}
}
