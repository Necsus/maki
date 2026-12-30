// Package copilot accède aux modèles du compte sans déléguer la conversation au CLI.
package copilot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/settings"
)

const (
	service   = "github.com/necsus/maki/copilot"
	deviceURL = "https://github.com/login/device"
	tokenURL  = "https://api.github.com/copilot_internal/v2/token"
)

var (
	clientIDPattern   = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,128}$`)
	deviceCodePattern = regexp.MustCompile(`^[A-Z0-9]{4}-[A-Z0-9]{4}$`)
	settingsKey       = "copilot-client-id"
	errKeyring        = errors.New("GitHub Copilot: system keychain unavailable")
)

type Provider struct {
	client         *http.Client
	clientID       string
	trace          func(string, ...any)
	mu             sync.Mutex
	github         string
	access         access
	routes         map[string]modelRoute
	catalogEfforts map[string][]agent.ReasoningEffort
}

type access struct {
	token, baseURL string
	expires        time.Time
}

func New(client *http.Client, trace func(string, ...any)) (*Provider, error) {
	path := settings.File()
	if path == "" {
		return nil, errors.New("GitHub Copilot: configuration directory unavailable")
	}
	id, err := settings.ReadKey(path, settingsKey)
	if err != nil {
		return nil, fmt.Errorf("GitHub Copilot: %w", err)
	}
	if !clientIDPattern.MatchString(id) {
		return nil, fmt.Errorf("GitHub Copilot: add the public client ID of Maki's GitHub app as %q in %s", settingsKey, path)
	}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Provider{client: &c, clientID: id, trace: trace}, nil
}

func (p *Provider) Logout() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := keyring.Delete(service, p.clientID); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errKeyring
	}
	p.github, p.access, p.routes = "", access{}, nil
	return nil
}

// Seul un lancement interactif explicite fournit une sortie pour le code d’appareil.
func (p *Provider) Connect(ctx context.Context, terminal io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	_, err := p.session(ctx, terminal)
	return err
}

func (p *Provider) session(ctx context.Context, terminal io.Writer) (access, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return access{}, err
	}
	if time.Until(p.access.expires) > 5*time.Minute {
		return p.access, nil
	}
	// Ne pas changer de compte en cours de conversation si le trousseau change.
	github := p.github
	if github == "" {
		var err error
		github, err = keyring.Get(service, p.clientID)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return access{}, errKeyring
		}
	}
	login := github == ""
	if login {
		if terminal == nil {
			return access{}, errors.New("GitHub Copilot: sign in first in a terminal using -provider copilot")
		}
		var err error
		github, err = p.deviceLogin(ctx, terminal)
		if err != nil {
			return access{}, err
		}
	}
	// Le temps laissé pour saisir le code ne prolonge pas l’échange de jeton.
	if terminal != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	a, err := p.exchange(ctx, github)
	if err != nil {
		return access{}, err
	}
	if err := ctx.Err(); err != nil {
		return access{}, err
	}
	if login && keyring.Set(service, p.clientID, github) != nil {
		return access{}, errKeyring
	}
	p.github, p.access = github, a
	return a, nil
}

func (p *Provider) deviceLogin(ctx context.Context, terminal io.Writer) (string, error) {
	form := url.Values{"client_id": {p.clientID}, "scope": {"read:user"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deviceURL+"/code", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var device oauth2.DeviceAuthResponse
	if err := p.readJSON(req, &device); err != nil {
		return "", fmt.Errorf("GitHub device code: %w", err)
	}
	if device.VerificationURI != deviceURL || !deviceCodePattern.MatchString(device.UserCode) || device.DeviceCode == "" ||
		device.Interval < 0 || device.Interval > 900 || !device.Expiry.After(time.Now()) {
		return "", errors.New("invalid or expired GitHub device code")
	}
	if _, err := fmt.Fprintf(terminal, "Authorize Maki at %s using code %s.\n", deviceURL, device.UserCode); err != nil {
		return "", err
	}
	cfg := oauth2.Config{ClientID: p.clientID, Endpoint: oauth2.Endpoint{
		TokenURL: "https://github.com/login/oauth/access_token", AuthStyle: oauth2.AuthStyleInParams,
	}}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, p.client)
	token, err := cfg.DeviceAccessToken(ctx, &device)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil || !token.Valid() {
		return "", errors.New("GitHub authorization denied, expired, or unavailable")
	}
	return token.AccessToken, nil
}

func (p *Provider) exchange(ctx context.Context, github string) (access, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
	if err != nil {
		return access{}, err
	}
	req.Header.Set("Authorization", "Bearer "+github)
	var result struct {
		Token     string `json:"token"`
		Expires   int64  `json:"expires_at"`
		Endpoints struct {
			API string `json:"api"`
		} `json:"endpoints"`
	}
	if err := p.readJSON(req, &result); err != nil {
		return access{}, fmt.Errorf("GitHub token exchange: %w", err)
	}
	a := access{token: result.Token, expires: time.Unix(result.Expires, 0), baseURL: result.Endpoints.API}
	if a.token == "" || !a.expires.After(time.Now()) {
		return access{}, errors.New("invalid or expired GitHub Copilot token")
	}
	if a.baseURL == "" {
		a.baseURL = "https://api.individual.githubcopilot.com"
		for field := range strings.SplitSeq(a.token, ";") {
			if proxy, ok := strings.CutPrefix(field, "proxy-ep="); ok {
				host, ok := strings.CutPrefix(proxy, "proxy.")
				if !ok {
					return access{}, errors.New("unrecognized GitHub Copilot proxy")
				}
				a.baseURL = "https://api." + host
				break
			}
		}
	}
	// Ni une URL fournie par le service ni un champ du jeton ne suffit à établir la confiance.
	a.baseURL = strings.TrimSuffix(a.baseURL, "/")
	switch a.baseURL {
	case "https://api.individual.githubcopilot.com", "https://api.business.githubcopilot.com", "https://api.enterprise.githubcopilot.com", "https://api.githubcopilot.com":
		return a, nil
	default:
		return access{}, errors.New("unrecognized GitHub Copilot destination")
	}
}
