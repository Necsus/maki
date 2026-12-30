package agent

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
)

type reasoningStubProvider struct {
	caps          ModelCapabilities
	catalogLevels []ReasoningEffort
	catalogKnown  bool
	checkOnPick   bool
	prompts       []Prompt
	chatFn        func(call int, prompt Prompt, out io.Writer) (Usage, error)
}

func (p *reasoningStubProvider) CheckModel(context.Context, string) (ModelCapabilities, error) {
	return p.caps, nil
}

func (p *reasoningStubProvider) KnownReasoningEfforts(string) ([]ReasoningEffort, bool) {
	return p.catalogLevels, p.catalogKnown
}

func (p *reasoningStubProvider) CheckModelOnPick() bool { return p.checkOnPick }

func (p *reasoningStubProvider) Chat(_ context.Context, _ string, prompt Prompt, out io.Writer) (Usage, error) {
	p.prompts = append(p.prompts, prompt)
	if p.chatFn != nil {
		return p.chatFn(len(p.prompts), prompt, out)
	}
	_, err := io.WriteString(out, "ok")
	return Usage{}, err
}

func TestNormalizeReasoningEfforts(t *testing.T) {
	got := NormalizeReasoningEfforts([]ReasoningEffort{
		ReasoningHigh, "unknown", ReasoningLow, ReasoningHigh, ReasoningDefault, ReasoningMinimal, ReasoningMax,
	})
	want := []ReasoningEffort{ReasoningMinimal, ReasoningLow, ReasoningHigh, ReasoningMax}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := NormalizeReasoningEfforts([]ReasoningEffort{"bogus", ""}); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
	if _, ok := ParseReasoningEffort("HIGH"); ok {
		t.Fatal("expected case-sensitive parsing")
	}
	if level, ok := ParseReasoningEffort("xhigh"); !ok || level != ReasoningXHigh || !level.IsEffortLevel() {
		t.Fatalf("unexpected parse result: %q, %v", level, ok)
	}
	if ReasoningOff.IsEffortLevel() || ReasoningOn.IsEffortLevel() {
		t.Fatal("off/on must not be treated as named effort levels")
	}
}

func TestAskWithToolsPreservesReasoningAcrossToolLoop(t *testing.T) {
	tool := Tool{
		ToolDefinition: ToolDefinition{
			Name:        "ping",
			Description: "test tool",
			Parameters:  map[string]ToolParameter{"value": {Type: "string"}},
		},
		Run: func(context.Context, map[string]any, ToolAuthorize) (string, error) {
			return "pong", nil
		},
	}
	opt := "ping"
	selection, err := SelectTools([]Tool{tool}, &opt)
	if err != nil {
		t.Fatal(err)
	}
	p := &reasoningStubProvider{
		caps: ModelCapabilities{
			Tools:            ToolsSupported,
			ReasoningEfforts: []ReasoningEffort{ReasoningLow, ReasoningHigh},
		},
		chatFn: func(call int, _ Prompt, out io.Writer) (Usage, error) {
			if call == 1 {
				return Usage{}, &ToolRequests{Calls: []ToolCall{{CallID: "c1", Name: "ping", Arguments: `{"value":"a"}`}}}
			}
			_, err := io.WriteString(out, "done")
			return Usage{}, err
		},
	}
	a := NewFromCatalog(p, "m1")
	conv, err := a.AskWithTools(t.Context(), NewConversation(), "question brute", io.Discard, selection, ToolHooks{Reasoning: ReasoningHigh})
	if err != nil || conv == nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(p.prompts) != 2 {
		t.Fatalf("expected 2 inferences, got %d", len(p.prompts))
	}
	for i, pr := range p.prompts {
		if pr.Reasoning != ReasoningHigh {
			t.Fatalf("inference %d reasoning = %q, want %q", i, pr.Reasoning, ReasoningHigh)
		}
		if pr.Messages[0].Content != "question brute" {
			t.Fatalf("question altered: %q", pr.Messages[0].Content)
		}
	}
}

func TestAskWithToolsReasoningDefaultUnknownAndNoRetry(t *testing.T) {
	t.Run("default sends no override", func(t *testing.T) {
		p := &reasoningStubProvider{caps: ModelCapabilities{ReasoningEfforts: []ReasoningEffort{ReasoningLow, ReasoningHigh}}}
		a := NewFromCatalog(p, "m1")
		if _, err := a.AskWithTools(t.Context(), NewConversation(), "hi", io.Discard, nil, ToolHooks{}); err != nil {
			t.Fatal(err)
		}
		if len(p.prompts) != 1 || p.prompts[0].Reasoning != ReasoningDefault {
			t.Fatalf("unexpected prompt reasoning: %+v", p.prompts)
		}
	})

	t.Run("unsupported level sends no override", func(t *testing.T) {
		p := &reasoningStubProvider{caps: ModelCapabilities{}}
		a := NewFromCatalog(p, "m1")
		if _, err := a.AskWithTools(t.Context(), NewConversation(), "hi", io.Discard, nil, ToolHooks{Reasoning: ReasoningHigh}); err != nil {
			t.Fatal(err)
		}
		if len(p.prompts) != 1 || p.prompts[0].Reasoning != ReasoningDefault {
			t.Fatalf("unexpected override without known capability: %+v", p.prompts)
		}
	})

	t.Run("provider refusal does not retry with another level", func(t *testing.T) {
		sentinel := errors.New("reasoning effort rejected")
		p := &reasoningStubProvider{
			caps: ModelCapabilities{ReasoningEfforts: []ReasoningEffort{ReasoningLow, ReasoningHigh}},
			chatFn: func(int, Prompt, io.Writer) (Usage, error) {
				return Usage{}, sentinel
			},
		}
		a := NewFromCatalog(p, "m1")
		if _, err := a.AskWithTools(t.Context(), NewConversation(), "hi", io.Discard, nil, ToolHooks{Reasoning: ReasoningHigh}); !errors.Is(err, sentinel) {
			t.Fatalf("got err %v, want %v", err, sentinel)
		}
		if len(p.prompts) != 1 || p.prompts[0].Reasoning != ReasoningHigh {
			t.Fatalf("expected single attempt with high, got %+v", p.prompts)
		}
	})

	t.Run("compact applies supported reasoning", func(t *testing.T) {
		p := &reasoningStubProvider{caps: ModelCapabilities{ReasoningEfforts: []ReasoningEffort{ReasoningLow, ReasoningHigh}}}
		a := NewFromCatalog(p, "m1")
		conv := &Conversation{Messages: []Message{{Role: "user", Content: "q"}, {Role: "assistant", Content: "a"}}}
		if _, err := a.Compact(t.Context(), conv, nil, ReasoningHigh); err != nil {
			t.Fatal(err)
		}
		if len(p.prompts) != 1 || p.prompts[0].Reasoning != ReasoningHigh {
			t.Fatalf("compact must preserve supported reasoning: %+v", p.prompts)
		}
	})

	t.Run("compact ignores default and unsupported reasoning", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			caps      ModelCapabilities
			reasoning ReasoningEffort
		}{
			{"default", ModelCapabilities{ReasoningEfforts: []ReasoningEffort{ReasoningLow, ReasoningHigh}}, ReasoningDefault},
			{"hors capacité", ModelCapabilities{ReasoningEfforts: []ReasoningEffort{ReasoningLow}}, ReasoningHigh},
			{"capacité inconnue", ModelCapabilities{}, ReasoningHigh},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p := &reasoningStubProvider{caps: tc.caps}
				a := NewFromCatalog(p, "m1")
				conv := &Conversation{Messages: []Message{{Role: "user", Content: "q"}, {Role: "assistant", Content: "a"}}}
				if _, err := a.Compact(t.Context(), conv, nil, tc.reasoning); err != nil {
					t.Fatal(err)
				}
				if len(p.prompts) != 1 || p.prompts[0].Reasoning != ReasoningDefault {
					t.Fatalf("compact must leave reasoning unset: %+v", p.prompts)
				}
			})
		}
	})
}

func TestAgentReasoningCatalogAndPickerCheck(t *testing.T) {
	fromCatalog := &reasoningStubProvider{
		catalogLevels: []ReasoningEffort{ReasoningHigh, ReasoningLow},
		catalogKnown:  true,
		checkOnPick:   true,
	}
	a := NewFromCatalog(fromCatalog, "m1")
	if got := a.ReasoningEfforts(); !slices.Equal(got, []ReasoningEffort{ReasoningLow, ReasoningHigh}) {
		t.Fatalf("got %v", got)
	}
	if a.NeedsCheckOnPick() {
		t.Fatal("known catalog efforts must not require eager check on pick")
	}

	perModel := &reasoningStubProvider{
		caps:         ModelCapabilities{ReasoningEfforts: []ReasoningEffort{ReasoningOn, ReasoningOff}},
		catalogKnown: false,
		checkOnPick:  true,
	}
	b := NewFromCatalog(perModel, "m2")
	if !b.NeedsCheckOnPick() {
		t.Fatal("expected check on pick when catalog has no capabilities")
	}
	if got := b.ReasoningEfforts(); got != nil {
		t.Fatalf("expected nil before check, got %v", got)
	}
	verified, err := New(t.Context(), perModel, "m2")
	if err != nil {
		t.Fatal(err)
	}
	if verified.NeedsCheckOnPick() {
		t.Fatal("verified agent must not need check on pick")
	}
	if got := verified.ReasoningEfforts(); !slices.Equal(got, []ReasoningEffort{ReasoningOff, ReasoningOn}) {
		t.Fatalf("got %v", got)
	}
}
