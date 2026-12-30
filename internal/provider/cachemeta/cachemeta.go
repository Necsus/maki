// Package cachemeta extrait d'une requête finalisée des métadonnées non sensibles
// pour la grille de préfixe : route effective, segments ordonnés, tailles JSON
// encodées et empreintes complètes. Aucun contenu n'est transmis à l'observateur.
package cachemeta

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"sort"

	"github.com/necsus/maki/internal/agent"
)

// Clés de paramètres de requête qui influencent le préfixe mis en cache.
var paramKeys = []string{"max_tokens", "reasoning", "reasoning_effort", "store", "think"}

// Responses observe le corps finalisé d'une route Responses.
func Responses(ctx context.Context, body []byte) {
	obj := decodeObject(body)
	if obj == nil {
		return
	}
	segments := make([]agent.EncodedSegment, 0, 5)
	segments = appendParams(segments, obj)
	if raw, ok := obj["instructions"]; ok {
		segments = appendSegment(segments, agent.SegmentInstructions, 0, raw)
	}
	segments = appendTools(segments, obj["tools"])
	if raw, ok := obj["input"]; ok {
		segments = appendMessages(segments, raw)
	}
	agent.NotifyEncodedRequest(ctx, agent.RouteResponses, segments)
}

// ChatCompletions observe le corps finalisé d'une route Chat Completions.
func ChatCompletions(ctx context.Context, body []byte) {
	obj := decodeObject(body)
	if obj == nil {
		return
	}
	segments := make([]agent.EncodedSegment, 0, 5)
	segments = appendParams(segments, obj)
	var messages []json.RawMessage
	if raw, ok := obj["messages"]; ok {
		messages = decodeArray(raw)
		if len(messages) > 0 && messageRole(messages[0]) == "system" {
			segments = appendSegment(segments, agent.SegmentInstructions, 0, messages[0])
			messages = messages[1:]
		}
	}
	segments = appendTools(segments, obj["tools"])
	for i, raw := range messages {
		segments = appendSegment(segments, agent.SegmentMessage, i, raw)
	}
	agent.NotifyEncodedRequest(ctx, agent.RouteChatCompletions, segments)
}

// Messages observe le corps finalisé d'une route Messages.
func Messages(ctx context.Context, body []byte) {
	obj := decodeObject(body)
	if obj == nil {
		return
	}
	segments := make([]agent.EncodedSegment, 0, 5)
	segments = appendParams(segments, obj)
	if raw, ok := obj["system"]; ok {
		segments = appendSegment(segments, agent.SegmentInstructions, 0, raw)
	}
	segments = appendTools(segments, obj["tools"])
	if raw, ok := obj["messages"]; ok {
		segments = appendMessages(segments, raw)
	}
	agent.NotifyEncodedRequest(ctx, agent.RouteMessages, segments)
}

func decodeObject(body []byte) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil || obj == nil {
		return nil
	}
	return obj
}

func appendParams(segments []agent.EncodedSegment, obj map[string]json.RawMessage) []agent.EncodedSegment {
	present := make([]string, 0, len(paramKeys))
	for _, key := range paramKeys {
		if _, ok := obj[key]; ok {
			present = append(present, key)
		}
	}
	if len(present) == 0 {
		return segments
	}
	// Les valeurs brutes sont celles du corps déjà sérialisé, dans un ordre fixe.
	sort.Strings(present)
	var raw bytes.Buffer
	raw.WriteByte('{')
	for i, key := range present {
		if i > 0 {
			raw.WriteByte(',')
		}
		encodedKey, _ := json.Marshal(key)
		raw.Write(encodedKey)
		raw.WriteByte(':')
		raw.Write(obj[key])
	}
	raw.WriteByte('}')
	return appendSegment(segments, agent.SegmentParameters, 0, raw.Bytes())
}

func appendTools(segments []agent.EncodedSegment, raw json.RawMessage) []agent.EncodedSegment {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return segments
	}
	if items := decodeArray(raw); len(items) == 0 {
		return segments
	}
	return appendSegment(segments, agent.SegmentTools, 0, raw)
}

func appendMessages(segments []agent.EncodedSegment, raw json.RawMessage) []agent.EncodedSegment {
	for i, item := range decodeArray(raw) {
		segments = appendSegment(segments, agent.SegmentMessage, i, item)
	}
	return segments
}

func appendSegment(segments []agent.EncodedSegment, kind agent.SegmentKind, position int, raw []byte) []agent.EncodedSegment {
	return append(segments, agent.EncodedSegment{
		Kind:        kind,
		Position:    position,
		Bytes:       len(raw),
		Fingerprint: sha256.Sum256(raw),
	})
}

func decodeArray(raw json.RawMessage) []json.RawMessage {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	return items
}

func messageRole(raw json.RawMessage) string {
	var message struct {
		Role string `json:"role"`
	}
	if json.Unmarshal(raw, &message) != nil {
		return ""
	}
	return message.Role
}
