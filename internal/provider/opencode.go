package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/responses"
	"github.com/necsus/maki/internal/version"
)

const (
	openCodeOrigin    = "https://opencode.ai"
	openCodeModels    = "/v1/models"
	openCodeResponses = "/openai/v1/responses"
)

type openCode struct {
	client *http.Client
	key    string
	trace  func(string, ...any)
	goPlan bool
}

var openCodeBearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func newOpenCode(goPlan bool, client *http.Client, trace func(string, ...any)) (Catalog, error) {
	p := openCode{key: strings.TrimSpace(os.Getenv("OPENCODE_API_KEY")), trace: trace, goPlan: goPlan}
	if p.key == "" {
		return nil, fmt.Errorf("%s : définissez OPENCODE_API_KEY avec une clé de la Console", p.label())
	}
	if !openCodeBearerToken.MatchString(p.key) {
		return nil, fmt.Errorf("%s : format de OPENCODE_API_KEY invalide", p.label())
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

func (p openCode) label() string {
	if p.goPlan {
		return "OpenCode Go"
	}
	return "OpenCode"
}

func (p openCode) request(ctx context.Context, method, path string, body []byte, session string) (*http.Response, error) {
	base := openCodeOrigin + "/inference"
	if p.goPlan {
		base += "/go"
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%s : impossible de préparer la requête", p.label())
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
				p.trace("%s\n", strings.ReplaceAll(formatted.String(), session, "[masqué]"))
			}
		}
	}
	if method == http.MethodPost && path == openCodeResponses {
		agent.InferenceDispatched(ctx)
	}
	response, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s : délai dépassé : %w", p.label(), context.DeadlineExceeded)
		}
		// Une erreur de transport peut contenir des données d’authentification.
		return nil, fmt.Errorf("%s : impossible de joindre la passerelle", p.label())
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
		return nil, fmt.Errorf("%s : %w", p.label(), err)
	}
	return nil, openCodeHTTPError(response.StatusCode)
}

func openCodeHTTPError(status int) error {
	switch status {
	case http.StatusUnauthorized:
		return errors.New("OpenCode : clé OPENCODE_API_KEY refusée (HTTP 401)")
	case http.StatusPaymentRequired:
		return errors.New("OpenCode : solde de crédits insuffisant (HTTP 402)")
	case http.StatusForbidden:
		return errors.New("OpenCode : accès interdit (HTTP 403) ; vérifier les droits de la clé et l’accès au modèle")
	case http.StatusTooManyRequests:
		return errors.New("OpenCode : limite de requêtes atteinte (HTTP 429)")
	default:
		if status >= 300 && status < 400 {
			return fmt.Errorf("OpenCode : redirection refusée (HTTP %d)", status)
		}
		return fmt.Errorf("OpenCode : HTTP %d", status)
	}
}

func (p openCode) Chat(ctx context.Context, model string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	if p.trace != nil && (prompt.HasToolData() || len(prompt.Tools) != 0) {
		return agent.Usage{}, fmt.Errorf("%s : outils indisponibles en mode debug", p.label())
	}
	if prompt.SessionID == "" {
		return agent.Usage{}, fmt.Errorf("%s : identifiant de conversation manquant", p.label())
	}
	request := responses.NewRequest(model, prompt)
	store := false
	request.Store = &store
	body, err := json.Marshal(request)
	if err != nil {
		return agent.Usage{}, fmt.Errorf("%s : impossible d’encoder la requête", p.label())
	}
	if bytes.Contains(body, []byte(p.key)) {
		return agent.Usage{}, fmt.Errorf("%s : la requête contient la clé de la Console ; envoi refusé", p.label())
	}
	response, err := p.request(ctx, http.MethodPost, openCodeResponses, body, prompt.SessionID)
	if err != nil {
		return agent.Usage{}, err
	}
	defer response.Body.Close()
	var trace func(string, ...any)
	if p.trace != nil {
		redact := strings.NewReplacer(p.key, "[masqué]", prompt.SessionID, "[masqué]")
		trace = func(format string, args ...any) { p.trace("%s", redact.Replace(fmt.Sprintf(format, args...))) }
	}
	usage, err := responses.ReadStream(ctx, response.Body, out, trace)
	if err != nil {
		return usage, p.streamError(err, prompt.SessionID, len(prompt.Tools) != 0)
	}
	return usage, nil
}

func (p openCode) streamError(err error, session string, toolsOffered bool) error {
	var tools *agent.ToolRequests
	if errors.As(err, &tools) {
		if !toolsOffered {
			// Aucun outil n’est proposé. Ne pas transmettre ses arguments bruts à la vue.
			if tools.Cause == nil {
				return fmt.Errorf("%s : demande d’outil inattendue, non exécutée", p.label())
			}
			err = tools.Cause
		} else {
			for _, call := range tools.Calls {
				if p.containsSecret(call.CallID, session) || p.containsSecret(call.Name, session) || p.containsSecret(call.Arguments, session) {
					return fmt.Errorf("%s : demande d’outil refusée", p.label())
				}
			}
			if tools.Cause != nil {
				tools.Cause = p.plainStreamError(tools.Cause, session)
			}
			return fmt.Errorf("%s : %w", p.label(), tools)
		}
	}
	return p.plainStreamError(err, session)
}

func (p openCode) containsSecret(text, session string) bool {
	return strings.Contains(text, p.key) || strings.Contains(text, session)
}

func (p openCode) plainStreamError(err error, session string) error {
	var failure *responses.Failure
	if errors.As(err, &failure) {
		if err := failure.Unwrap(); err != nil {
			return fmt.Errorf("%s : %w", p.label(), err)
		}
		if p.goPlan {
			if reason := p.goReason(failure.Message, session); reason != "" {
				return fmt.Errorf("OpenCode Go : erreur de flux : %s", reason)
			}
		}
		err = errors.New("échec de la génération")
	}
	if p.containsSecret(err.Error(), session) {
		return fmt.Errorf("%s : erreur de flux", p.label())
	}
	return fmt.Errorf("%s : erreur de flux : %w", p.label(), err)
}
