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
	"github.com/necsus/maki/internal/settings"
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
	flags.BoolVar(&s.Record, "record", false, "")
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
		case "ollama", "omlx", "ollama-cloud", "openai", "copilot", "opencode", "opencode-go", "llama-cpp":
		default:
			return opt, fmt.Errorf("unknown provider %q; use -provider with ollama, omlx, ollama-cloud, openai, copilot, opencode, opencode-go, or llama-cpp", s.Provider)
		}
	}
	s.Model = strings.TrimSpace(s.Model)
	if s.Provider == "llama-cpp" && s.Model == "" {
		return opt, fmt.Errorf("-provider llama-cpp: %w", ui.ErrModelRequired)
	}
	if s.Provider == "" && s.Model != "" {
		s.Provider = "ollama"
	}
	if s.Profile != "" && s.Provider != "openai" {
		return opt, errors.New("-account requires -provider openai")
	}
	if opt.logout && s.Provider != "openai" && s.Provider != "copilot" {
		return opt, errors.New("-logout requires -provider openai or copilot")
	}
	if opt.logout && s.Model != "" || opt.logout && s.Record || flags.NArg() != 0 {
		return opt, errors.New("incompatible or unexpected arguments")
	}
	if s.Profile == "" {
		s.Profile = "default"
	}
	var err error
	s.Tools, err = agent.SelectTools(agent.NativeTools(), selectedTools)
	return opt, err
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: maki [-provider ollama|omlx|ollama-cloud|openai|copilot|opencode|opencode-go|llama-cpp] [-model NAME] [-account PROFILE] [-tools NAME,...] [-record] [-debug]")
	fmt.Fprintln(w, "        maki -provider openai -logout [-account PROFILE]")
	fmt.Fprintln(w, "        maki -provider copilot -logout")
	fmt.Fprintln(w, "        In full-screen mode, -provider alone opens the catalog, including ollama-cloud, opencode (pay as you go) and opencode-go (subscription).")
	fmt.Fprintln(w, "        -model is required outside full-screen mode, and for llama-cpp (http://127.0.0.1:8080).")
	fmt.Fprintln(w, "        Interactive sessions automatically send active ~/.maki/AGENTS.md and ./AGENTS.md instructions to each model. Check /context before sending.")
	fmt.Fprintln(w, "        Default selection: read, bash (powershell on Windows), edit, write. Optional: ls, find, grep.")
	fmt.Fprintln(w, "        Only available tools are offered in full-screen mode. File tools can send names or excerpts and modify files within their scope. File exceptions require approval.")
	fmt.Fprintln(w, "        Each shell launch requires approval. Commands run as you, can access files and the network, and send output to the model.")
	fmt.Fprintln(w, "        Maki answers pwd (and Get-Location on PowerShell) directly without launching a shell or asking for approval.")
	fmt.Fprintln(w, "        Use /yolo in full-screen mode to toggle YOLO (auto-approves shell and external paths; use only in an isolated environment without secrets). Normal is the default.")
	fmt.Fprintln(w, "        -tools replaces the selection; -tools= starts with none. Use /tools to check availability or change the selection.")
	fmt.Fprintln(w, "        In full-screen mode, -record saves the conversation under a stable ID in ~/.maki/sessions as a plain-text journal. Memory only by default; use /session to inspect it.")
	fmt.Fprintln(w, "        With Ollama Cloud, OpenCode, OpenCode Go, Copilot, or llama.cpp, -model '?' lists models without running inference.")
	fmt.Fprintln(w, "        maki --version")
	fmt.Fprintln(w, "        maki update [--check|--rollback]")
}

func main() {
	ui.ConfigureColorProfile()
	opt, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		usage(os.Stdout)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "maki:", err)
		usage(os.Stderr)
		os.Exit(2)
	}
	if err := run(opt); err != nil {
		fmt.Fprintln(os.Stderr, "maki:", err)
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
		fmt.Fprintln(os.Stderr, "GitHub Copilot session removed from the local keychain.")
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
		fmt.Fprintln(os.Stderr, "Signed out of the ChatGPT profile.")
		return nil
	}
	actions := providerActions(client, opt.session.Profile, trace)
	if opt.session.Model == "?" && (opt.session.Provider == "ollama-cloud" || opt.session.Provider == "opencode" || opt.session.Provider == "opencode-go" || opt.session.Provider == "llama-cpp") {
		if opt.session.Record {
			return ui.ErrRecordRequiresFullScreen
		}
		return listProviderModels(ctx, actions, opt.session.Provider, os.Stdout)
	}
	return ui.Run(ctx, opt.session, opt.debug, actions)
}

func listProviderModels(ctx context.Context, actions ui.ProviderActions, name string, out io.Writer) error {
	policy := provider.KeyPolicyFor(name)
	key, err := ui.ResolveKey(name, policy)
	if err != nil {
		return err
	}
	catalog, err := actions.WithoutLogin(ctx, name, key)
	if err != nil {
		return keyCatalogError(err, key, policy)
	}
	models, err := catalog.List(ctx)
	if err != nil {
		return keyCatalogError(err, key, policy)
	}
	for _, model := range models {
		if _, err := fmt.Fprintln(out, model); err != nil {
			return fmt.Errorf("display %s catalog: %w", name, err)
		}
	}
	return nil
}

func keyCatalogError(err error, key string, policy provider.KeyPolicy) error {
	err = ui.RedactError(err, key)
	if err == nil || policy.Mode == provider.KeyNone || !errors.Is(err, provider.ErrKeyRejected) {
		return err
	}
	path := settings.File()
	if path == "" {
		return err
	}
	return fmt.Errorf("%w; update the API key in %s", err, path)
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
