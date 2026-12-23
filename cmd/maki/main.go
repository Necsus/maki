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
	tools := flags.String("tools", "", "")
	if err := flags.Parse(args); err != nil {
		return opt, err
	}
	var explicitProvider bool
	var selectedTools *string
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "provider":
			explicitProvider = true
		case "tools":
			selectedTools = tools
		}
	})
	if explicitProvider {
		switch s.Provider {
		case "ollama", "omlx", "openai", "copilot", "opencode", "opencode-go":
		default:
			return opt, fmt.Errorf("fournisseur %q inconnu ; choisir ollama, omlx, openai, copilot, opencode ou opencode-go avec -provider", s.Provider)
		}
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
	if opt.logout && s.Model != "" || flags.NArg() != 0 {
		return opt, errors.New("arguments incompatibles ou inattendus")
	}
	if s.Profile == "" {
		s.Profile = "default"
	}
	var err error
	s.Tools, err = agent.SelectTools(agent.NativeTools(), selectedTools)
	return opt, err
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage : maki [-provider ollama|omlx|openai|copilot|opencode|opencode-go] [-model NOM] [-account PROFIL] [-tools NOM,...] [-debug]")
	fmt.Fprintln(w, "        maki -provider openai -logout [-account PROFIL]")
	fmt.Fprintln(w, "        maki -provider copilot -logout")
	fmt.Fprintln(w, "        En plein écran, -provider seul ouvre son catalogue, y compris opencode (à l’usage) et opencode-go (forfait).")
	fmt.Fprintln(w, "        -model est obligatoire hors plein écran.")
	fmt.Fprintln(w, "        En plein écran, les outils peuvent envoyer des noms ou extraits et edit ou write peuvent écrire sans confirmation dans leur périmètre ; les exceptions demandent un accord.")
	fmt.Fprintln(w, "        -tools= désactive les outils au lancement ; /tools change ce choix pendant la session.")
	fmt.Fprintln(w, "        Avec les deux offres OpenCode ou Copilot, -model '?' liste les modèles sans génération.")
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
		if err := logoutCopilot(client); err != nil {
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
	actions := providerActions(client, opt.session.Profile, trace)
	if (opt.session.Provider == "opencode" || opt.session.Provider == "opencode-go") && opt.session.Model == "?" {
		return listOpenCodeModels(ctx, actions, opt.session.Provider, os.Stdout)
	}
	return ui.Run(ctx, opt.session, opt.debug, actions)
}

func listOpenCodeModels(ctx context.Context, actions ui.ProviderActions, name string, out io.Writer) error {
	catalog, err := actions.WithoutLogin(ctx, name)
	if err != nil {
		return err
	}
	models, err := catalog.List(ctx)
	if err != nil {
		return err
	}
	for _, model := range models {
		if _, err := fmt.Fprintln(out, model); err != nil {
			return fmt.Errorf("afficher le catalogue OpenCode : %w", err)
		}
	}
	return nil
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
		Pick: func(model string) *agent.Agent { return agent.NewFromCatalog(p, model) },
		Open: func(ctx context.Context, model string) (*agent.Agent, error) {
			return agent.New(ctx, p, model)
		},
	}
}
