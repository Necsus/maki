package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/necsus/maki/internal/agent"
)

const (
	issuer    = "https://auth.openai.com"
	apiURL    = "https://api.openai.com/v1"
	tokenURL  = issuer + "/api/accounts/oauth/token"
	planScope = "chatgpt.tokens.use.direct"
)

type Provider struct {
	client  *http.Client
	account string
	dir     string
	trace   func(string, ...any)
	consent func(context.Context, attempt) grant
	keys    oidc.KeySet
	catalog *reasoningCache
}

type reasoningCache struct {
	mu      sync.Mutex
	efforts map[string][]agent.ReasoningEffort
}

func New(client *http.Client, account string, trace func(string, ...any)) (*Provider, error) {
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}$`).MatchString(account) {
		return nil, errors.New("invalid ChatGPT profile: use 1 to 48 ASCII letters, digits, underscores, or hyphens")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	ctx := oidc.ClientContext(context.Background(), client)
	return &Provider{
		client: client, account: account, trace: trace, dir: filepath.Join(dir, "maki"),
		consent: browserConsent, keys: oidc.NewRemoteKeySet(ctx, issuer+"/.well-known/jwks.json"),
		catalog: &reasoningCache{},
	}, nil
}

func (p *Provider) Connect(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	_, err := p.token(ctx, true)
	return err
}

var errExpired = errors.New("ChatGPT session expired: restart Maki to sign in again")

// Une conversation déjà ouverte ne doit pas déclencher une nouvelle connexion.
func (p *Provider) token(ctx context.Context, interactive bool) (string, error) {
	var access string
	err := p.withProfile(func(v *vault, s *profile) error {
		if s.Access != "" && time.Until(s.Expires) > 30*time.Second {
			access = s.Access
			return nil
		}
		if s.Refresh != "" {
			err := p.refresh(ctx, s)
			if err != nil && !errors.Is(err, errExpired) {
				return err
			}
			if err != nil {
				s.clearTokens()
			}
			if err := v.save(); err != nil {
				return err
			}
		}
		if s.Access == "" {
			if !interactive {
				return errExpired
			}
			if err := p.login(ctx, v, s); err != nil {
				return err
			}
		}
		access = s.Access
		return nil
	})
	return access, err
}

func (p *Provider) login(ctx context.Context, v *vault, s *profile) error {
	a := attempt{hostID: v.HostID, clientID: s.ClientID, state: oauth2.GenerateVerifier(), nonce: oauth2.GenerateVerifier(), verifier: oauth2.GenerateVerifier()}
	g := p.consent(ctx, a)
	if g.err != nil {
		return g.err
	}
	if s.ClientID == "" {
		s.ClientID = g.clientID
		if err := v.save(); err != nil {
			return err
		}
	}
	cfg := oauth2.Config{ClientID: s.ClientID, RedirectURL: g.redirect, Endpoint: oauth2.Endpoint{
		TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams,
	}}
	ctx = oidc.ClientContext(ctx, p.client)
	token, err := cfg.Exchange(ctx, g.code, oauth2.VerifierOption(a.verifier), oauth2.SetAuthURLParam("resource", apiURL))
	if err != nil {
		return errors.New("ChatGPT OAuth exchange rejected or unavailable: restart sign-in")
	}
	raw, _ := token.Extra("id_token").(string)
	verifier := oidc.NewVerifier(issuer, p.keys, &oidc.Config{ClientID: s.ClientID})
	id, err := verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != a.nonce || id.Subject == "" || (s.Subject != "" && s.Subject != id.Subject) {
		return errors.New("ChatGPT identity invalid or different from the selected profile")
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
	}
	if err := id.Claims(&claims); err != nil || (claims.AuthorizedParty != "" && claims.AuthorizedParty != s.ClientID) {
		return errors.New("unauthorized ChatGPT OAuth client")
	}
	scope, _ := token.Extra("scope").(string)
	if !hasPlan(scope) {
		return errors.New("ChatGPT subscription use not authorized: check permissions in ChatGPT")
	}
	if !strings.EqualFold(token.TokenType, "Bearer") || !token.Valid() || token.Expiry.IsZero() || token.RefreshToken == "" {
		return errors.New("incomplete or expired ChatGPT session")
	}
	s.Subject, s.Scope = id.Subject, scope
	s.Access, s.Refresh, s.Expires = token.AccessToken, token.RefreshToken, token.Expiry
	return v.save()
}

func hasPlan(scope string) bool {
	scopes := strings.Fields(scope)
	return slices.Contains(scopes, planScope) && slices.Contains(scopes, "resource.invoke")
}

// OpenAI exige resource aussi au renouvellement, contrairement au flux par
// défaut de oauth2.Config.TokenSource. Le serveur peut faire tourner le jeton.
func (p *Provider) refresh(ctx context.Context, s *profile) error {
	resp, err := p.postForm(ctx, tokenURL, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {s.ClientID},
		"refresh_token": {s.Refresh}, "resource": {apiURL},
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Type    string `json:"token_type"`
		Expires int64  `json:"expires_in"`
		Scope   string `json:"scope"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&t); err != nil {
		return errors.New("invalid ChatGPT refresh response")
	}
	switch t.Error {
	case "invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
		return errExpired
	}
	if resp.StatusCode != http.StatusOK || t.Error != "" || t.Access == "" || !strings.EqualFold(t.Type, "Bearer") || t.Expires <= 0 {
		return errors.New("could not refresh the ChatGPT session, try again later")
	}
	if t.Scope != "" {
		s.Scope = t.Scope
	}
	if !hasPlan(s.Scope) {
		return errExpired
	}
	if t.Refresh != "" {
		s.Refresh = t.Refresh
	}
	s.Access, s.Expires = t.Access, time.Now().Add(time.Duration(t.Expires)*time.Second)
	return nil
}

func (p *Provider) postForm(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("invalid OAuth request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, errors.New("ChatGPT OAuth service unreachable")
	}
	return resp, nil
}

func (p *Provider) Logout(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return p.withProfile(func(v *vault, s *profile) error {
		if s.Refresh == "" {
			return nil
		}
		revoked := p.revoke(ctx, s)
		s.clearTokens()
		if err := v.save(); err != nil {
			return errors.New("could not clear the local session; also check your ChatGPT settings")
		}
		if !revoked {
			return errors.New("signed out locally, remote revocation unconfirmed: check your ChatGPT settings")
		}
		return nil
	})
}

func (p *Provider) revoke(ctx context.Context, s *profile) bool {
	for i := range 2 {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(500 * time.Millisecond):
			}
		}
		resp, err := p.postForm(ctx, issuer+"/api/accounts/oauth/revoke", url.Values{
			"token": {s.Refresh}, "token_type_hint": {"refresh_token"}, "client_id": {s.ClientID},
		})
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return resp.StatusCode == http.StatusOK
			}
		}
	}
	return false
}
