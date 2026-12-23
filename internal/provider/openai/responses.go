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
	"github.com/necsus/maki/internal/provider/responses"
)

func (p *Provider) request(ctx context.Context, method, path string, body []byte, noRedirect bool) (*http.Response, error) {
	token, err := p.token(ctx, false)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, apiURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("requête ChatGPT invalide")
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
		agent.InferenceDispatched(ctx)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("service ChatGPT inaccessible ou délai dépassé")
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

func (p *Provider) ListModels(ctx context.Context) ([]string, error) {
	resp, err := p.request(ctx, http.MethodGet, "/models", nil, false)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var catalog struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&catalog); err != nil || catalog.Models == nil {
		return nil, errors.New("catalogue de modèles ChatGPT invalide")
	}
	var available []string
	for _, m := range catalog.Models {
		if m.Visibility == "list" && m.Slug != "" {
			available = append(available, m.Slug)
		}
	}
	return available, nil
}

func (p *Provider) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	caps := agent.ModelCapabilities{Tools: agent.ToolsSupported}
	available, err := p.ListModels(ctx)
	if err != nil {
		return agent.ModelCapabilities{}, err
	}
	if slices.Contains(available, model) {
		return caps, nil
	}
	if len(available) == 0 {
		return agent.ModelCapabilities{}, errors.New("aucun modèle accessible pour ce profil ChatGPT")
	}
	quoted := make([]string, len(available))
	for i, id := range available {
		quoted[i] = fmt.Sprintf("%q", id)
	}
	return agent.ModelCapabilities{}, fmt.Errorf("modèle %q indisponible pour ce profil ChatGPT ; modèles accessibles : %s", model, strings.Join(quoted, ", "))
}

func (p *Provider) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	noRedirect := prompt.HasToolData() || len(prompt.Tools) != 0
	if p.trace != nil && noRedirect {
		return agent.Usage{}, errors.New("ChatGPT : outils indisponibles en mode debug")
	}
	request := responses.NewRequest(model, prompt)
	store := false
	request.Store = &store
	body, err := json.Marshal(request)
	if err != nil {
		return agent.Usage{}, errors.New("encodage de la requête ChatGPT impossible")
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
		return usage, fmt.Errorf("ChatGPT : %w", err)
	}
	if errors.As(err, &failure) {
		return usage, apiFailure(0, failure.Code)
	}
	if err != nil {
		return usage, fmt.Errorf("ChatGPT : %w", err)
	}
	return usage, nil
}

func apiFailure(status int, code string) error {
	switch {
	case code == "context_length_exceeded":
		return fmt.Errorf("ChatGPT : %w", agent.ErrContextWindowExceeded)
	case code == "subscription_sharing_usage_limit_exceeded" || status == http.StatusTooManyRequests:
		return errors.New("limite d’utilisation ChatGPT atteinte : https://chatgpt.com/settings/usage")
	case code == "subscription_sharing_usage_unavailable" || status == http.StatusServiceUnavailable:
		return errors.New("forfait ChatGPT temporairement indisponible")
	case status == http.StatusUnauthorized:
		return errors.New("session ChatGPT expirée ou refusée : vérifier le profil ou utiliser -logout puis se reconnecter")
	case code == "subscription_sharing_user_not_eligible" || status == http.StatusForbidden:
		return errors.New("forfait ChatGPT indisponible ou non autorisé pour ce compte")
	case status != 0:
		return fmt.Errorf("ChatGPT : HTTP %d", status)
	default:
		return errors.New("échec de la génération ChatGPT")
	}
}
