package chatcompletions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func sse(data string) string { return "data: " + data + "\n\n" }

func chatChunk(delta string, finish string) string {
	return sse(`{"id":"chatcmpl-1","choices":[{"index":0,"delta":` + delta + `,"finish_reason":"` + finish + `"}]}`)
}

func TestNewRequestEncoding(t *testing.T) {
	req, err := NewRequest("alias-exact", agent.Prompt{
		Instructions: "Consigne unique",
		Messages: []agent.Message{
			{Role: "user", Content: "Q1"},
			{Role: "assistant", Content: "R1"},
			{Role: "user", Content: "Q2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Model         string          `json:"model"`
		Messages      []Message       `json:"messages"`
		Stream        bool            `json:"stream"`
		StreamOptions map[string]bool `json:"stream_options"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	wantMessages := []Message{
		{Role: "system", Content: "Consigne unique"},
		{Role: "user", Content: "Q1"},
		{Role: "assistant", Content: "R1"},
		{Role: "user", Content: "Q2"},
	}
	if decoded.Model != "alias-exact" || !decoded.Stream || !decoded.StreamOptions["include_usage"] || len(decoded.StreamOptions) != 1 ||
		len(decoded.Messages) != len(wantMessages) {
		t.Fatalf("requête inattendue : %s", raw)
	}
	for i := range wantMessages {
		if decoded.Messages[i] != wantMessages[i] {
			t.Fatalf("message %d = %+v, attendu %+v", i, decoded.Messages[i], wantMessages[i])
		}
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(raw, &keys)
	if len(keys) != 4 {
		t.Fatalf("champs inattendus : %s", raw)
	}

	withoutSystem, err := NewRequest("m", agent.Prompt{})
	if err != nil || len(withoutSystem.Messages) != 0 || withoutSystem.Messages == nil {
		t.Fatalf("instructions vides : %+v, %v", withoutSystem, err)
	}
	if _, err := NewRequest("m", agent.Prompt{Tools: []agent.ToolDefinition{{Name: "read"}}}); !errors.Is(err, ErrTools) {
		t.Fatalf("outils acceptés : %v", err)
	}
	batch := &agent.ToolBatch{}
	if _, err := NewRequest("m", agent.Prompt{Messages: []agent.Message{{Batch: batch}}}); !errors.Is(err, ErrTools) {
		t.Fatalf("lot d'outils accepté : %v", err)
	}
}

type gatedReader struct {
	current io.Reader
	next    func()
}

func (r *gatedReader) Read(p []byte) (int, error) {
	n, err := r.current.Read(p)
	if err == io.EOF && r.next != nil {
		r.next()
		r.next = nil
		return 0, nil
	}
	return n, err
}

func TestReadStreamProgressiveAndSafeTrace(t *testing.T) {
	part1 := ": keep-alive\n\n" + sse(`{"choices":[{"index":0,"delta":{"role":"assistant","content":null,"reasoning_content":"PENSEE_INTERNE"},"finish_reason":null}]}`) +
		chatChunk(`{"content":" Bon"}`, "")
	part2 := chatChunk(`{"content":" jour"}`, "") + chatChunk(`{"content":""}`, "stop") +
		sse(`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":3}}`) +
		sse(`{"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":4}}}`) +
		sse(`[DONE]`)
	var out, trace, reasoning strings.Builder
	reader := &gatedReader{current: strings.NewReader(part1)}
	reader.next = func() {
		if out.String() != " Bon" || !strings.Contains(trace.String(), `delta=" Bon"`) {
			t.Errorf("premier fragment non livré avant le second : sortie %q, trace %q", out.String(), trace.String())
		}
		reader.current = strings.NewReader(part2)
	}
	ctx := agent.ObserveReasoning(t.Context(), func(fragment string) error {
		reasoning.WriteString(fragment)
		return nil
	})
	usage, err := ReadStream(ctx, reader, &out, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != " Bon jour" || reasoning.String() != "PENSEE_INTERNE" ||
		strings.Contains(trace.String(), "PENSEE_INTERNE") || strings.Contains(trace.String(), "keep-alive") {
		t.Fatalf("sortie %q, réflexion %q ou trace non filtrée %q", out.String(), reasoning.String(), trace.String())
	}
	if usage.Input == nil || *usage.Input != 12 || usage.Output == nil || *usage.Output != 5 || usage.Cached == nil || *usage.Cached != 4 || usage.CacheWrite != nil {
		t.Fatalf("mesures cumulatives mal fusionnées : %+v", usage)
	}
}

func TestReadStreamTypedBlocksAndZeroUsage(t *testing.T) {
	valid := chatChunk(`{"content":[{"type":"thinking","thinking":"cache"},{"type":"text","text":"A"},{"type":"text","text":"B"}]}`, "") +
		chatChunk(`{"content":null}`, "stop") +
		sse(`{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":0}}`) + sse(`[DONE]`)
	var out, reasoning strings.Builder
	ctx := agent.ObserveReasoning(t.Context(), func(fragment string) error {
		reasoning.WriteString(fragment)
		return nil
	})
	usage, err := ReadStream(ctx, strings.NewReader(valid), &out, nil)
	if err != nil || out.String() != "AB" || reasoning.String() != "cache" ||
		usage.Input == nil || *usage.Input != 0 || usage.Output == nil || *usage.Output != 0 || usage.Cached != nil {
		t.Fatalf("blocs, réflexion %q ou zéro mesuré : %q, %+v, %v", reasoning.String(), out.String(), usage, err)
	}
	absent, err := ReadStream(t.Context(), strings.NewReader(chatChunk(`{"content":"ok"}`, "stop")+sse(`[DONE]`)), io.Discard, nil)
	if err != nil || absent.Input != nil || absent.Output != nil {
		t.Fatalf("absence de statistiques : %+v, %v", absent, err)
	}
}

func TestReadStreamReasoningOrderAndOpaqueBlocks(t *testing.T) {
	stream := chatChunk(`{"reasoning_content":"Z","content":[{"type":"thinking","thinking":"A"},{"type":"text","text":"1"},{"type":"redacted_thinking","data":"opaque"},{"type":"thinking","thinking":"B"},{"type":"text","text":"2"}]}`, "") +
		chatChunk(`{"content":""}`, "stop") + sse(`[DONE]`)
	var out, reasoning, trace strings.Builder
	ctx := agent.ObserveReasoning(t.Context(), func(fragment string) error {
		reasoning.WriteString(fragment)
		return nil
	})
	_, err := ReadStream(ctx, strings.NewReader(stream), &out, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
	if err != nil || out.String() != "12" || reasoning.String() != "ZAB" {
		t.Fatalf("texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
	}
	if strings.Contains(trace.String()+out.String(), "opaque") {
		t.Fatalf("bloc opaque exposé : trace %q, sortie %q", trace.String(), out.String())
	}
}

func TestReadStreamReasoningOnlyAndWriteFailure(t *testing.T) {
	only := chatChunk(`{"reasoning_content":"seul"}`, "") + chatChunk(`{}`, "stop") + sse(`[DONE]`)
	var out, reasoning strings.Builder
	ctx := agent.ObserveReasoning(t.Context(), func(fragment string) error {
		reasoning.WriteString(fragment)
		return nil
	})
	_, err := ReadStream(ctx, strings.NewReader(only), &out, nil)
	if !errors.Is(err, ErrIncomplete) || out.Len() != 0 || reasoning.String() != "seul" {
		t.Fatalf("tour de réflexion seule : texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
	}

	writeErr := errors.New("affichage impossible")
	stream := chatChunk(`{"reasoning_content":"pensee"}`, "") + chatChunk(`{"content":"visible"}`, "stop") + sse(`[DONE]`)
	out.Reset()
	ctx = agent.ObserveReasoning(t.Context(), func(string) error { return writeErr })
	_, err = ReadStream(ctx, strings.NewReader(stream), &out, nil)
	if !errors.Is(err, writeErr) || out.Len() != 0 {
		t.Fatalf("erreur d’écriture de la réflexion : %q, %v", out.String(), err)
	}
}

type failWriter struct{ err error }

func (w failWriter) Write([]byte) (int, error) { return 0, w.err }

func TestReadStreamFailures(t *testing.T) {
	errWrite := errors.New("écriture impossible")
	secretErr := sse(`{"error":{"message":"fuite du prompt secret","code":"server_error","type":"server_error"}}`)
	cases := []struct {
		name  string
		input string
		want  error
	}{
		{"length", chatChunk(`{"content":"coupe"}`, "length") + sse(`[DONE]`), ErrTruncated},
		{"DONE sans stop", chatChunk(`{"content":"coupe"}`, "") + sse(`[DONE]`), ErrIncomplete},
		{"motif sans DONE", chatChunk(`{"content":"coupe"}`, "stop"), nil},
		{"fin interrompue", chatChunk(`{"content":"coupe"}`, ""), nil},
		{"texte vide avec stop", chatChunk(`{"content":""}`, "stop") + sse(`[DONE]`), ErrIncomplete},
		{"appel outil", chatChunk(`{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"bash","arguments":"{}"}}]}`, "tool_calls") + sse(`[DONE]`), ErrToolCall},
		{"fonction historique", chatChunk(`{"function_call":{"name":"bash","arguments":"{}"}}`, ""), ErrToolCall},
		{"motif tool_calls sans delta", chatChunk(`{"content":""}`, "tool_calls"), ErrToolCall},
		{"JSON invalide", sse(`{pas json`), ErrInvalidEvent},
		{"choix vides sans usage", sse(`{"choices":[]}`), ErrInvalidEvent},
		{"événement après stop", chatChunk(`{"content":"a"}`, "stop") + chatChunk(`{"content":"b"}`, "") + sse(`[DONE]`), ErrInvalidEvent},
		{"erreur en flux", secretErr, ErrStreamFailure},
		{"contexte en flux", sse(`{"error":{"type":"exceed_context_size_error","code":400}}`), agent.ErrContextWindowExceeded},
		{"événement trop grand", sse(`{"choices":[{"delta":{"content":"` + strings.Repeat("x", 5<<20) + `"}}]}`), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			_, err := ReadStream(t.Context(), strings.NewReader(tc.input), &out, nil)
			if err == nil {
				t.Fatal("erreur attendue")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("erreur %v, attendu %v", err, tc.want)
			}
			if strings.Contains(err.Error(), "fuite du prompt secret") || strings.Contains(out.String(), `"name":"bash"`) {
				t.Fatalf("fuite dans l'erreur ou la sortie : %v / %q", err, out.String())
			}
		})
	}

	_, err := ReadStream(t.Context(), strings.NewReader(chatChunk(`{"content":"a"}`, "")), failWriter{errWrite}, nil)
	if !errors.Is(err, errWrite) {
		t.Fatalf("erreur d'écriture non propagée : %v", err)
	}
	if _, err := ReadStream(t.Context(), strings.NewReader(strings.Repeat("a", 10<<20)), io.Discard, nil); err == nil {
		t.Fatal("flux au-delà de la limite accepté")
	}
}

func TestReadStreamCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	body := &gatedReader{current: strings.NewReader(chatChunk(`{"content":"premier"}`, ""))}
	var out strings.Builder
	body.next = func() { cancel() }
	_, err := ReadStream(ctx, body, &out, nil)
	cancel()
	if !errors.Is(err, context.Canceled) || out.String() != "premier" {
		t.Fatalf("annulation : %q, %v", out.String(), err)
	}
}
