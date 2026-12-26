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
		return grant{err: errors.New("OAuth state mismatch")}
	}
	if q.Has("error") {
		return grant{err: errors.New("ChatGPT sign-in denied or canceled")}
	}
	clientID := q.Get("client_id")
	if a.clientID != "" && !q.Has("client_id") {
		clientID = a.clientID
	}
	if len(q["client_id"]) > 1 || clientID == "" || clientID == "dynamic_agent_client" || (a.clientID != "" && a.clientID != clientID) {
		return grant{err: errors.New("missing or unexpected ChatGPT registration ID")}
	}
	if len(q["code"]) != 1 || q.Get("code") == "" {
		return grant{err: errors.New("missing or ambiguous OAuth code")}
	}
	return grant{clientID: clientID, code: q.Get("code"), redirect: redirect}
}

func browserConsent(ctx context.Context, a attempt) grant {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return grant{err: errors.New("could not open the local OAuth callback")}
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
			http.Error(w, "Authorization denied. Return to Maki.", http.StatusBadRequest)
		} else {
			io.WriteString(w, "Return to Maki to verify your sign-in.")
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
	fmt.Fprintln(os.Stderr, "Continue with ChatGPT: authorize Maki in your browser to use your subscription.")
	if err := openBrowser(ctx, a.authorizationURL(redirect)); err != nil {
		return grant{err: errors.New("could not open the system browser for ChatGPT")}
	}
	select {
	case g := <-result:
		finish, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := server.Shutdown(finish); err != nil {
			return grant{err: errors.New("could not close the OAuth callback")}
		}
		return g
	case <-stopped:
		return grant{err: errors.New("OAuth callback interrupted")}
	case <-ctx.Done():
		return grant{err: errors.New("ChatGPT sign-in timed out or was canceled")}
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
