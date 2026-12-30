package responses

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func TestRequestInstructions(t *testing.T) {
	for _, instructions := range []string{"", agent.SystemInstructions} {
		prompt := agent.Prompt{Instructions: instructions, Messages: []agent.Message{{Role: "user", Content: "Q"}}}
		body, err := json.Marshal(NewRequest("test", prompt))
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if instructions != "" {
			want = 1
		}
		if strings.Count(string(body), `"instructions":`) != want {
			t.Errorf("champ instructions attendu %d fois : %s", want, body)
		}
	}
}

const completed = `data: {"type":"response.completed"}` + "\n\n"

func delta(text string) string {
	return `data: {"type":"response.output_text.delta","delta":"` + text + `"}` + "\n\n"
}

func reasoningDelta(kind, text string) string {
	return `data: {"type":"` + kind + `","delta":"` + text + `"}` + "\n\n"
}

func TestStreamConfirmation(t *testing.T) {
	for _, tc := range []struct{ stream, text, want string }{
		{delta("") + delta("  ") + completed, "  ", "empty"},
		{delta("A") + "data: [DONE]\n\n", "A", "invalid"},
		{delta("A") + `data: {"type":"response.completed","error":{"code":"failed"}}` + "\n\n", "A", "failed"},
		{delta("A") + strings.TrimSuffix(completed, "\n"), "A", "interrupted"},
		{delta("A") + `data: {"type":"response.completed","response":{"status":"incomplete"}}` + "\n\n", "A", "incomplete"},
		{": keepalive\n\n" + delta("A") + completed + delta("B"), "A", ""},
	} {
		var text strings.Builder
		_, err := ReadStream(t.Context(), strings.NewReader(tc.stream), &text, nil)
		if text.String() != tc.text || (err == nil) != (tc.want == "") || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("attendu %q (%s), obtenu %q (%v)", tc.text, tc.want, text.String(), err)
		}
	}
}

func TestReasoningStreamSelection(t *testing.T) {
	const summary = "response.reasoning_summary_text.delta"
	const raw = "response.reasoning_text.delta"
	for _, tc := range []struct{ name, stream, want string }{
		{"résumé seul", reasoningDelta(summary, "A") + reasoningDelta(summary, "B") + delta("R") + completed, "AB"},
		{"texte seul", reasoningDelta(raw, "A") + reasoningDelta(raw, "B") + delta("R") + completed, "AB"},
		{"résumé prioritaire", reasoningDelta(summary, "S") + reasoningDelta(raw, "R") + reasoningDelta(summary, "2") + delta("R") + completed, "S2"},
		{"sans mélange", reasoningDelta(raw, "R") + reasoningDelta(summary, "S") + reasoningDelta(raw, "2") + delta("R") + completed, "R2"},
		{"delta vide ignoré", reasoningDelta(summary, "") + reasoningDelta(raw, "R") + delta("R") + completed, "R"},
		{"événement done ignoré", reasoningDelta(summary, "S") + `data: {"type":"response.reasoning_summary_text.done","text":"S"}` + "\n\n" + delta("R") + completed, "S"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, reasoning strings.Builder
			ctx := agent.ObserveReasoning(t.Context(), func(fragment string) error {
				reasoning.WriteString(fragment)
				return nil
			})
			_, err := ReadStream(ctx, strings.NewReader(tc.stream), &out, nil)
			if err != nil || out.String() != "R" || reasoning.String() != tc.want {
				t.Fatalf("texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
			}
		})
	}
}

func TestReasoningWriteFailureStopsStream(t *testing.T) {
	writeErr := errors.New("affichage impossible")
	stream := reasoningDelta("response.reasoning_summary_text.delta", "pensee") + delta("visible") + completed
	ctx := agent.ObserveReasoning(t.Context(), func(string) error { return writeErr })
	var out strings.Builder
	_, err := ReadStream(ctx, strings.NewReader(stream), &out, nil)
	if !errors.Is(err, writeErr) || out.Len() != 0 {
		t.Fatalf("erreur d’écriture de la réflexion : %q, %v", out.String(), err)
	}
}

func TestReasoningOnlyTraceAndErrorFiltering(t *testing.T) {
	const secret = "PENSEE_SECRETE_RES"
	stream := reasoningDelta("response.reasoning_summary_text.delta", secret) + completed
	var out, reasoning strings.Builder
	ctx := agent.ObserveReasoning(t.Context(), func(fragment string) error {
		reasoning.WriteString(fragment)
		return nil
	})
	_, err := ReadStream(ctx, strings.NewReader(stream), &out, nil)
	if err == nil || out.Len() != 0 || reasoning.String() != secret {
		t.Fatalf("tour de réflexion seule : texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
	}

	var trace strings.Builder
	stream = reasoningDelta("response.reasoning_summary_text.delta", secret) + delta("visible") +
		`data: {"type":"response.failed","response":{"error":{"code":"failed","message":"fuite ` + secret + `"}}}` + "\n\n"
	out.Reset()
	reasoning.Reset()
	_, err = ReadStream(ctx, strings.NewReader(stream), &out, func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) })
	if err == nil || out.String() != "visible" || reasoning.String() != secret {
		t.Fatalf("échec en flux : texte %q, réflexion %q, erreur %v", out.String(), reasoning.String(), err)
	}
	if strings.Contains(trace.String()+err.Error()+out.String(), secret) {
		t.Fatalf("réflexion exposée : trace %q, erreur %q, sortie %q", trace.String(), err, out.String())
	}
}

func TestHTTPContextError(t *testing.T) {
	const body = `{"error":{"code":"context_length_exceeded","message":"donnée non fiable"}}`
	for _, tc := range []struct {
		status int
		body   string
		want   bool
	}{
		{400, body, true},
		{413, body, true},
		{422, body, true},
		{401, body, false},
		{400, `{"error":{"code":"invalid_request_error"}}`, false},
		{400, strings.Repeat(" ", 64<<10) + body, false},
	} {
		r := &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}
		err := ReadHTTPContextError(r)
		if tc.want && !errors.Is(err, agent.ErrContextWindowExceeded) || !tc.want && err != nil {
			t.Errorf("HTTP %d : %v", tc.status, err)
		}
	}
}

func TestOptionalUsage(t *testing.T) {
	for _, tc := range []struct {
		usage     string
		wantInput bool
		wantCache bool
	}{
		{`null`, false, false},
		{`{"input_tokens":0}`, true, false},
		{`{"input_tokens":0,"input_tokens_details":{"cached_tokens":0}}`, true, true},
		{`{"input_tokens":0,"input_tokens_details":{"cached_tokens":1}}`, true, false},
		{`{"input_tokens":-1}`, false, false},
		{`{"input_tokens":"inconnu"}`, false, false},
	} {
		stream := delta("a") + `data: {"type":"response.completed","response":{"usage":` + tc.usage + "}}\n\n"
		u, err := ReadStream(t.Context(), strings.NewReader(stream), io.Discard, nil)
		if err != nil || (u.Input != nil) != tc.wantInput || (u.Cached != nil) != tc.wantCache || u.Output != nil {
			t.Errorf("usage %s : %+v (%v)", tc.usage, u, err)
		}
	}
}

func TestUsageSurvivesFailedResponse(t *testing.T) {
	stream := `data: {"type":"response.in_progress","response":{"usage":{"input_tokens":20,"input_tokens_details":{"cached_tokens":5,"cache_write_tokens":6}}}}` + "\n\n" +
		`data: {"type":"response.incomplete","response":{"usage":{"output_tokens":2}}}` + "\n\n"
	u, err := ReadStream(t.Context(), strings.NewReader(stream), io.Discard, nil)
	if err == nil || u.Input == nil || *u.Input != 20 || u.Cached == nil || *u.Cached != 5 ||
		u.CacheWrite == nil || *u.CacheWrite != 6 || u.Output == nil || *u.Output != 2 {
		t.Fatalf("mesures partielles perdues : %+v (%v)", u, err)
	}
}

func TestStreamLimits(t *testing.T) {
	t.Run("réponse cumulée", func(t *testing.T) {
		full := delta(strings.Repeat("a", maxAnswer))
		var text strings.Builder
		_, err := ReadStream(t.Context(), strings.NewReader(full+delta("b")+completed), &text, nil)
		if err == nil || !strings.Contains(err.Error(), "too large") || text.Len() != maxAnswer {
			t.Fatalf("taille reçue %d, erreur %v", text.Len(), err)
		}
	})
	t.Run("événement multiligne", func(t *testing.T) {
		line := "data: " + strings.Repeat(" ", maxEvent/2) + "\n"
		_, err := ReadStream(t.Context(), strings.NewReader(line+line+delta("a")+completed), io.Discard, nil)
		if err == nil || !strings.Contains(err.Error(), "too large") {
			t.Fatalf("taille d’événement non contrôlée : %v", err)
		}
	})
	t.Run("flux cumulé", func(t *testing.T) {
		// Les commentaires comptent dans le flux, pas dans le texte généré.
		const size = 1 << 20
		comment := ":" + strings.Repeat(" ", size-2) + "\n"
		var parts []io.Reader
		for range maxStream / size {
			parts = append(parts, strings.NewReader(comment))
		}
		parts = append(parts, strings.NewReader(delta("a")+completed))
		var text strings.Builder
		_, err := ReadStream(t.Context(), io.MultiReader(parts...), &text, nil)
		if err == nil || text.Len() != 0 {
			t.Fatalf("dépassement du flux : %q (%v)", text.String(), err)
		}
	})
}

type shortWriter struct{}

func (shortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestShortWrite(t *testing.T) {
	_, err := ReadStream(t.Context(), strings.NewReader(delta("texte")+completed), shortWriter{}, nil)
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("écriture partielle non signalée : %v", err)
	}
}
