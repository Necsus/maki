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
	"github.com/necsus/maki/internal/ui"
)

func main() {
	providerName := flag.String("provider", "ollama", "fournisseur local : ollama ou omlx")
	model := flag.String("model", "", "identifiant du modèle local")
	maxExchanges := flag.Int("history", 10, "nombre d’échanges précédents à conserver (0 : aucun)")
	debug := flag.Bool("debug", false, "afficher les échanges HTTP sur stderr")
	flag.Parse()

	name := strings.TrimSpace(*model)
	if name == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Usage : go run ./cmd/maki [-provider ollama|omlx] -model NOM [-history N] [-debug]")
		os.Exit(2)
	}
	if *maxExchanges < 0 {
		fmt.Fprintln(os.Stderr, "maki : -history doit être un entier positif ou nul")
		os.Exit(2)
	}

	if err := run(*providerName, name, *maxExchanges, *debug); err != nil {
		fmt.Fprintln(os.Stderr, "maki :", err)
		os.Exit(1)
	}
}

func run(providerName, model string, maxExchanges int, debug bool) error {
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
	p, err := provider.New(providerName, client, trace)
	if err != nil {
		return err
	}
	ctx := context.Background()
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	a, err := agent.New(checkCtx, p, model, maxExchanges)
	cancel()
	if err != nil {
		return err
	}
	return ui.Run(ctx, a)
}
