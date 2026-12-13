package openai

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	return f(req)
}

func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// Le vérificateur OIDC réel contrôle les claims. Ce double remplace uniquement
// la vérification cryptographique, sans créer de clé ni joindre le serveur JWKS.
type testKeys struct{ reject bool }

func (k testKeys) VerifySignature(_ context.Context, jwt string) ([]byte, error) {
	if k.reject {
		return nil, errors.New("signature refusée")
	}
	return base64.RawURLEncoding.DecodeString(strings.Split(jwt, ".")[1])
}

func testProvider(t *testing.T) *Provider {
	t.Helper()
	keyring.MockInit()
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("requête inattendue : %s", r.URL.Path)
		return nil, errors.New("requête inattendue")
	})}
	p, err := New(client, "perso", nil)
	if err != nil {
		t.Fatal(err)
	}
	p.dir = t.TempDir()
	p.keys = testKeys{}
	p.consent = func(context.Context, attempt) grant {
		t.Fatal("le navigateur ne devait pas être sollicité")
		return grant{}
	}
	return p
}

const testScopes = "openid resource.invoke chatgpt.tokens.use.direct"

func simulateLogin(t *testing.T, p *Provider, change func(map[string]any), scopes string) {
	t.Helper()
	const redirect = "http://127.0.0.1:12345/auth/callback"
	var pending attempt
	p.consent = func(_ context.Context, a attempt) grant {
		pending = a
		u, err := url.Parse(a.authorizationURL(redirect))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		challenge := sha256.Sum256([]byte(a.verifier))
		if u.Host != "auth.openai.com" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) || q.Get("resource") != apiURL || !hasPlan(q.Get("scope")) {
			t.Fatal("contrat d’autorisation ou PKCE invalide")
		}
		if q.Get("ext_agent_host_id") == "" || q.Get("nonce") != a.nonce || a.nonce == "" || a.state == "" {
			t.Fatal("paramètres anti-rejeu manquants")
		}
		params := url.Values{"state": {q.Get("state")}, "code": {"test-code"}}
		if a.clientID == "" {
			if q.Get("client_id") != "dynamic_agent_client" || q.Get("agent_name_hint") != "Maki" {
				t.Fatal("enregistrement initial incorrect")
			}
			params.Set("client_id", "client-test")
		} else if q.Get("client_id") != "client-test" || q.Has("agent_name_hint") {
			t.Fatal("enregistrement existant non réutilisé")
		}
		return a.callback(redirect, params)
	}
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != tokenURL || r.Method != http.MethodPost || r.ParseForm() != nil || r.PostForm.Get("client_id") != "client-test" || r.PostForm.Get("code_verifier") != pending.verifier || r.PostForm.Get("redirect_uri") != redirect || r.PostForm.Get("resource") != apiURL || r.PostForm.Get("code") != "test-code" {
			t.Fatal("échange OAuth incorrect")
		}
		claims := map[string]any{"iss": issuer, "aud": "client-test", "sub": "subject", "nonce": pending.nonce, "exp": time.Now().Add(time.Hour).Unix()}
		if change != nil {
			change(claims)
		}
		data, err := json.Marshal(claims)
		if err != nil {
			t.Fatal(err)
		}
		encode := base64.RawURLEncoding.EncodeToString
		jwt := encode([]byte(`{"alg":"RS256"}`)) + "." + encode(data) + ".AA"
		return reply(200, fmt.Sprintf(`{"token_type":"Bearer","id_token":%q,"access_token":"test-access","refresh_token":"test-refresh","expires_in":3600,"scope":%q}`, jwt, scopes))
	})
}

func TestLoginRejected(t *testing.T) {
	for _, field := range []string{"nonce", "iss", "aud", "sub", "exp", "azp", "signature", "scope"} {
		t.Run(field, func(t *testing.T) {
			p := testProvider(t)
			p.keys = testKeys{reject: field == "signature"}
			scopes := testScopes
			if field == "scope" {
				scopes = "openid resource.invoke"
			}
			simulateLogin(t, p, func(c map[string]any) {
				switch field {
				case "exp":
					c[field] = 1
				case "azp":
					c[field] = "autre-client"
				case "nonce", "iss", "aud", "sub":
					c[field] = ""
				}
			}, scopes)
			if err := p.Connect(t.Context()); err == nil || strings.Contains(err.Error(), "test-access") {
				t.Fatal("connexion invalide non rejetée ou erreur sensible")
			}
			if _, err := p.token(t.Context(), false); !errors.Is(err, errExpired) {
				t.Fatal("session non validée conservée")
			}
		})
	}
}

func TestCallback(t *testing.T) {
	a := attempt{state: "state"}
	for _, query := range []string{"state=bad&code=x&client_id=id", "state=state&error=access_denied", "state=state&code=x", "state=state&code=x&code=y&client_id=id"} {
		q, err := url.ParseQuery(query)
		if err != nil || a.callback("", q).err == nil {
			t.Errorf("retour accepté : %s", query)
		}
	}
	a.clientID = "client-test"
	if a.callback("", url.Values{"state": {a.state}, "client_id": {"autre"}, "code": {"x"}}).err == nil {
		t.Fatal("changement de client accepté")
	}
	p := testProvider(t)
	p.consent = func(_ context.Context, a attempt) grant {
		return a.callback("", url.Values{"state": {a.state}, "error": {"access_denied"}})
	}
	if err := p.Connect(t.Context()); err == nil || !strings.Contains(err.Error(), "refusée") {
		t.Fatalf("refus non signalé : %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	p := testProvider(t)
	simulateLogin(t, p, nil, testScopes)
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(p.dir, "openai.enc"))
	if err != nil || strings.Contains(string(data), "test-access") || strings.Contains(string(data), "test-refresh") {
		t.Fatal("session non chiffrée ou absente")
	}
	p.consent = func(context.Context, attempt) grant { t.Fatal("reconnexion inattendue"); return grant{} }
	if err := p.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	other := *p
	other.account = "autre"
	if _, err := other.token(t.Context(), false); !errors.Is(err, errExpired) {
		t.Fatal("session partagée entre profils")
	}
	var host string
	if err := p.withProfile(func(v *vault, s *profile) error {
		host = v.HostID
		s.Expires = time.Now()
		return v.save()
	}); err != nil {
		t.Fatal(err)
	}
	p.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.ParseForm() != nil || r.Form.Get("client_id") != "client-test" {
			t.Fatal("client OAuth incorrect")
		}
		if r.URL.String() == tokenURL && r.Form.Get("refresh_token") == "test-refresh" && r.Form.Get("resource") == apiURL {
			return reply(200, `{"access_token":"new-access","refresh_token":"new-refresh","token_type":"Bearer","expires_in":3600}`)
		}
		if r.URL.String() == issuer+"/api/accounts/oauth/revoke" && r.Form.Get("token") == "new-refresh" {
			return reply(200, "")
		}
		t.Fatalf("requête inattendue : %s", r.URL.Path)
		return nil, nil
	})
	if token, err := p.token(t.Context(), false); err != nil || token != "new-access" {
		t.Fatalf("rotation échouée : %v", err)
	}
	if err := p.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := p.withProfile(func(v *vault, s *profile) error {
		if s.Refresh != "" || s.Access != "" || s.ClientID != "client-test" || v.HostID != host {
			t.Fatal("déconnexion incomplète ou enregistrement perdu")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	simulateLogin(t, p, func(c map[string]any) { c["sub"] = "autre" }, testScopes)
	if err := p.Connect(t.Context()); err == nil {
		t.Fatal("identité différente acceptée à la reconnexion")
	}
}

func TestVaultLockAndIntegrity(t *testing.T) {
	p := testProvider(t)
	if err := p.withProfile(func(v *vault, _ *profile) error {
		if _, err := p.token(t.Context(), false); err == nil || !strings.Contains(err.Error(), "verrou") {
			t.Fatalf("accès concurrent non bloqué : %v", err)
		}
		return os.WriteFile(v.path, []byte("données altérées"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.Connect(t.Context()); err == nil || !strings.Contains(err.Error(), "illisibles") {
		t.Fatalf("altération du fichier non détectée : %v", err)
	}
}

func TestUnavailableKeyring(t *testing.T) {
	p := testProvider(t)
	keyring.MockInitWithError(errors.New("trousseau indisponible"))
	if err := p.Connect(t.Context()); err == nil {
		t.Fatal("connexion sans trousseau")
	}
	if _, err := os.Stat(filepath.Join(p.dir, "openai.enc")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("fichier de session inattendu")
	}
}
