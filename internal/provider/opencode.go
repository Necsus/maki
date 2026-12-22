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
	openCodeModels    = "/inference/v1/models"
	openCodeResponses = "/inference/openai/v1/responses"
)

type openCode struct {
	client *http.Client
	key    string
	trace  func(string, ...any)
}

var openCodeBearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func newOpenCode(client *http.Client, trace func(string, ...any)) (Catalog, error) {
	key := strings.TrimSpace(os.Getenv("OPENCODE_API_KEY"))
	if key == "" {
		return nil, errors.New("OpenCode : définissez OPENCODE_API_KEY avec une clé de la Console")
	}
	if !openCodeBearerToken.MatchString(key) {
		return nil, errors.New("OpenCode : format de OPENCODE_API_KEY invalide")
	}
	if client == nil {
		client = http.DefaultClient
	}
	isolated := *client
	isolated.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	isolated.Jar = nil
	return openCode{client: &isolated, key: key, trace: trace}, nil
}

func (p openCode) request(ctx context.Context, method, path string, body []byte, session string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, openCodeOrigin+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("OpenCode : impossible de préparer la requête")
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
	response, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("OpenCode : délai dépassé : %w", context.DeadlineExceeded)
		}
		// Une erreur de transport peut contenir des données d’authentification.
		return nil, errors.New("OpenCode : impossible de joindre la passerelle")
	}
	if p.trace != nil {
		p.trace("<<< HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	response.Body.Close()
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
	if prompt.SessionID == "" {
		return agent.Usage{}, errors.New("OpenCode : identifiant de conversation manquant")
	}
	request := responses.NewRequest(model, prompt)
	store := false
	request.Store = &store
	body, err := json.Marshal(request)
	if err != nil {
		return agent.Usage{}, errors.New("OpenCode : impossible d’encoder la requête")
	}
	if bytes.Contains(body, []byte(p.key)) {
		return agent.Usage{}, errors.New("OpenCode : la requête contient la clé de la Console ; envoi refusé")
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
		return agent.Usage{}, p.streamError(err, prompt.SessionID)
	}
	return usage, nil
}

func (p openCode) streamError(err error, session string) error {
	var tools *agent.ToolRequests
	if errors.As(err, &tools) {
		// Aucun outil n’est proposé. Ne pas transmettre ses arguments bruts à la vue.
		if tools.Cause == nil {
			return errors.New("OpenCode : demande d’outil inattendue, non exécutée")
		}
		err = tools.Cause
	}
	var failure *responses.Failure
	if errors.As(err, &failure) {
		err = errors.New("échec de la génération") // Le code distant n’est pas utilisé.
	}
	if strings.Contains(err.Error(), p.key) || strings.Contains(err.Error(), session) {
		return errors.New("OpenCode : erreur de flux")
	}
	return fmt.Errorf("OpenCode : erreur de flux : %w", err)
}
