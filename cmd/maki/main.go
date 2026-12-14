package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/openai"
	"github.com/necsus/maki/internal/ui"
)

func main() {
	providerName := flag.String("provider", "ollama", "fournisseur : ollama, omlx ou openai")
	model := flag.String("model", "", "identifiant du modèle")
	account := flag.String("account", "", "profil ChatGPT local (par défaut : default)")
	logout := flag.Bool("logout", false, "déconnecter le profil ChatGPT sélectionné")
	debug := flag.Bool("debug", false, "afficher les échanges HTTP sur stderr")
	flag.Parse()

	name := strings.TrimSpace(*model)
	if (*logout || *account != "") && *providerName != "openai" {
		fmt.Fprintln(os.Stderr, "maki : -account et -logout nécessitent -provider openai")
		os.Exit(2)
	}
	if (*logout && name != "") || (!*logout && name == "") || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Usage : go run ./cmd/maki [-provider ollama|omlx|openai] -model NOM [-account PROFIL] [-debug]")
		fmt.Fprintln(os.Stderr, "        go run ./cmd/maki -provider openai -logout [-account PROFIL]")
		os.Exit(2)
	}

	if err := run(*providerName, name, *account, *debug, *logout); err != nil {
		fmt.Fprintln(os.Stderr, "maki :", err)
		os.Exit(1)
	}
}

func run(providerName, model, account string, debug, logout bool) error {
	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()

	var trace func(string, ...any)
	if debug {
		var closeTrace func()
		trace, closeTrace = ui.NewTrace()
		defer closeTrace()
	}
	if account == "" {
		account = "default"
	}
	p, err := provider.New(providerName, account, client, trace)
	if err != nil {
		return err
	}
	session := ui.SessionInfo{Provider: providerName, Model: model, Profile: account}
	if debug || logout {
		if err := session.WriteProfile(os.Stderr); err != nil {
			return err
		}
	}
	ctx := context.Background()
	if remote, ok := p.(*openai.Provider); ok {
		if logout {
			if err := remote.Logout(ctx); err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "Profil ChatGPT déconnecté.")
			return nil
		}
		if err := remote.Connect(ctx); err != nil {
			return err
		}
	}
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	a, err := agent.New(checkCtx, p, model)
	cancel()
	if err != nil {
		return err
	}
	return ui.Run(ctx, a, session, debug)
}
