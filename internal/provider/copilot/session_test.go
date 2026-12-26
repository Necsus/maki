package copilot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
}

func testProvider(t *testing.T, roundTrip transport) *Provider {
	t.Helper()
	keyring.MockInit()
	t.Setenv("MAKI_COPILOT_CLIENT_ID", "maki-test")
	p, err := New(&http.Client{Transport: roundTrip}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDeviceLoginAndRenewal(t *testing.T) {
	var terminal, trace strings.Builder
	var exchanges, polls, catalogs int
	p := testProvider(t, func(r *http.Request) (*http.Response, error) {
		auth := r.Header.Get("Authorization")
		switch r.URL.String() {
		case deviceURL + "/code":
			if auth != "" || r.Method != "POST" || r.FormValue("client_id") != "maki-test" || r.FormValue("scope") != "read:user" {
				t.Fatal("demande de code invalide")
			}
			return reply(200, `{"verification_uri":"https://github.com/login/device","device_code":"private-device","user_code":"ABCD-EFGH","interval":1,"expires_in":60}`)
		case "https://github.com/login/oauth/access_token":
			if auth != "" || r.FormValue("device_code") != "private-device" || r.FormValue("client_id") != "maki-test" || !strings.Contains(terminal.String(), "ABCD-EFGH") {
				t.Fatal("échange avant affichage ou code invalide")
			}
			polls++
			if polls == 1 {
				return reply(200, `{"error":"authorization_pending"}`)
			}
			return reply(200, `{"access_token":"private-github","token_type":"bearer"}`)
		case tokenURL:
			checkClientIdentity(t, r)
			if auth != "Bearer private-github" || r.Method != "GET" {
				t.Fatal("échange sans jeton GitHub")
			}
			if exchanges == 0 {
				if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 5*time.Second {
					t.Fatal("échange après connexion sans délai propre")
				}
			}
			exchanges++
			return reply(200, fmt.Sprintf(`{"token":"private-%d;proxy-ep=proxy.business.githubcopilot.com","expires_at":%d}`, exchanges, time.Now().Add(time.Hour).Unix()))
		case "https://api.business.githubcopilot.com/models":
			if auth != fmt.Sprintf("Bearer private-%d;proxy-ep=proxy.business.githubcopilot.com", exchanges) || r.Method != "GET" {
				t.Fatal("jeton ou méthode incorrecte pour le catalogue")
			}
			catalogs++
			return reply(200, `{"data":[]}`)
		default:
			t.Fatalf("destination inattendue : %s", r.URL)
			return nil, nil
		}
	})
	p.trace = func(format string, args ...any) { fmt.Fprintf(&trace, format, args...) }
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	if err := p.Connect(ctx, &terminal); err != nil {
		t.Fatal(err)
	}
	if v, err := keyring.Get(service, p.clientID); err != nil || v != "private-github" {
		t.Fatal("le trousseau doit contenir seulement le jeton GitHub")
	}
	if _, err := p.ListModels(ctx); err != nil || exchanges != 1 {
		t.Fatalf("réutilisation : %v", err)
	}
	p.access.expires = time.Now().Add(4 * time.Minute)
	if _, err := p.ListModels(ctx); err != nil || exchanges != 2 || polls != 2 || catalogs != 2 {
		t.Fatalf("renouvellement : %v", err)
	}
	if strings.Contains(trace.String()+terminal.String(), "private-") || strings.Contains(trace.String(), "ABCD-EFGH") || !strings.Contains(terminal.String(), deviceURL) {
		t.Fatal("affichage ou traces de connexion incorrects")
	}
	other, err := New(p.client, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.ListModels(ctx); err != nil || exchanges != 3 || polls != 2 {
		t.Fatalf("reprise sans interaction : %v", err)
	}
	if err := other.Logout(); err != nil {
		t.Fatal(err)
	}
	if _, err := other.ListModels(ctx); err == nil || catalogs != 3 || exchanges != 3 {
		t.Fatal("session réutilisée après déconnexion")
	}
}

type deviceWriterFunc func([]byte) (int, error)

func (write deviceWriterFunc) Write(p []byte) (int, error) { return write(p) }

func TestDeviceLoginStopsWithoutSaving(t *testing.T) {
	for _, outcome := range []string{"annulation", "expiration"} {
		t.Run(outcome, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			p := testProvider(t, func(r *http.Request) (*http.Response, error) {
				switch r.URL.String() {
				case deviceURL + "/code":
					return reply(200, `{"verification_uri":"https://github.com/login/device","device_code":"private-device","user_code":"ABCD-EFGH","interval":1,"expires_in":60}`)
				case "https://github.com/login/oauth/access_token":
					if outcome == "expiration" {
						return reply(200, `{"error":"expired_token","error_description":"private-device"}`)
					}
				}
				t.Fatalf("requête inattendue : %s", r.URL)
				return nil, nil
			})
			p.trace = func(string, ...any) { t.Fatal("trace pendant la connexion") }
			display := deviceWriterFunc(func(b []byte) (int, error) {
				if text := string(b); !strings.Contains(text, "ABCD-EFGH") || strings.Contains(text, "private-device") {
					t.Fatal("affichage du code incorrect")
				}
				if outcome == "annulation" {
					cancel()
				}
				return len(b), nil
			})
			err := p.Connect(ctx, display)
			if outcome == "annulation" && !errors.Is(err, context.Canceled) ||
				outcome == "expiration" && (err == nil || !strings.Contains(err.Error(), "expired") || strings.Contains(err.Error(), "private-device")) {
				t.Fatalf("arrêt de la connexion : %v", err)
			}
			if _, err := keyring.Get(service, p.clientID); !errors.Is(err, keyring.ErrNotFound) {
				t.Fatal("un accès a été mémorisé")
			}
		})
	}
}

func TestDeviceLoginRejectsUntrustedOrInvalidCode(t *testing.T) {
	for _, body := range []string{
		`{"verification_uri":"https://example.org","user_code":"ABCD-EFGH","device_code":"private","expires_in":60}`,
		`{"verification_uri":"https://github.com/login/device","user_code":"\u001b[0m","device_code":"private","expires_in":60}`,
		`{"verification_uri":"https://github.com/login/device","user_code":"ABCD-EFGH","device_code":"private","expires_in":60,"interval":-1}`,
	} {
		var terminal strings.Builder
		p := testProvider(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != deviceURL+"/code" {
				t.Fatal("échange non autorisé")
			}
			return reply(200, body)
		})
		if err := p.Connect(t.Context(), &terminal); err == nil || terminal.Len() != 0 {
			t.Fatal("code invalide présenté à l’utilisateur")
		}
	}
}

func TestExchangeFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{401, "private"}, {403, "private"}, {200, `{"token":"private","expires_at":1}`},
		{200, `{"token":"private","expires_at":4102444800,"endpoints":{"api":"https://api.githubcopilot.com.example.org"}}`},
		{200, `{"token":"private;proxy-ep=proxy.example.org","expires_at":4102444800}`},
		{302, "private"},
	} {
		p := testProvider(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != tokenURL {
				t.Fatal("requête après un échec d’accès")
			}
			res, err := reply(tc.status, tc.body)
			res.Header.Set("Location", "https://example.org")
			return res, err
		})
		p.github = "private-github"
		if _, err := p.ListModels(t.Context()); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("échec ignoré ou bavard")
		}
	}
}

func TestNoImplicitLogin(t *testing.T) {
	p := testProvider(t, func(*http.Request) (*http.Response, error) { t.Fatal("appel réseau inattendu"); return nil, nil })
	if _, err := p.ListModels(t.Context()); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatal(err)
	}
	keyring.MockInitWithError(errors.New("private"))
	if err := p.Connect(t.Context(), io.Discard); !errors.Is(err, errKeyring) {
		t.Fatal(err)
	}
	t.Setenv("MAKI_COPILOT_CLIENT_ID", "")
	if _, err := New(p.client, nil); err == nil {
		t.Fatal("identité OAuth manquante acceptée")
	}
}
