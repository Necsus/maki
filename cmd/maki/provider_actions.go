package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/provider/copilot"
	"github.com/necsus/maki/internal/provider/openai"
	"github.com/necsus/maki/internal/settings"
	"github.com/necsus/maki/internal/ui"
)

func providerActions(client *http.Client, account string, trace func(string, ...any)) ui.ProviderActions {
	return ui.ProviderActions{
		KeyPolicy: provider.KeyPolicyFor,
		Connect: func(ctx context.Context, name, key string) (ui.Catalog, error) {
			p, err := provider.New(name, account, key, client, trace)
			if err != nil {
				return ui.Catalog{}, err
			}
			if remote, ok := p.(*openai.Provider); ok {
				if err := remote.Connect(ctx); err != nil {
					return ui.Catalog{}, err
				}
			}
			return catalog(p), nil
		},
		ConnectCopilot: func(ctx context.Context, display io.Writer) (ui.Catalog, error) {
			remote, err := copilot.New(client, trace)
			if err != nil {
				return ui.Catalog{}, err
			}
			if err := remote.Connect(ctx, display); err != nil {
				return ui.Catalog{}, err
			}
			return catalog(remote), nil
		},
		WithoutLogin: func(_ context.Context, name, key string) (ui.Catalog, error) {
			// Aucun navigateur ni code d’appareil sans connexion explicite.
			p, err := provider.New(name, account, key, client, trace)
			if err != nil {
				return ui.Catalog{}, err
			}
			return catalog(p), nil
		},
		CheckLocal: func(ctx context.Context, name string) bool {
			return localAvailable(ctx, client, name)
		},
		OpenHelp: openProviderHelp,
		LogoutOpenAI: func(ctx context.Context) error {
			remote, err := openai.New(client, account, trace)
			if err != nil {
				return err
			}
			return remote.Logout(ctx)
		},
		LogoutCopilot: func(context.Context) error {
			return logoutCopilot(client)
		},
	}
}

func logoutCopilot(client *http.Client) error {
	remote, err := copilot.New(client, nil)
	if err != nil {
		return err
	}
	return remote.Logout()
}

func localAvailable(ctx context.Context, client *http.Client, name string) bool {
	// Never contact a remote provider or enter OAuth from a background probe.
	if name != "ollama" && name != "omlx" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	key := ""
	if policy := provider.KeyPolicyFor(name); policy.Mode != provider.KeyNone {
		stored, err := settings.ReadKey(settings.File(), name)
		if err != nil {
			return false
		}
		if stored != "" && policy.Validate(stored) {
			key = stored
		}
	}
	p, err := provider.New(name, "", key, client, nil)
	if err != nil {
		return false
	}
	ids, err := p.ListModels(ctx)
	return err == nil && ctx.Err() == nil && len(ids) != 0
}

func openProviderHelp(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "/usr/bin/open", url)
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32.exe", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", url)
	}
	if err := cmd.Run(); err != nil {
		return errors.New("Could not open the browser")
	}
	return nil
}
