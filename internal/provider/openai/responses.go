package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/cachemeta"
	"github.com/necsus/maki/internal/provider/responses"
)

func (p *Provider) request(ctx context.Context, method, path string, body []byte, noRedirect bool) (*http.Response, error) {
	token, err := p.token(ctx, false)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, apiURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid ChatGPT request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
	}
	if p.trace != nil {
		p.trace("\n>>> %s %s\n", method, apiURL+path)
		if path == "/responses" && method == http.MethodPost {
			var formatted bytes.Buffer
			if err := json.Indent(&formatted, body, "", "  "); err == nil {
				p.trace("%s\n", formatted.Bytes())
			}
		}
	}
	client := p.client
	if noRedirect {
		copy := *client
		copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		client = &copy
	}
	if method == http.MethodPost && path == "/responses" {
		cachemeta.Responses(ctx, body)
		agent.InferenceDispatched(ctx)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("ChatGPT service unreachable or request timed out")
	}
	if p.trace != nil {
		p.trace("<<< HTTP %d %s\n", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		var problem struct {
			Error responses.Failure `json:"error"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&problem); err != nil {
			return nil, apiFailure(resp.StatusCode, "")
		}
		return nil, apiFailure(resp.StatusCode, problem.Error.Code)
	}
	return resp, nil
}

func (p *Provider) models(ctx context.Context) ([]string, map[string][]agent.ReasoningEffort, error) {
	resp, err := p.request(ctx, http.MethodGet, "/models", nil, false)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	var catalog struct {
		Models []struct {
			Slug                     string `json:"slug"`
			Visibility               string `json:"visibility"`
			SupportedReasoningLevels []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&catalog); err != nil || catalog.Models == nil {
		return nil, nil, errors.New("invalid ChatGPT model catalog")
	}
	var available []string
	efforts := make(map[string][]agent.ReasoningEffort)
	for _, m := range catalog.Models {
		if m.Visibility == "list" && m.Slug != "" {
			available = append(available, m.Slug)
			levels := make([]agent.ReasoningEffort, 0, len(m.SupportedReasoningLevels))
			for _, entry := range m.SupportedReasoningLevels {
				if level, ok := agent.ParseReasoningEffort(entry.Effort); ok && level.IsEffortLevel() {
					levels = append(levels, level)
				}
			}
			efforts[m.Slug] = agent.NormalizeReasoningEfforts(levels)
		}
	}
	if p.catalog != nil {
		p.catalog.mu.Lock()
		p.catalog.efforts = efforts
		p.catalog.mu.Unlock()
	}
	return available, efforts, nil
}

func (p *Provider) KnownReasoningEfforts(model string) ([]agent.ReasoningEffort, bool) {
	if p.catalog == nil {
		return nil, false
	}
	p.catalog.mu.Lock()
	defer p.catalog.mu.Unlock()
	efforts, ok := p.catalog.efforts[model]
	if !ok {
		return nil, false
	}
	return slices.Clone(efforts), true
}

func (p *Provider) ListModels(ctx context.Context) ([]string, error) {
	available, _, err := p.models(ctx)
	return available, err
}

func (p *Provider) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	available, efforts, err := p.models(ctx)
	if err != nil {
		return agent.ModelCapabilities{}, err
	}
	if slices.Contains(available, model) {
		return agent.ModelCapabilities{
			Tools:            agent.ToolsSupported,
			ReasoningEfforts: slices.Clone(efforts[model]),
		}, nil
	}
	if len(available) == 0 {
		return agent.ModelCapabilities{}, errors.New("no models available for this ChatGPT profile")
	}
	quoted := make([]string, len(available))
	for i, id := range available {
		quoted[i] = fmt.Sprintf("%q", id)
	}
	return agent.ModelCapabilities{}, fmt.Errorf("model %q unavailable for this ChatGPT profile; available models: %s", model, strings.Join(quoted, ", "))
}

func (p *Provider) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	noRedirect := prompt.HasToolData() || len(prompt.Tools) != 0
	request := responses.NewRequest(model, prompt)
	store := false
	request.Store = &store
	request.Reasoning = responses.Reasoning(prompt.Reasoning)
	body, err := json.Marshal(request)
	if err != nil {
		return agent.Usage{}, errors.New("could not encode ChatGPT request")
	}
	resp, err := p.request(ctx, http.MethodPost, "/responses", body, noRedirect)
	if err != nil {
		return agent.Usage{}, err
	}
	defer resp.Body.Close()
	usage, err := responses.ReadStream(ctx, resp.Body, out, p.trace)
	var requests *agent.ToolRequests
	var failure *responses.Failure
	if errors.As(err, &requests) {
		if errors.As(requests.Cause, &failure) {
			requests.Cause = apiFailure(0, failure.Code)
		}
		return usage, fmt.Errorf("ChatGPT: %w", err)
	}
	if errors.As(err, &failure) {
		return usage, apiFailure(0, failure.Code)
	}
	if err != nil {
		return usage, fmt.Errorf("ChatGPT: %w", err)
	}
	return usage, nil
}

func apiFailure(status int, code string) error {
	switch {
	case code == "context_length_exceeded":
		return fmt.Errorf("ChatGPT: %w", agent.ErrContextWindowExceeded)
	case code == "subscription_sharing_usage_limit_exceeded" || status == http.StatusTooManyRequests:
		return errors.New("ChatGPT usage limit reached: https://chatgpt.com/settings/usage")
	case code == "subscription_sharing_usage_unavailable" || status == http.StatusServiceUnavailable:
		return errors.New("ChatGPT subscription temporarily unavailable")
	case status == http.StatusUnauthorized:
		return errors.New("ChatGPT session expired or rejected: check your profile or use -logout and sign in again")
	case code == "subscription_sharing_user_not_eligible" || status == http.StatusForbidden:
		return errors.New("ChatGPT subscription unavailable or not authorized for this account")
	case status != 0:
		return fmt.Errorf("ChatGPT: HTTP %d", status)
	default:
		return errors.New("ChatGPT generation failed")
	}
}
