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
	if first, second := r.Calls[0], r.Calls[1]; first.Name != "read" || first.Arguments != readArgs || first.Incomplete ||
		second.Name != "other" || second.Arguments != `[]` || second.Incomplete {
		t.Fatalf("fragments mélangés : %+v", r.Calls)
	}
}

func TestBatchUsesFinalOutputOrder(t *testing.T) {
	item := func(id string) string {
		return fmt.Sprintf(`{"type":"function_call","id":%q,"call_id":%q,"name":"read","arguments":%q}`, id, "call_"+id, readArgs)
	}
	for _, tc := range []struct {
		name, output string
		incomplete   bool
	}{
		{"ordre final", item("a") + "," + item("b"), false},
		{"doublon final", item("a") + "," + item("a") + "," + item("b"), true},
		{"appel absent du lot final", item("a"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := callAdded("b", "read") + callArguments("b", "done", "arguments", readArgs) + callAdded("a", "read") +
				callEvent("response.completed", `"response":{"output":[`+tc.output+`]}`)
			_, err := ReadStream(t.Context(), strings.NewReader(stream), io.Discard, nil)
			var r *agent.ToolRequests
			if !errors.As(err, &r) || r.Cause != nil || len(r.Calls) != 2 || r.Calls[0].CallID != "call_a" || r.Calls[1].CallID != "call_b" ||
				(r.Calls[0].Incomplete || r.Calls[1].Incomplete) != tc.incomplete {
				t.Fatalf("lot final : %+v (%v)", r, err)
			}
		})
	}
}

func TestFunctionCallCompletion(t *testing.T) {
	added := callAdded("fc_1", "read")
	fragment := callArguments("fc_1", "delta", "delta", readArgs)
	confirmed := callArguments("fc_1", "done", "arguments", readArgs)
	invalidArgs := callArguments("fc_1", "done", "arguments", `{"path":42}`)
	for _, tc := range []struct {
		name, stream      string
		incomplete, cause bool
	}{
		{"coupure", added + fragment + confirmed, true, true},
		{"confirmation manquante", added + fragment + completed, true, false},
		{"sans identifiant", callAdded("", "read") + completed, true, false},
		{"deltas incohérents", added + fragment + invalidArgs + completed, true, false},
		{"arguments à vérifier par l’agent", added + invalidArgs + completed, false, false},
		{"arguments trop longs", added + callArguments("fc_1", "delta", "delta", strings.Repeat("a", maxArguments+1)) + confirmed + completed, true, false},
		{"instantané final", callEvent("response.completed", fmt.Sprintf(`"response":{"output":[{"type":"function_call","id":"fc_1","call_id":"call_fc_1","name":"read","status":"completed","arguments":%q}]}`, readArgs)), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadStream(t.Context(), strings.NewReader(tc.stream), io.Discard, nil)
			var r *agent.ToolRequests
			if !errors.As(err, &r) || len(r.Calls) != 1 || r.Calls[0].Incomplete != tc.incomplete || (r.Cause != nil) != tc.cause {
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
