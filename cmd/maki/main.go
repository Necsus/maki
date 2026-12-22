package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/copilot"
	"github.com/necsus/maki/internal/provider/openai"
	"github.com/necsus/maki/internal/ui"
)

type options struct {
	session ui.SessionInfo
	debug   bool
	logout  bool
	command string
}

func parseOptions(args []string) (options, error) {
	var opt options
	if len(args) == 1 && (args[0] == "--version" || args[0] == "update") {
		return options{command: args[0]}, nil
	}
	if len(args) == 2 && args[0] == "update" && (args[1] == "--check" || args[1] == "--rollback") {
		return options{command: args[1]}, nil
	}
	s := &opt.session
	flags := flag.NewFlagSet("maki", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&s.Provider, "provider", "", "")
	flags.StringVar(&s.Model, "model", "", "")
	flags.StringVar(&s.Profile, "account", "", "")
	flags.BoolVar(&opt.logout, "logout", false, "")
	flags.BoolVar(&opt.debug, "debug", false, "")
	if err := flags.Parse(args); err != nil {
		return opt, err
	}
	var explicitProvider bool
	flags.Visit(func(f *flag.Flag) { explicitProvider = explicitProvider || f.Name == "provider" })
	if explicitProvider && s.Provider != "ollama" && s.Provider != "omlx" && s.Provider != "openai" && s.Provider != "copilot" {
		return opt, fmt.Errorf("fournisseur %q inconnu ; choisir ollama, omlx, openai ou copilot avec -provider", s.Provider)
	}
	s.Model = strings.TrimSpace(s.Model)
	if s.Provider == "" && s.Model != "" {
		s.Provider = "ollama"
	}
	if s.Profile != "" && s.Provider != "openai" {
		return opt, errors.New("-account nécessite -provider openai")
	}
	if opt.logout && s.Provider != "openai" && s.Provider != "copilot" {
		return opt, errors.New("-logout nécessite -provider openai ou copilot")
	}
	if s.Provider == "copilot" && !opt.logout && s.Model == "" {
		return opt, errors.New("GitHub Copilot nécessite -model NOM ou -model '?' pour lister les modèles")
	}
	if opt.logout && s.Model != "" || flags.NArg() != 0 {
		return opt, errors.New("arguments incompatibles ou inattendus")
	}
	if s.Profile == "" {
		s.Profile = "default"
	}
	return opt, nil
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage : maki [-provider ollama|omlx|openai] [-model NOM] [-account PROFIL] [-debug]")
	fmt.Fprintln(w, "        maki -provider openai -logout [-account PROFIL]")
	fmt.Fprintln(w, "        maki -provider copilot -model NOM [-debug] (ou -model '?' pour le catalogue)")
	fmt.Fprintln(w, "        maki -provider copilot -logout")
	fmt.Fprintln(w, "        maki --version")
	fmt.Fprintln(w, "        maki update [--check|--rollback]")
}

func main() {
	opt, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		usage(os.Stdout)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "maki :", err)
		usage(os.Stderr)
		os.Exit(2)
	}
	if err := run(opt); err != nil {
		fmt.Fprintln(os.Stderr, "maki :", err)
		if errors.Is(err, ui.ErrModelRequired) {
			usage(os.Stderr)
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(opt options) error {
	if opt.command != "" {
		return runCommand(opt.command, os.Stdout)
	}
	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()

	var trace func(string, ...any)
	if opt.debug {
		var closeTrace func()
		trace, closeTrace = ui.NewTrace()
		defer closeTrace()
	}
	ctx := context.Background()
	if opt.logout && opt.session.Provider == "copilot" {
		remote, err := copilot.New(client, nil)
		if err != nil {
			return err
		}
		if err := remote.Logout(); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Session GitHub Copilot retirée du trousseau local.")
		return nil
	}
	if opt.logout {
		remote, err := openai.New(client, opt.session.Profile, trace)
		if err != nil {
			return err
		}
		if err := opt.session.WriteProfile(os.Stderr); err != nil {
			return err
		}
		if err := remote.Logout(ctx); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Profil ChatGPT déconnecté.")
		return nil
	}
	return ui.Run(ctx, opt.session, opt.debug, providerActions(client, opt.session.Profile, trace))
}

const catalogTimeout = 5 * time.Second

func catalog(p provider.Catalog) ui.Catalog {
	return ui.Catalog{
		List: func(ctx context.Context) ([]string, error) {
			ctx, cancel := context.WithTimeout(ctx, catalogTimeout)
			defer cancel()
			models, err := p.ListModels(ctx)
			if err != nil {
				return nil, err
			}
			return models, ctx.Err()
		},
		Open: func(ctx context.Context, model string) (*agent.Agent, error) {
			ctx, cancel := context.WithTimeout(ctx, catalogTimeout)
			defer cancel()
			a, err := agent.New(ctx, p, model)
			if err != nil {
				return nil, err
			}
			return a, ctx.Err()
		},
	}
}
