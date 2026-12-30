package copilot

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
	"github.com/necsus/maki/internal/version"
)

// Valeur déclarée par Pi 1.11.0 pour Copilot, indépendante de la version de Maki.
const editorVersion = "vscode/1.107.0"

func (p *Provider) do(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", "Maki/"+version.Tag)
	if req.URL.Host != "github.com" {
		req.Header.Set("Editor-Version", editorVersion)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		return nil, errors.New("GitHub Copilot unreachable or request timed out")
	}
	// Seuls le catalogue et l’inférence sont traçables, jamais les échanges OAuth.
	if p.trace != nil {
		switch req.URL.Path {
		case "/models", responsesPath, messagesPath, completionsPath:
			p.trace("<<< HTTP %d %s\n", resp.StatusCode, http.StatusText(resp.StatusCode))
		}
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusBadRequest && req.URL.Path == "/models" {
			err := catalogBadRequest(resp.Body)
			if req.Context().Err() != nil {
				return nil, req.Context().Err()
			}
			return nil, err
		}
		if req.Method == http.MethodPost {
			switch req.URL.Path {
			case responsesPath, completionsPath, messagesPath:
				if err := responses.ReadHTTPContextError(resp); err != nil {
					return nil, fmt.Errorf("GitHub Copilot: %w", err)
				}
			}
		}
		return nil, failure(resp.StatusCode, "")
	}
	return resp, nil
}

// Copilot peut répondre en texte ou en JSON et citer des valeurs sensibles.
// Ne restituer que les noms connus, sans déduire lequel est en cause.
func catalogBadRequest(body io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(body, 16<<10))
	if err != nil {
		return errors.New("HTTP 400: request rejected, unreadable reason")
	}
	text := strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(string(data)))
	var fields []string
	if strings.Contains(text, "integrationid") || strings.Contains(text, "integrator") {
		fields = append(fields, "Copilot-Integration-Id")
	}
	if strings.Contains(text, "editorversion") {
		fields = append(fields, "Editor-Version")
	}
	if strings.Contains(text, "pluginversion") {
		fields = append(fields, "Editor-Plugin-Version")
	}
	if strings.Contains(text, "apiversion") {
		fields = append(fields, "X-GitHub-Api-Version")
	}
	if len(fields) == 0 {
		return errors.New("HTTP 400: request rejected, unrecognized reason")
	}
	return fmt.Errorf("HTTP 400: response mentions %s", strings.Join(fields, ", "))
}

func (p *Provider) readJSON(req *http.Request, dest any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := p.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if req.Context().Err() != nil {
		return req.Context().Err()
	}
	if err != nil || len(body) > limit || json.Unmarshal(body, dest) != nil {
		return errors.New("invalid GitHub Copilot response")
	}
	return nil
}

func (p *Provider) request(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	a, err := p.session(ctx, nil)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid GitHub Copilot request")
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("X-GitHub-Api-Version", "2026-06-01")
	if p.trace != nil {
		p.trace("\n>>> %s %s\n", method, req.URL)
		if body != nil {
			p.trace("%s\n", body)
		}
	}
	return req, nil
}

var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,127}$`)

const (
	responsesPath   = "/responses"
	messagesPath    = "/v1/messages"
	completionsPath = "/chat/completions"
)

type modelRoute struct {
	id, path  string
	maxTokens int
	tools     agent.ToolSupport
	efforts   []agent.ReasoningEffort
}

// Ne jamais utiliser un chemin arbitraire du catalogue comme destination.
func selectPath(endpoints []string) string {
	for _, path := range []string{responsesPath, messagesPath, completionsPath} {
		if slices.Contains(endpoints, path) {
			return path
		}
	}
	return ""
}

func (p *Provider) catalog(ctx context.Context) ([]modelRoute, error) {
	req, err := p.request(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	var catalog struct {
		Data []struct {
			ID           string   `json:"id"`
			Picker       bool     `json:"model_picker_enabled"`
			Endpoints    []string `json:"supported_endpoints"`
			Capabilities struct {
				Type   string `json:"type"`
				Limits struct {
					MaxOutput int `json:"max_output_tokens"`
				} `json:"limits"`
				Supports struct {
					Streaming       *bool    `json:"streaming"`
					ToolCalls       *bool    `json:"tool_calls"`
					ReasoningEffort []string `json:"reasoning_effort"`
				} `json:"supports"`
			} `json:"capabilities"`
			Policy struct {
				State string `json:"state"`
			} `json:"policy"`
		} `json:"data"`
	}
	if err := p.readJSON(req, &catalog); err != nil {
		return nil, fmt.Errorf("GitHub Copilot catalog: %w", err)
	}
	if catalog.Data == nil {
		return nil, errors.New("invalid GitHub Copilot catalog")
	}
	var available, enabled []modelRoute
	var hasPicker bool
	for _, m := range catalog.Data {
		if m.Picker && m.Policy.State != "disabled" {
			hasPicker = true
		}
		path := selectPath(m.Endpoints)
		if !modelID.MatchString(m.ID) || m.ID == "auto" || m.Capabilities.Type != "chat" || path == "" {
			continue
		}
		if streaming := m.Capabilities.Supports.Streaming; streaming != nil && !*streaming {
			continue
		}
		tools := agent.ToolsUnknown
		if supported := m.Capabilities.Supports.ToolCalls; supported != nil {
			if *supported {
				tools = agent.ToolsSupported
			} else {
				tools = agent.ToolsUnsupported
			}
		}
		var efforts []agent.ReasoningEffort
		if path == responsesPath || path == completionsPath {
			for _, name := range m.Capabilities.Supports.ReasoningEffort {
				if level, ok := agent.ParseReasoningEffort(name); ok && level.IsEffortLevel() {
					efforts = append(efforts, level)
				}
			}
			efforts = agent.NormalizeReasoningEfforts(efforts)
		}
		route := modelRoute{id: m.ID, path: path, maxTokens: m.Capabilities.Limits.MaxOutput, tools: tools, efforts: efforts}
		if m.Policy.State == "enabled" {
			enabled = append(enabled, route)
		} else if m.Policy.State != "" {
			continue
		}
		if m.Picker {
			available = append(available, route)
		}
	}
	// Certains comptes individuels n’exposent aucun modèle dans le sélecteur.
	if !hasPicker && req.URL.Host == "api.individual.githubcopilot.com" {
		available = enabled
	}
	efforts := make(map[string][]agent.ReasoningEffort, len(available))
	for _, route := range available {
		efforts[route.id] = slices.Clone(route.efforts)
	}
	p.mu.Lock()
	p.catalogEfforts = efforts
	p.mu.Unlock()
	return available, nil
}

func (p *Provider) KnownReasoningEfforts(model string) ([]agent.ReasoningEffort, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	efforts, ok := p.catalogEfforts[model]
	if !ok {
		return nil, false
	}
	return slices.Clone(efforts), true
}

func modelIDs(routes []modelRoute) []string {
	ids := make([]string, len(routes))
	for i, route := range routes {
		ids[i] = route.id
	}
	return ids
}

func (p *Provider) ListModels(ctx context.Context) ([]string, error) {
	routes, err := p.catalog(ctx)
	if err != nil {
		return nil, err
	}
	return modelIDs(routes), nil
}

func (p *Provider) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	routes, err := p.catalog(ctx)
	if err != nil {
		return agent.ModelCapabilities{}, err
	}
	if len(routes) == 0 {
		return agent.ModelCapabilities{}, fmt.Errorf("%w: no compatible GitHub Copilot chat models available for this account", agent.ErrModelUnavailable)
	}
	for _, route := range routes {
		if route.id == model {
			// Seule la vérification d’un modèle fixe sa route, pas la consultation du catalogue.
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.routes == nil {
				p.routes = make(map[string]modelRoute)
			}
			p.routes[model] = route
			return agent.ModelCapabilities{Tools: route.tools, ReasoningEfforts: slices.Clone(route.efforts)}, nil
		}
	}
	return agent.ModelCapabilities{}, fmt.Errorf("%w on GitHub Copilot: %q; available models: %s", agent.ErrModelUnavailable, model, strings.Join(modelIDs(routes), ", "))
}

func (p *Provider) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	p.mu.Lock()
	route, ok := p.routes[model]
	p.mu.Unlock()
	if !ok {
		return agent.Usage{}, errors.New("GitHub Copilot: model not verified")
	}
	body, err := route.encode(prompt)
	if err != nil {
		return agent.Usage{}, errors.New("could not encode GitHub Copilot request")
	}
	req, err := p.request(ctx, http.MethodPost, route.path, body)
	if err != nil {
		return agent.Usage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("OpenAI-Intent", "conversation-edits")
	if route.path == messagesPath {
		req.Header.Set("Anthropic-Version", "2023-06-01")
	}
	if n := len(prompt.Messages); n > 0 && prompt.Messages[n-1].Role == "user" {
		req.Header.Set("X-Initiator", "user")
	} else {
		req.Header.Set("X-Initiator", "agent")
	}
	switch route.path {
	case responsesPath:
		cachemeta.Responses(ctx, body)
	case completionsPath:
		cachemeta.ChatCompletions(ctx, body)
	case messagesPath:
		cachemeta.Messages(ctx, body)
	}
	agent.InferenceDispatched(ctx)
	resp, err := p.do(req)
	if err != nil {
		return agent.Usage{}, err
	}
	defer resp.Body.Close()
	switch route.path {
	case completionsPath:
		return p.readCompletions(responses.NewSSEStream(ctx, resp.Body, out))
	case messagesPath:
		return p.readMessages(responses.NewSSEStream(ctx, resp.Body, out))
	}
	usage, err := responses.ReadStream(ctx, resp.Body, out, p.trace)
	var requests *agent.ToolRequests
	var problem *responses.Failure
	if errors.As(err, &requests) {
		if errors.As(requests.Cause, &problem) {
			requests.Cause = failure(0, problem.Code)
		}
		return usage, err
	}
	if errors.As(err, &problem) {
		err = failure(0, problem.Code)
	}
	return usage, err
}

func failure(status int, code string) error {
	switch {
	case code == "context_length_exceeded":
		return fmt.Errorf("GitHub Copilot: %w", agent.ErrContextWindowExceeded)
	case status == http.StatusUnauthorized:
		return errors.New("GitHub Copilot: session expired or rejected; run with -provider copilot -logout, then sign in again")
	case status == http.StatusForbidden:
		return errors.New("GitHub Copilot: access denied for this app, account, or model")
	case status == http.StatusTooManyRequests || status == http.StatusPaymentRequired || code == "rate_limit_exceeded" || code == "rate_limit_error" || code == "quota_exceeded" || code == "insufficient_quota":
		return errors.New("GitHub Copilot: quota or rate limit reached")
	case status != 0:
		return fmt.Errorf("GitHub Copilot: HTTP %d", status)
	default:
		return errors.New("GitHub Copilot generation failed")
	}
}
