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
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/cachemeta"
	"github.com/necsus/maki/internal/provider/responses"
)

const (
	ollamaCloudOrigin    = "https://ollama.com"
	ollamaCloudCatalog   = "/api/tags"
	ollamaCloudShow      = "/api/show"
	ollamaCloudResponses = "/v1/responses"
)

var (
	ollamaCloudKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)
	ollamaCloudKeyPolicy  = KeyPolicy{Mode: KeyRequired, Valid: ollamaCloudKeyPattern.MatchString}
)

type ollamaCloud struct {
	client *http.Client
	key    string
	trace  func(string, ...any)
}

func newOllamaCloud(key string, client *http.Client, trace func(string, ...any)) (Catalog, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, errors.New("Ollama Cloud: API key missing")
	}
	if !ollamaCloudKeyPolicy.Validate(key) {
		return nil, errors.New("Ollama Cloud: invalid API key format")
	}
	if client == nil {
		client = http.DefaultClient
	}
	isolated := *client
	isolated.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	isolated.Jar = nil
	if trace != nil {
		log := trace
		trace = func(format string, args ...any) {
			log("%s", strings.ReplaceAll(fmt.Sprintf(format, args...), key, "[redacted]"))
		}
	}
	return &ollamaCloud{client: &isolated, key: key, trace: trace}, nil
}

func (c *ollamaCloud) containsKey(text string) bool {
	return c.key != "" && strings.Contains(text, c.key)
}

func (c *ollamaCloud) request(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, ollamaCloudOrigin+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("Ollama Cloud: could not prepare the request")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		if path == ollamaCloudResponses {
			req.Header.Set("Accept", "text/event-stream")
		}
	}
	if method == http.MethodPost {
		// Ne pas permettre au transport de recréer le corps d’une génération.
		req.GetBody = nil
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if c.trace != nil {
		c.trace("\n>>> %s %s\n", method, req.URL)
		if len(body) != 0 {
			var formatted bytes.Buffer
			if err := json.Indent(&formatted, body, "", "  "); err == nil {
				c.trace("%s\n", formatted.Bytes())
			}
		}
	}
	generation := method == http.MethodPost && path == ollamaCloudResponses
	if generation {
		cachemeta.Responses(ctx, body)
		agent.InferenceDispatched(ctx)
	}
	response, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("Ollama Cloud: request timed out: %w", context.DeadlineExceeded)
		}
		// Une erreur de transport peut contenir des données d’authentification.
		return nil, errors.New("Ollama Cloud: could not reach the service")
	}
	if c.trace != nil {
		c.trace("<<< HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
	}
	return response, nil
}

type ollamaCloudModel struct {
	Name string `json:"name"`
}

func (*ollamaCloud) CheckModelOnPick() bool { return true }

func (c *ollamaCloud) models(ctx context.Context) ([]ollamaCloudModel, error) {
	response, err := c.request(ctx, http.MethodGet, ollamaCloudCatalog, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, ollamaCloudStatusError(response.StatusCode, "")
	}
	data, err := readBody(response)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("Ollama Cloud: %w", err)
	}
	var catalog struct {
		Models []ollamaCloudModel `json:"models"`
	}
	if json.Unmarshal(data, &catalog) != nil || catalog.Models == nil {
		return nil, errors.New("Ollama Cloud: invalid model list")
	}
	for _, entry := range catalog.Models {
		if entry.Name == "" {
			return nil, errors.New("Ollama Cloud: missing model ID in catalog")
		}
	}
	return catalog.Models, nil
}

func (c *ollamaCloud) ListModels(ctx context.Context) ([]string, error) {
	entries, err := c.models(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.Name)
	}
	return ids, nil
}

func (c *ollamaCloud) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	if c.containsKey(model) {
		return agent.ModelCapabilities{}, errors.New("Ollama Cloud: do not pass the API key in -model")
	}
	body, err := json.Marshal(map[string]string{"model": model})
	if err != nil {
		return agent.ModelCapabilities{}, errors.New("Ollama Cloud: could not encode the request")
	}
	response, err := c.request(ctx, http.MethodPost, ollamaCloudShow, body)
	if err != nil {
		return agent.ModelCapabilities{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return agent.ModelCapabilities{}, ollamaCloudStatusError(response.StatusCode, model)
	}
	data, err := readBody(response)
	if err != nil {
		if ctx.Err() != nil {
			return agent.ModelCapabilities{}, ctx.Err()
		}
		return agent.ModelCapabilities{}, fmt.Errorf("Ollama Cloud: %w", err)
	}
	var details struct {
		Capabilities []string `json:"capabilities"`
		Thinking     *struct {
			Values []json.RawMessage `json:"values"`
		} `json:"thinking"`
	}
	if json.Unmarshal(data, &details) != nil {
		return agent.ModelCapabilities{}, errors.New("Ollama Cloud: invalid model details")
	}
	var caps agent.ModelCapabilities
	switch {
	case slices.Contains(details.Capabilities, "tools"):
		caps.Tools = agent.ToolsSupported
	case details.Capabilities != nil:
		caps.Tools = agent.ToolsUnsupported
	}
	if slices.Contains(details.Capabilities, "thinking") && details.Thinking != nil {
		caps.ReasoningEfforts = parseOllamaThinking(details.Thinking.Values)
	}
	return caps, ctx.Err()
}

func (c *ollamaCloud) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	if c.containsKey(model) {
		return agent.Usage{}, errors.New("Ollama Cloud: do not pass the API key in -model")
	}
	// Les outils distants ne sont jamais ajoutés ici : seuls ceux de Maki sont transmis.
	request := responses.NewRequest(model, prompt)
	request.Think = ollamaThink(prompt.Reasoning)
	body, err := json.Marshal(request)
	if err != nil {
		return agent.Usage{}, errors.New("Ollama Cloud: could not encode the request")
	}
	if c.containsKey(string(body)) {
		return agent.Usage{}, errors.New("Ollama Cloud: request blocked because it contains the API key")
	}
	response, err := c.request(ctx, http.MethodPost, ollamaCloudResponses, body)
	if err != nil {
		return agent.Usage{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		if err := responses.ReadHTTPContextError(response); err != nil {
			return agent.Usage{}, fmt.Errorf("Ollama Cloud: %w", err)
		}
		return agent.Usage{}, ollamaCloudStatusError(response.StatusCode, model)
	}
	usage, err := responses.ReadStream(ctx, response.Body, out, c.trace)
	if err != nil {
		return usage, c.streamError(err, len(prompt.Tools) != 0)
	}
	return usage, nil
}

func ollamaCloudStatusError(status int, model string) error {
	switch status {
	case http.StatusUnauthorized:
		return rejectKey("Ollama Cloud: API key rejected (HTTP 401)")
	case http.StatusPaymentRequired:
		return errors.New("Ollama Cloud: payment required or insufficient credits (HTTP 402)")
	case http.StatusForbidden:
		return errors.New("Ollama Cloud: access forbidden (HTTP 403); check your plan or account")
	case http.StatusNotFound:
		if model != "" {
			return fmt.Errorf("Ollama Cloud: %w: model %q not found (HTTP 404); use -provider ollama-cloud -model '?'", agent.ErrModelUnavailable, model)
		}
		return errors.New("Ollama Cloud: model not found (HTTP 404)")
	case http.StatusTooManyRequests:
		return errors.New("Ollama Cloud: rate limit reached (HTTP 429)")
	default:
		if status >= 300 && status < 400 {
			return fmt.Errorf("Ollama Cloud: redirect refused (HTTP %d)", status)
		}
		return fmt.Errorf("Ollama Cloud: HTTP %d", status)
	}
}

func (c *ollamaCloud) streamError(err error, toolsOffered bool) error {
	var tools *agent.ToolRequests
	if errors.As(err, &tools) {
		if !toolsOffered {
			if tools.Cause == nil {
				return errors.New("Ollama Cloud: unexpected tool request, not executed")
			}
			err = tools.Cause
		} else {
			for _, call := range tools.Calls {
				if c.containsKey(call.CallID) || c.containsKey(call.Name) || c.containsKey(call.Arguments) {
					return errors.New("Ollama Cloud: tool request denied")
				}
			}
			if tools.Cause != nil {
				tools.Cause = c.plainStreamError(tools.Cause)
			}
			return fmt.Errorf("Ollama Cloud: %w", tools)
		}
	}
	return c.plainStreamError(err)
}

func (c *ollamaCloud) plainStreamError(err error) error {
	var failure *responses.Failure
	if errors.As(err, &failure) {
		if err := failure.Unwrap(); err != nil {
			return fmt.Errorf("Ollama Cloud: %w", err)
		}
		err = errors.New("generation failed")
	}
	if c.containsKey(err.Error()) {
		return errors.New("Ollama Cloud: stream error")
	}
	return fmt.Errorf("Ollama Cloud: stream error: %w", err)
}
