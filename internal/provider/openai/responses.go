package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func (p *Provider) request(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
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
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, errors.New("service ChatGPT inaccessible ou délai dépassé")
	}
	if p.trace != nil {
		p.trace("<<< HTTP %d %s\n", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		var problem struct {
			Error apiError `json:"error"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&problem); err != nil {
			return nil, apiFailure(resp.StatusCode, "")
		}
		return nil, apiFailure(resp.StatusCode, problem.Error.Code)
	}
	return resp, nil
}

func (p *Provider) CheckModel(ctx context.Context, model string) error {
	resp, err := p.request(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var catalog struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&catalog); err != nil || catalog.Models == nil {
		return errors.New("catalogue de modèles ChatGPT invalide")
	}
	var available []string
	for _, m := range catalog.Models {
		if m.Visibility != "list" || m.Slug == "" {
			continue
		}
		if m.Slug == model {
			return nil
		}
		available = append(available, fmt.Sprintf("%q", m.Slug))
	}
	if len(available) == 0 {
		return errors.New("aucun modèle accessible pour ce profil ChatGPT")
	}
	return fmt.Errorf("modèle %q indisponible pour ce profil ChatGPT ; modèles accessibles : %s", model, strings.Join(available, ", "))
}

func (p *Provider) Chat(ctx context.Context, model string, messages []agent.Message, out io.Writer) error {
	body, err := json.Marshal(struct {
		Model  string          `json:"model"`
		Input  []agent.Message `json:"input"`
		Store  bool            `json:"store"`
		Stream bool            `json:"stream"`
	}{Model: model, Input: messages, Store: false, Stream: true})
	if err != nil {
		return errors.New("encodage de la requête ChatGPT impossible")
	}
	resp, err := p.request(ctx, http.MethodPost, "/responses", body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return p.readStream(resp.Body, out)
}

type apiError struct {
	Code string `json:"code"`
}

func apiFailure(status int, code string) error {
	switch {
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

// Une coupure peut survenir après le dernier fragment : attendre response.completed.
func (p *Provider) readStream(r io.Reader, out io.Writer) error {
	const maxAnswer = 1 << 20
	const maxEvent = 4 << 20
	scanner := bufio.NewScanner(io.LimitReader(r, 32<<20))
	scanner.Buffer(make([]byte, 4096), maxEvent)
	var data strings.Builder
	var written int
	var hasText bool
	for scanner.Scan() {
		line := scanner.Text()
		if value, ok := strings.CutPrefix(line, "data:"); ok {
			if data.Len()+len(value)+1 > maxEvent {
				return errors.New("événement ChatGPT trop volumineux")
			}
			data.WriteString(strings.TrimPrefix(value, " "))
			data.WriteByte('\n')
		}
		if line != "" || data.Len() == 0 {
			continue
		}
		var event struct {
			Type     string   `json:"type"`
			Delta    string   `json:"delta"`
			Code     string   `json:"code"`
			Error    apiError `json:"error"`
			Response struct {
				Error apiError `json:"error"`
			} `json:"response"`
		}
		if err := json.Unmarshal([]byte(data.String()), &event); err != nil {
			return errors.New("événement ChatGPT invalide")
		}
		data.Reset()
		// Ne pas recopier les objets SSE bruts : ils peuvent inclure des métadonnées sensibles.
		if p.trace != nil {
			if event.Type == "response.output_text.delta" {
				p.trace("<<< SSE %q delta=%q\n", event.Type, event.Delta)
			} else {
				p.trace("<<< SSE %q\n", event.Type)
			}
		}
		switch event.Type {
		case "response.output_text.delta":
			if event.Delta == "" {
				continue
			}
			if written+len(event.Delta) > maxAnswer {
				return errors.New("réponse ChatGPT trop volumineuse")
			}
			n, err := io.WriteString(out, event.Delta)
			if err != nil {
				return err
			}
			if n != len(event.Delta) {
				return io.ErrShortWrite
			}
			written += n
			hasText = hasText || strings.TrimSpace(event.Delta) != ""
		case "response.failed":
			return apiFailure(0, event.Response.Error.Code)
		case "error":
			if event.Code == "" {
				event.Code = event.Error.Code
			}
			return apiFailure(0, event.Code)
		case "response.incomplete":
			return errors.New("réponse ChatGPT incomplète")
		case "response.completed":
			if !hasText {
				return errors.New("réponse ChatGPT vide")
			}
			return nil
		}
	}
	if scanner.Err() != nil {
		return errors.New("lecture du flux ChatGPT impossible")
	}
	return errors.New("flux ChatGPT interrompu avant confirmation")
}
