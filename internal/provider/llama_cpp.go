package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/cachemeta"
	"github.com/necsus/maki/internal/provider/chatcompletions"
)

const (
	llamaCppOrigin    = "http://127.0.0.1:8080"
	llamaCppModels    = "/v1/models"
	llamaCppProps     = "/props"
	llamaCppChat      = "/v1/chat/completions"
	llamaCppErrorBody = 64 << 10
)

var llamaCppKeyPolicy = KeyPolicy{
	Mode:  KeyOptional,
	Valid: regexp.MustCompile(`^[\x21-\x7e]+$`).MatchString,
}

type llamaCpp struct {
	client *http.Client
	key    string
	trace  func(string, ...any)
}

func newLlamaCpp(key string, client *http.Client, trace func(string, ...any)) (Catalog, error) {
	if key != "" && !llamaCppKeyPolicy.Validate(key) {
		return nil, errors.New("llama.cpp: invalid API key format")
	}
	if client == nil {
		client = http.DefaultClient
	}
	// Le refus des redirections et l'absence de cookies valent même pour un client fourni.
	isolated := *client
	isolated.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	isolated.Jar = nil
	// Une génération locale peut dépasser le délai total du client HTTP.
	// Les opérations bornées utilisent leurs propres contextes et Échap annule le tour.
	isolated.Timeout = 0
	if trace != nil && key != "" {
		log := trace
		trace = func(format string, args ...any) {
			log("%s", strings.ReplaceAll(fmt.Sprintf(format, args...), key, "[redacted]"))
		}
	}
	return &llamaCpp{client: &isolated, key: key, trace: trace}, nil
}

func (c *llamaCpp) containsKey(text string) bool {
	return c.key != "" && strings.Contains(text, c.key)
}

func (c *llamaCpp) request(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, llamaCppOrigin+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("llama.cpp: could not prepare the request")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if path == llamaCppChat {
		req.Header.Set("Accept", "text/event-stream")
		// Ne pas permettre au transport de recréer le corps d'une génération.
		req.GetBody = nil
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	if c.trace != nil {
		c.trace("\n>>> %s %s\n", method, req.URL)
		if len(body) != 0 {
			var formatted bytes.Buffer
			if json.Indent(&formatted, body, "", "  ") == nil {
				c.trace("%s\n", formatted.Bytes())
			}
		}
	}
	generation := method == http.MethodPost && path == llamaCppChat
	if generation {
		cachemeta.ChatCompletions(ctx, body)
		agent.InferenceDispatched(ctx)
	}
	response, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("llama.cpp: request timed out: %w", context.DeadlineExceeded)
		}
		// Une erreur réseau brute peut contenir l'URL ou des données internes.
		return nil, errors.New("llama.cpp: could not connect to llama-server at " + llamaCppOrigin + " (is llama-server running?)")
	}
	if c.trace != nil {
		c.trace("<<< HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
	}
	return response, nil
}

func (c *llamaCpp) ListModels(ctx context.Context) ([]string, error) {
	response, err := c.request(ctx, http.MethodGet, llamaCppModels, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, llamaCppStatusError(response.StatusCode, llamaCppModels, "", readErrorBody(response))
	}
	data, err := readBody(response)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("llama.cpp: %w", err)
	}
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &catalog) != nil || catalog.Data == nil {
		return nil, errors.New("llama.cpp: invalid model list")
	}
	ids := make([]string, 0, len(catalog.Data))
	for _, entry := range catalog.Data {
		if entry.ID == "" {
			return nil, errors.New("llama.cpp: missing model ID in catalog")
		}
		ids = append(ids, entry.ID)
	}
	return ids, nil
}

func (c *llamaCpp) CheckModel(ctx context.Context, model string) (agent.ModelCapabilities, error) {
	if c.containsKey(model) {
		return agent.ModelCapabilities{}, errors.New("llama.cpp: do not pass the API key in -model")
	}
	// Seul le catalogue vérifie l'identifiant : aucune génération à la vérification.
	ids, err := c.ListModels(ctx)
	if err != nil {
		return agent.ModelCapabilities{}, err
	}
	if !slices.Contains(ids, model) {
		return agent.ModelCapabilities{}, fmt.Errorf("llama.cpp: %w: model %q not served by llama-server; use -provider llama-cpp -model '?'", agent.ErrModelUnavailable, model)
	}
	// Pas de fenêtre statique : meta.n_ctx_train est une limite d'entraînement.
	// Le format Chat Completions commun ne propose pas d'outils natifs ici.
	return agent.ModelCapabilities{
		Tools:            agent.ToolsUnsupported,
		Local:            true,
		ReasoningEfforts: c.reasoningEfforts(ctx, model),
	}, nil
}

// reasoningEfforts lit les capacités du gabarit sans déclencher le chargement
// d'un modèle routé. Une métadonnée absente ou inexploitable laisse le réglage
// indisponible sans invalider la vérification du modèle.
func (c *llamaCpp) reasoningEfforts(ctx context.Context, model string) []agent.ReasoningEffort {
	query := url.Values{}
	query.Set("model", model)
	query.Set("autoload", "false")
	response, err := c.request(ctx, http.MethodGet, llamaCppProps+"?"+query.Encode(), nil)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	data, err := readBody(response)
	if err != nil {
		return nil
	}
	var props struct {
		ChatTemplateCaps struct {
			SupportsReasoningEffort bool     `json:"supports_reasoning_effort"`
			Levels                  []string `json:"reasoning_effort_levels"`
		} `json:"chat_template_caps"`
	}
	if json.Unmarshal(data, &props) != nil || !props.ChatTemplateCaps.SupportsReasoningEffort {
		return nil
	}
	levels := make([]agent.ReasoningEffort, 0, len(props.ChatTemplateCaps.Levels)+1)
	for _, name := range props.ChatTemplateCaps.Levels {
		if level, ok := agent.ParseReasoningEffort(name); ok && level.IsEffortLevel() {
			levels = append(levels, level)
		}
	}
	levels = agent.NormalizeReasoningEfforts(levels)
	if len(levels) == 0 {
		return nil
	}
	// llama-server accepte aussi none pour désactiver enable_thinking.
	return agent.NormalizeReasoningEfforts(append(levels, agent.ReasoningNone))
}

func (*llamaCpp) CheckModelOnPick() bool { return true }

func (c *llamaCpp) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	if c.containsKey(model) {
		return agent.Usage{}, errors.New("llama.cpp: do not pass the API key in -model")
	}
	payload, err := chatcompletions.NewRequest(model, prompt)
	if err != nil {
		return agent.Usage{}, fmt.Errorf("llama.cpp: %w", err)
	}
	if prompt.Reasoning.IsEffortLevel() {
		payload.ReasoningEffort = string(prompt.Reasoning)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return agent.Usage{}, errors.New("llama.cpp: could not encode the request")
	}
	response, err := c.request(ctx, http.MethodPost, llamaCppChat, body)
	if err != nil {
		return agent.Usage{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return agent.Usage{}, llamaCppStatusError(response.StatusCode, llamaCppChat, model, readErrorBody(response))
	}
	usage, err := chatcompletions.ReadStream(ctx, response.Body, out, c.trace)
	if err != nil {
		return usage, fmt.Errorf("llama.cpp: %w", err)
	}
	return usage, nil
}

func readErrorBody(response *http.Response) []byte {
	data, err := io.ReadAll(io.LimitReader(response.Body, llamaCppErrorBody))
	if err != nil {
		return nil
	}
	return data
}

// llamaCppStatusError classe sans reprendre le message brut du serveur, qui peut
// contenir un extrait du prompt, des chemins internes ou la clé.
func llamaCppStatusError(status int, path, model string, body []byte) error {
	var problem struct {
		Error struct {
			Code json.RawMessage `json:"code"`
			Type string          `json:"type"`
			Text string          `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &problem)
	code, message, kind := "", strings.ToLower(problem.Error.Text), strings.ToLower(problem.Error.Type)
	_ = json.Unmarshal(problem.Error.Code, &code)
	code = strings.ToLower(code)

	switch {
	case status >= 300 && status < 400:
		return fmt.Errorf("llama.cpp: redirect refused (HTTP %d)", status)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return rejectKey(fmt.Sprintf("llama.cpp: API key rejected or missing (HTTP %d)", status))
	case status == http.StatusServiceUnavailable:
		if strings.Contains(message, "loading") {
			return errors.New("llama.cpp: model is still loading on llama-server (HTTP 503)")
		}
		return errors.New("llama.cpp: llama-server is unavailable (HTTP 503)")
	case typeIsContext(kind, code) || strings.Contains(message, "context") &&
		(strings.Contains(message, "exceed") || strings.Contains(message, "too long")):
		return fmt.Errorf("llama.cpp: %w", agent.ErrContextWindowExceeded)
	case status == http.StatusBadRequest && strings.Contains(message, "reasoning_effort") && strings.Contains(message, "not supported"):
		return fmt.Errorf("llama.cpp: reasoning effort rejected by the chat template (HTTP %d)", status)
	case path == llamaCppChat && (status == http.StatusNotFound ||
		(strings.Contains(message, "model") && strings.Contains(message, "not found"))):
		return fmt.Errorf("llama.cpp: %w: model %q not found (HTTP %d); use -provider llama-cpp -model '?'", agent.ErrModelUnavailable, model, status)
	case isTemplateError(message):
		return fmt.Errorf("llama.cpp: chat template incompatible with the conversation (HTTP %d); check the model template or --jinja on llama-server", status)
	default:
		return fmt.Errorf("llama.cpp: HTTP %d on %s", status, path)
	}
}

func typeIsContext(kind, code string) bool {
	return kind == "exceed_context_size_error" || kind == "context_length_exceeded" || code == "context_length_exceeded"
}

func isTemplateError(message string) bool {
	return strings.Contains(message, "chat template") || strings.Contains(message, "jinja") ||
		strings.Contains(message, "template is not supported") || strings.Contains(message, "failed to format input")
}
