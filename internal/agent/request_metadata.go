package agent

import "context"

// SegmentKind identifie un segment du préfixe réellement encodé sur le fil.
type SegmentKind string

const (
	SegmentParameters   SegmentKind = "parameters"
	SegmentInstructions SegmentKind = "instructions"
	SegmentTools        SegmentKind = "tools"
	SegmentMessage      SegmentKind = "message"
)

// EncodedSegment ne conserve que des métadonnées non sensibles : jamais le contenu.
type EncodedSegment struct {
	Kind        SegmentKind
	Position    int
	Bytes       int
	Fingerprint [32]byte
}

// EncodedRequest décrit une requête finalisée juste avant son envoi.
type EncodedRequest struct {
	Route    string
	Segments []EncodedSegment
}

// Routes protocolaires effectives observées par les adaptateurs.
const (
	RouteResponses       = "responses"
	RouteChatCompletions = "chatcompletions"
	RouteMessages        = "messages"
)

type encodedRequestObserverKey struct{}

// ObserveEncodedRequest reçoit les métadonnées d'une requête juste avant son envoi.
func ObserveEncodedRequest(ctx context.Context, observe func(EncodedRequest)) context.Context {
	if observe == nil {
		return ctx
	}
	return context.WithValue(ctx, encodedRequestObserverKey{}, observe)
}

// NotifyEncodedRequest transmet uniquement la route et les empreintes ordonnées.
func NotifyEncodedRequest(ctx context.Context, route string, segments []EncodedSegment) {
	if ctx == nil || ctx.Err() != nil {
		return
	}
	if observe, _ := ctx.Value(encodedRequestObserverKey{}).(func(EncodedRequest)); observe != nil {
		observe(EncodedRequest{Route: route, Segments: segments})
	}
}
