package responses

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func callEvent(kind, fields string) string {
	return fmt.Sprintf("data: {\"type\":%q,%s}\n\n", kind, fields)
}

func callAdded(id, name string) string {
	return callEvent("response.output_item.added", fmt.Sprintf(`"item":{"type":"function_call","id":%q,"call_id":%q,"name":%q,"arguments":""}`, id, "call_"+id, name))
}

func callArguments(id, kind, key, value string) string {
	return callEvent("response.function_call_arguments."+kind, fmt.Sprintf(`"item_id":%q,%q:%q`, id, key, value))
}

const readArgs = `{"path":"fictif.txt","start_line":1,"line_count":2}`

func TestInterleavedFunctionCalls(t *testing.T) {
	left, right := readArgs[:12], readArgs[12:]
	stream := callAdded("fc_1", "read") + callArguments("fc_1", "delta", "delta", left) +
		callAdded("fc_2", "other") + callArguments("fc_2", "delta", "delta", `[]`) +
		callArguments("fc_1", "delta", "delta", right) + callArguments("fc_1", "done", "arguments", readArgs) +
		callArguments("fc_2", "done", "arguments", `[]`) + completed
	var text strings.Builder
	_, err := ReadStream(t.Context(), strings.NewReader(stream), &text, nil)
	var r *agent.ToolRequests
	if !errors.As(err, &r) || r.Cause != nil || len(r.Calls) != 2 || text.Len() != 0 {
		t.Fatalf("demandes %+v, texte %q, erreur %v", r, text.String(), err)
	}
	if first, second := r.Calls[0], r.Calls[1]; first.Name != "read" || first.Arguments != readArgs || first.Problem() != "" ||
		second.Name != "other" || second.Arguments != `[]` || second.Problem() != "outil inconnu" {
		t.Fatalf("fragments mélangés : %+v", r.Calls)
	}
}

func TestFunctionCallCompletion(t *testing.T) {
	added := callAdded("fc_1", "read")
	fragment := callArguments("fc_1", "delta", "delta", readArgs)
	confirmed := callArguments("fc_1", "done", "arguments", readArgs)
	invalidArgs := callArguments("fc_1", "done", "arguments", `{"path":42}`)
	for _, tc := range []struct {
		name, stream, problem string
		cause                 bool
	}{
		{"coupure", added + fragment + confirmed, "demande incomplète", true},
		{"confirmation manquante", added + fragment + completed, "demande incomplète", false},
		{"sans identifiant", callAdded("", "read") + completed, "demande incomplète", false},
		{"deltas incohérents", added + fragment + invalidArgs + completed, "demande incomplète", false},
		{"arguments invalides", added + invalidArgs + completed, "arguments invalides", false},
		{"arguments trop longs", added + callArguments("fc_1", "delta", "delta", strings.Repeat("a", maxArguments+1)) + confirmed + completed, "demande incomplète", false},
		{"instantané final", callEvent("response.completed", fmt.Sprintf(`"response":{"output":[{"type":"function_call","id":"fc_1","call_id":"call_fc_1","name":"read","status":"completed","arguments":%q}]}`, readArgs)), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadStream(t.Context(), strings.NewReader(tc.stream), io.Discard, nil)
			var r *agent.ToolRequests
			if !errors.As(err, &r) || len(r.Calls) != 1 || r.Calls[0].Problem() != tc.problem || (r.Cause != nil) != tc.cause {
				t.Fatalf("demandes %+v, erreur %v", r, err)
			}
		})
	}
}

func TestCallLikeTextIsOnlyText(t *testing.T) {
	const text = `{"type":"function_call","name":"read"}`
	stream := callEvent("response.output_text.delta", fmt.Sprintf(`"delta":%q`, text)) + completed
	var answer strings.Builder
	if _, err := ReadStream(t.Context(), strings.NewReader(stream), &answer, nil); err != nil || answer.String() != text {
		t.Fatalf("texte ordinaire altéré : %q (%v)", answer.String(), err)
	}
}

func TestFunctionCallCountLimit(t *testing.T) {
	var stream strings.Builder
	for i := range maxCalls + 1 {
		stream.WriteString(callAdded(fmt.Sprint(i), "read"))
	}
	stream.WriteString(completed)
	_, err := ReadStream(t.Context(), strings.NewReader(stream.String()), io.Discard, nil)
	var r *agent.ToolRequests
	if !errors.As(err, &r) || len(r.Calls) != maxCalls || !r.Overflow {
		t.Fatalf("limite non signalée : %+v, %v", r, err)
	}
}
