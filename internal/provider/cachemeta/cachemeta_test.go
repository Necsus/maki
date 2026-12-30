package cachemeta

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"

	"github.com/necsus/maki/internal/agent"
)

func capture(t *testing.T, observe func(context.Context, []byte)) agent.EncodedRequest {
	t.Helper()
	var got *agent.EncodedRequest
	ctx := agent.ObserveEncodedRequest(context.Background(), func(request agent.EncodedRequest) {
		request.Segments = append([]agent.EncodedSegment(nil), request.Segments...)
		got = &request
	})
	observe(ctx, nil)
	if got == nil {
		t.Fatal("aucune métadonnée observée")
	}
	return *got
}

func observeResponses(ctx context.Context, body []byte) { Responses(ctx, body) }
func observeChat(ctx context.Context, body []byte)      { ChatCompletions(ctx, body) }
func observeMessages(ctx context.Context, body []byte)  { Messages(ctx, body) }

func kinds(request agent.EncodedRequest) []agent.SegmentKind {
	out := make([]agent.SegmentKind, len(request.Segments))
	for i, segment := range request.Segments {
		out[i] = segment.Kind
	}
	return out
}

func TestResponsesSegmentsOrderFingerprintsAndNoContent(t *testing.T) {
	const body = `{"model":"m","instructions":"sys secret","input":[{"role":"user","content":"question secret"},{"type":"function_call_output","call_id":"c","output":"out secret"}],"tools":[{"type":"function","name":"read"}],"reasoning":{"effort":"high"},"store":false,"think":true,"stream":true}`
	var got *agent.EncodedRequest
	ctx := agent.ObserveEncodedRequest(context.Background(), func(request agent.EncodedRequest) {
		got = &request
	})
	Responses(ctx, []byte(body))
	if got == nil || got.Route != agent.RouteResponses {
		t.Fatalf("route Responses absente : %+v", got)
	}
	want := []agent.SegmentKind{agent.SegmentParameters, agent.SegmentInstructions, agent.SegmentTools, agent.SegmentMessage, agent.SegmentMessage}
	if len(got.Segments) != len(want) {
		t.Fatalf("segments : %+v", got.Segments)
	}
	for i, kind := range want {
		if got.Segments[i].Kind != kind {
			t.Fatalf("segment %d : %q, attendu %q", i, got.Segments[i].Kind, kind)
		}
	}
	if got.Segments[3].Position != 0 || got.Segments[4].Position != 1 ||
		got.Segments[3].Bytes == 0 || got.Segments[4].Bytes == 0 || got.Segments[0].Bytes == 0 {
		t.Fatalf("positions ou tailles : %+v", got.Segments)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"sys secret", "question secret", "out secret", "read"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("contenu exposé : %s", raw)
		}
	}

	// Même sérialisation : empreintes stables. Changer un message ne modifie
	// que son empreinte ; changer le raisonnement ne touche que les paramètres.
	first := capture(t, func(ctx context.Context, _ []byte) { Responses(ctx, []byte(body)) })
	again := capture(t, func(ctx context.Context, _ []byte) { Responses(ctx, []byte(body)) })
	for i := range first.Segments {
		if first.Segments[i] != again.Segments[i] {
			t.Fatalf("empreinte instable %d : %+v / %+v", i, first.Segments[i], again.Segments[i])
		}
	}
	changedMessage := `{"model":"m","instructions":"sys secret","input":[{"role":"user","content":"autre question"},{"type":"function_call_output","call_id":"c","output":"out secret"}],"tools":[{"type":"function","name":"read"}],"reasoning":{"effort":"high"},"store":false,"think":true,"stream":true}`
	messageOnly := capture(t, func(ctx context.Context, _ []byte) { Responses(ctx, []byte(changedMessage)) })
	for _, i := range []int{0, 1, 2} {
		if first.Segments[i].Fingerprint != messageOnly.Segments[i].Fingerprint {
			t.Fatalf("segment %d modifié par un message", i)
		}
	}
	if first.Segments[3].Fingerprint == messageOnly.Segments[3].Fingerprint {
		t.Fatal("message modifié sans empreinte différente")
	}
	if first.Segments[4].Fingerprint != messageOnly.Segments[4].Fingerprint {
		t.Fatal("message suivant modifié")
	}
	changedParams := `{"model":"m","instructions":"sys secret","input":[{"role":"user","content":"question secret"},{"type":"function_call_output","call_id":"c","output":"out secret"}],"tools":[{"type":"function","name":"read"}],"reasoning":{"effort":"low"},"store":false,"think":true,"stream":true}`
	paramsOnly := capture(t, func(ctx context.Context, _ []byte) { Responses(ctx, []byte(changedParams)) })
	if first.Segments[0].Fingerprint == paramsOnly.Segments[0].Fingerprint {
		t.Fatal("raisonnement modifié sans empreinte de paramètres différente")
	}
	for _, i := range []int{1, 2, 3, 4} {
		if first.Segments[i].Fingerprint != paramsOnly.Segments[i].Fingerprint {
			t.Fatalf("segment %d modifié par les paramètres", i)
		}
	}
}

func TestResponsesUnencodedOptionalSegmentsStayAbsent(t *testing.T) {
	request := capture(t, func(ctx context.Context, _ []byte) {
		Responses(ctx, []byte(`{"model":"m","input":[{"role":"user","content":"q"}],"stream":true}`))
	})
	if len(request.Segments) != 1 || request.Segments[0].Kind != agent.SegmentMessage {
		t.Fatalf("segments facultatifs présents : %+v", request.Segments)
	}
	full := capture(t, func(ctx context.Context, _ []byte) {
		Responses(ctx, []byte(`{"model":"m","instructions":"s","input":[{"role":"user","content":"q"}],"tools":[{"type":"function"}],"store":false,"stream":true}`))
	})
	want := []agent.SegmentKind{agent.SegmentParameters, agent.SegmentInstructions, agent.SegmentTools, agent.SegmentMessage}
	if got := kinds(full); strings.Join(kindStrings(got), ",") != strings.Join(kindStrings(want), ",") {
		t.Fatalf("ordre : %v", got)
	}
}

func TestChatCompletionsSystemBecomesInstructionsAndUnsupportedSegmentsStayAbsent(t *testing.T) {
	body := `{"model":"m","messages":[{"role":"system","content":"sys secret"},{"role":"user","content":"q"},{"role":"tool","tool_call_id":"c","content":"out"}],"tools":[{"type":"function","function":{"name":"read"}}],"reasoning_effort":"high","stream":true,"stream_options":{"include_usage":true}}`
	request := capture(t, func(ctx context.Context, _ []byte) { ChatCompletions(ctx, []byte(body)) })
	if request.Route != agent.RouteChatCompletions {
		t.Fatalf("route : %q", request.Route)
	}
	want := []agent.SegmentKind{agent.SegmentParameters, agent.SegmentInstructions, agent.SegmentTools, agent.SegmentMessage, agent.SegmentMessage}
	if got := kinds(request); strings.Join(kindStrings(got), ",") != strings.Join(kindStrings(want), ",") {
		t.Fatalf("ordre : %v", got)
	}
	if request.Segments[3].Position != 0 || request.Segments[4].Position != 0+1 {
		t.Fatalf("positions des messages : %+v", request.Segments)
	}
	systemRaw := []byte(`{"role":"system","content":"sys secret"}`)
	if request.Segments[1].Bytes != len(systemRaw) || request.Segments[1].Fingerprint != sha256.Sum256(systemRaw) {
		t.Fatalf("empreinte du système : %+v", request.Segments[1])
	}
	withoutOptional := capture(t, func(ctx context.Context, _ []byte) {
		ChatCompletions(ctx, []byte(`{"model":"m","messages":[{"role":"system","content":"s"},{"role":"user","content":"q"}],"stream":true}`))
	})
	if got := kinds(withoutOptional); strings.Join(kindStrings(got), ",") != "instructions,message" {
		t.Fatalf("segments Chat Completions sans outil : %v", got)
	}
}

func TestMessagesSegmentsAndMaxTokensParameters(t *testing.T) {
	body := `{"model":"m","system":"sys secret","messages":[{"role":"user","content":"q"},{"role":"assistant","content":[{"type":"tool_use","id":"c","name":"read","input":{}}]}],"tools":[{"name":"read"}],"max_tokens":2048,"stream":true}`
	request := capture(t, func(ctx context.Context, _ []byte) { Messages(ctx, []byte(body)) })
	if request.Route != agent.RouteMessages {
		t.Fatalf("route : %q", request.Route)
	}
	want := []agent.SegmentKind{agent.SegmentParameters, agent.SegmentInstructions, agent.SegmentTools, agent.SegmentMessage, agent.SegmentMessage}
	if got := kinds(request); strings.Join(kindStrings(got), ",") != strings.Join(kindStrings(want), ",") {
		t.Fatalf("ordre : %v", got)
	}
	changed := capture(t, func(ctx context.Context, _ []byte) {
		Messages(ctx, []byte(`{"model":"m","system":"sys secret","messages":[{"role":"user","content":"q"},{"role":"assistant","content":[{"type":"tool_use","id":"c","name":"read","input":{}}]}],"tools":[{"name":"read"}],"max_tokens":4096,"stream":true}`))
	})
	if request.Segments[0].Fingerprint == changed.Segments[0].Fingerprint {
		t.Fatal("max_tokens modifié sans empreinte de paramètres différente")
	}
	for _, i := range []int{1, 2, 3, 4} {
		if request.Segments[i].Fingerprint != changed.Segments[i].Fingerprint {
			t.Fatalf("segment %d modifié par max_tokens", i)
		}
	}
	noOptional := capture(t, func(ctx context.Context, _ []byte) {
		Messages(ctx, []byte(`{"model":"m","messages":[{"role":"user","content":"q"}],"max_tokens":1}`))
	})
	if got := kinds(noOptional); strings.Join(kindStrings(got), ",") != "parameters,message" {
		t.Fatalf("segments sans système ni outil : %v", got)
	}
}

func kindStrings(kinds []agent.SegmentKind) []string {
	out := make([]string, len(kinds))
	for i, kind := range kinds {
		out[i] = string(kind)
	}
	return out
}
