package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/necsus/maki/internal/provider/responses"
)

func (p *openCode) goHTTPError(response *http.Response, session string) error {
	status := response.StatusCode
	fallback := "request rejected"
	switch status {
	case http.StatusUnauthorized:
		return rejectKey(fmt.Sprintf("OpenCode Go: API key rejected (HTTP %d)", status))
	case http.StatusForbidden:
		fallback = "forbidden"
	case http.StatusTooManyRequests:
		fallback = "rate limit reached"
	}
	finish := func(err error) error {
		if status == http.StatusForbidden {
			return rejectKey(err.Error())
		}
		return err
	}
	if status >= 300 && status < 400 {
		return fmt.Errorf("OpenCode Go: redirect refused (HTTP %d)", status)
	}
	if status < 400 || status >= 500 {
		return fmt.Errorf("OpenCode Go: HTTP %d", status)
	}
	problem := goHTTPFailure(response.Body)
	if err := problem.Unwrap(); err != nil {
		return finish(fmt.Errorf("OpenCode Go: %w (HTTP %d)", err, status))
	}
	if reason := p.goReason(problem.Message, session); reason != "" {
		fallback = reason
	}
	return finish(fmt.Errorf("OpenCode Go: %s (HTTP %d)", fallback, status))
}

func goHTTPFailure(body io.Reader) responses.Failure {
	const maxErrorBody = 8 << 10
	var envelope struct {
		Error struct {
			Code    json.RawMessage `json:"code"`
			Message json.RawMessage `json:"message"`
		} `json:"error"`
	}
	data, err := io.ReadAll(io.LimitReader(body, maxErrorBody+1))
	if err != nil || len(data) > maxErrorBody || json.Unmarshal(data, &envelope) != nil {
		return responses.Failure{}
	}
	var code string
	if json.Unmarshal(envelope.Error.Code, &code) != nil {
		code = ""
	}
	return responses.Failure{Code: code, Message: envelope.Error.Message}
}

// Ne retenir qu’un motif court et imprimable, jamais le corps ou le code distant.
func (p *openCode) goReason(raw json.RawMessage, session string) string {
	var reason string
	if json.Unmarshal(raw, &reason) != nil || len(reason) > 400 ||
		strings.Contains(reason, p.key) || session != "" && strings.Contains(reason, session) ||
		strings.ContainsFunc(reason, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return ""
	}
	return strings.TrimSpace(reason)
}
