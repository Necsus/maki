package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/cachemeta"
	"github.com/necsus/maki/internal/provider/responses"
	"github.com/necsus/maki/internal/version"
)

const (
	openCodeOrigin    = "https://opencode.ai"
	openCodeModels    = "/v1/models"
	openCodeResponses = "/openai/v1/responses"
)

type openCode struct {
	client  *http.Client
	key     string
	trace   func(string, ...any)
	goPlan  bool
	mu      sync.Mutex
	catalog map[string]agent.ModelCapabilities
}

var openCodeBearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

var openCodeKeyPolicy = KeyPolicy{Mode: KeyRequired, Valid: openCodeBearerToken.MatchString}

func newOpenCode(goPlan bool, key string, client *http.Client, trace func(string, ...any)) (Catalog, error) {
	p := &openCode{key: strings.TrimSpace(key), trace: trace, goPlan: goPlan}
	if p.key == "" {
		return nil, fmt.Errorf("%s: API key missing", p.label())
	}
	if !openCodeBearerToken.MatchString(p.key) {
		return nil, fmt.Errorf("%s: invalid API key format", p.label())
	}
	if client == nil {
		client = http.DefaultClient
	}
	isolated := *client
	isolated.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	isolated.Jar = nil
	p.client = &isolated
	return p, nil
}

func (p *openCode) label() string {
	if p.goPlan {
		return "OpenCode Go"
	}
	return "OpenCode"
}

func (p *openCode) request(ctx context.Context, method, path string, body []byte, session string) (*http.Response, error) {
	base := openCodeOrigin + "/inference"
	if p.goPlan {
		base += "/go"
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%s: could not prepare the request", p.label())
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("User-Agent", "Maki/"+version.Tag)
	if method == http.MethodPost {
		// Ne pas permettre au transport de recréer le corps d’une génération.
		req.GetBody = nil
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("x-opencode-session", session)
	}
	if p.trace != nil {
		p.trace("\n>>> %s %s\n", method, req.URL)
		if len(body) != 0 {
			var formatted bytes.Buffer
			if err := json.Indent(&formatted, body, "", "  "); err == nil {
				p.trace("%s\n", strings.ReplaceAll(formatted.String(), session, "[redacted]"))
			}
		}
	}
	if method == http.MethodPost && path == openCodeResponses {
		cachemeta.Responses(ctx, body)
		agent.InferenceDispatched(ctx)
	}
	response, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s: request timed out: %w", p.label(), context.DeadlineExceeded)
		}
		// Une erreur de transport peut contenir des données d’authentification.
		return nil, fmt.Errorf("%s: could not reach the gateway", p.label())
	}
	if p.trace != nil {
		p.trace("<<< HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	defer response.Body.Close()
	if p.goPlan {
		err := p.goHTTPError(response, session)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if err := responses.ReadHTTPContextError(response); err != nil {
		return nil, fmt.Errorf("%s: %w", p.label(), err)
	}
	return nil, openCodeHTTPError(response.StatusCode)
}

func openCodeHTTPError(status int) error {
	switch status {
	case http.StatusUnauthorized:
		return rejectKey("OpenCode: API key rejected (HTTP 401)")
	case http.StatusPaymentRequired:
		return errors.New("OpenCode: insufficient credits (HTTP 402)")
	case http.StatusForbidden:
		return rejectKey("OpenCode: forbidden (HTTP 403); check key permissions and model access")
	case http.StatusTooManyRequests:
		return errors.New("OpenCode: rate limit reached (HTTP 429)")
	default:
		if status >= 300 && status < 400 {
			return fmt.Errorf("OpenCode: redirect refused (HTTP %d)", status)
		}
		return fmt.Errorf("OpenCode: HTTP %d", status)
	}
}

func (p *openCode) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	if prompt.SessionID == "" {
		return agent.Usage{}, fmt.Errorf("%s: missing conversation ID", p.label())
	}
	request := responses.NewRequest(model, prompt)
	store := false
	request.Store = &store
	request.Reasoning = responses.Reasoning(prompt.Reasoning)
	body, err := json.Marshal(request)
	if err != nil {
		return agent.Usage{}, fmt.Errorf("%s: could not encode the request", p.label())
	}
	if bytes.Contains(body, []byte(p.key)) {
		return agent.Usage{}, fmt.Errorf("%s: request blocked because it contains the Console key", p.label())
	}
	response, err := p.request(ctx, http.MethodPost, openCodeResponses, body, prompt.SessionID)
	if err != nil {
		return agent.Usage{}, err
	}
	defer response.Body.Close()
	var trace func(string, ...any)
	if p.trace != nil {
		redact := strings.NewReplacer(p.key, "[redacted]", prompt.SessionID, "[redacted]")
		trace = func(format string, args ...any) { p.trace("%s", redact.Replace(fmt.Sprintf(format, args...))) }
	}
	usage, err := responses.ReadStream(ctx, response.Body, out, trace)
	if err != nil {
		return usage, p.streamError(err, prompt.SessionID, len(prompt.Tools) != 0)
	}
	return usage, nil
}

func (p *openCode) streamError(err error, session string, toolsOffered bool) error {
	var tools *agent.ToolRequests
	if errors.As(err, &tools) {
		if !toolsOffered {
			// Aucun outil n’est proposé. Ne pas transmettre ses arguments bruts à la vue.
			if tools.Cause == nil {
				return fmt.Errorf("%s: unexpected tool request, not executed", p.label())
			}
			err = tools.Cause
		} else {
			for _, call := range tools.Calls {
				if p.containsSecret(call.CallID, session) || p.containsSecret(call.Name, session) || p.containsSecret(call.Arguments, session) {
					return fmt.Errorf("%s: tool request denied", p.label())
				}
			}
			if tools.Cause != nil {
				tools.Cause = p.plainStreamError(tools.Cause, session)
			}
			return fmt.Errorf("%s: %w", p.label(), tools)
		}
	}
	return p.plainStreamError(err, session)
}

func (p *openCode) containsSecret(text, session string) bool {
	return strings.Contains(text, p.key) || strings.Contains(text, session)
}

func (p *openCode) plainStreamError(err error, session string) error {
	var failure *responses.Failure
	if errors.As(err, &failure) {
		if err := failure.Unwrap(); err != nil {
			return fmt.Errorf("%s: %w", p.label(), err)
		}
		if p.goPlan {
			if reason := p.goReason(failure.Message, session); reason != "" {
				return fmt.Errorf("OpenCode Go: stream error: %s", reason)
			}
		}
		err = errors.New("generation failed")
	}
	if p.containsSecret(err.Error(), session) {
		return fmt.Errorf("%s: stream error", p.label())
	}
	return fmt.Errorf("%s: stream error: %w", p.label(), err)
}
