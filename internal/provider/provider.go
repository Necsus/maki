package provider

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/copilot"
	"github.com/necsus/maki/internal/provider/openai"
)

type Catalog interface {
	agent.Provider
	ListModels(context.Context) ([]string, error)
}

func New(name, account string, client *http.Client, trace func(string, ...any)) (Catalog, error) {
	api := localAPI{client: client, trace: trace}
	switch name {
	case "ollama":
		api.baseURL = "http://127.0.0.1:11434"
		return ollama{api}, nil
	case "omlx":
		api.baseURL = "http://127.0.0.1:8000"
		api.key = os.Getenv("OMLX_API_KEY")
		return omlx{api}, nil
	case "openai":
		return openai.New(client, account, trace)
	case "copilot":
		return copilot.New(client, trace)
	case "opencode", "opencode-go":
		return newOpenCode(name == "opencode-go", client, trace)
	default:
		return nil, fmt.Errorf("fournisseur %q inconnu ; choisir ollama, omlx, openai, copilot, opencode ou opencode-go avec -provider", name)
	}
}
