package openai

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"time"

	"golang.org/x/oauth2"
)

const callbackPath = "/auth/callback"

type attempt struct {
	hostID, clientID       string
	state, nonce, verifier string
}

type grant struct {
	clientID, code, redirect string
	err                      error
}

func (a attempt) authorizationURL(redirect string) string {
	cfg := oauth2.Config{
		ClientID:    a.clientID,
		RedirectURL: redirect,
		Endpoint:    oauth2.Endpoint{AuthURL: issuer + "/api/accounts/authorize"},
		Scopes:      []string{"openid", "profile", "email", "offline_access", "resource.invoke", planScope},
	}
	opts := []oauth2.AuthCodeOption{
		oauth2.S256ChallengeOption(a.verifier),
		oauth2.SetAuthURLParam("resource", apiURL),
		oauth2.SetAuthURLParam("nonce", a.nonce),
		oauth2.SetAuthURLParam("ext_agent_host_id", a.hostID),
	}
	if cfg.ClientID == "" {
		cfg.ClientID = "dynamic_agent_client"
		opts = append(opts, oauth2.SetAuthURLParam("agent_name_hint", "Maki"))
	}
	return cfg.AuthCodeURL(a.state, opts...)
}

func (a attempt) callback(redirect string, q url.Values) grant {
	if len(q["state"]) != 1 || q.Get("state") != a.state {
		return grant{err: errors.New("état OAuth incorrect")}
	}
	if q.Has("error") {
		return grant{err: errors.New("connexion ChatGPT refusée ou annulée")}
	}
	clientID := q.Get("client_id")
	if a.clientID != "" && !q.Has("client_id") {
		clientID = a.clientID
	}
	if len(q["client_id"]) > 1 || clientID == "" || clientID == "dynamic_agent_client" || (a.clientID != "" && a.clientID != clientID) {
		return grant{err: errors.New("identifiant d’enregistrement ChatGPT absent ou inattendu")}
	}
	if len(q["code"]) != 1 || q.Get("code") == "" {
		return grant{err: errors.New("code OAuth absent ou ambigu")}
	}
	return grant{clientID: clientID, code: q.Get("code"), redirect: redirect}
}

func browserConsent(ctx context.Context, a attempt) grant {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return grant{err: errors.New("impossible d’ouvrir le retour OAuth local")}
	}
	defer listener.Close()
	host := listener.Addr().String()
	redirect := "http://" + host + callbackPath
	result := make(chan grant, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Host != host || r.URL.Path != callbackPath {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		g := a.callback(redirect, r.URL.Query())
		if g.err != nil {
			http.Error(w, "Autorisation refusée. Retournez dans Maki.", http.StatusBadRequest)
		} else {
			io.WriteString(w, "Retournez dans Maki pour vérifier la connexion.")
		}
		select {
		case result <- g:
		default:
		}
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 16 << 10}
	server.SetKeepAlivesEnabled(false)
	defer server.Close()
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	fmt.Fprintln(os.Stderr, "Continue with ChatGPT : autorise Maki dans ton navigateur pour utiliser ton forfait.")
	if err := openBrowser(ctx, a.authorizationURL(redirect)); err != nil {
		return grant{err: errors.New("impossible d’ouvrir le navigateur système pour ChatGPT")}
	}
	select {
	case g := <-result:
		finish, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := server.Shutdown(finish); err != nil {
			return grant{err: errors.New("fermeture du retour OAuth impossible")}
		}
		return g
	case <-stopped:
		return grant{err: errors.New("retour OAuth interrompu")}
	case <-ctx.Done():
		return grant{err: errors.New("délai de connexion ChatGPT dépassé ou connexion annulée")}
	}
}

func openBrowser(ctx context.Context, address string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "/usr/bin/open", address).Run()
	case "windows":
		return exec.CommandContext(ctx, "rundll32.exe", "url.dll,FileProtocolHandler", address).Run()
	default:
		return exec.CommandContext(ctx, "xdg-open", address).Run()
	}
}
