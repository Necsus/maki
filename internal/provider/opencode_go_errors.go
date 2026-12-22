package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
)

func (p openCode) goHTTPError(response *http.Response, session string) error {
	status := response.StatusCode
	fallback := "requête refusée"
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("OpenCode Go : clé OPENCODE_API_KEY refusée (HTTP %d)", status)
	case http.StatusForbidden:
		fallback = "accès interdit"
	case http.StatusTooManyRequests:
		fallback = "limite de requêtes atteinte"
	}
	if status >= 300 && status < 400 {
		return fmt.Errorf("OpenCode Go : redirection refusée (HTTP %d)", status)
	}
	if status < 400 || status >= 500 {
		return fmt.Errorf("OpenCode Go : HTTP %d", status)
	}
	if reason := p.goHTTPReason(response.Body, session); reason != "" {
		fallback = reason
	}
	return fmt.Errorf("OpenCode Go : %s (HTTP %d)", fallback, status)
}

func (p openCode) goHTTPReason(body io.Reader, session string) string {
	const maxErrorBody = 8 << 10
	var envelope struct {
		Error struct {
			Message json.RawMessage `json:"message"`
		} `json:"error"`
	}
	data, err := io.ReadAll(io.LimitReader(body, maxErrorBody+1))
	if err != nil || len(data) > maxErrorBody || json.Unmarshal(data, &envelope) != nil {
		return ""
	}
	return p.goReason(envelope.Error.Message, session)
}

// Ne retenir qu’un motif court et imprimable, jamais le corps ou le code distant.
func (p openCode) goReason(raw json.RawMessage, session string) string {
	var reason string
	if json.Unmarshal(raw, &reason) != nil || len(reason) > 400 ||
		strings.Contains(reason, p.key) || session != "" && strings.Contains(reason, session) ||
		strings.ContainsFunc(reason, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return ""
	}
	return strings.TrimSpace(reason)
}
