package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/copilot"
	"github.com/necsus/maki/internal/provider/openai"
)

type Catalog interface {
	agent.Provider
	ListModels(context.Context) ([]string, error)
}

func New(name, account, key string, client *http.Client, trace func(string, ...any)) (Catalog, error) {
	api := localAPI{client: client, trace: trace}
	switch name {
	case "ollama":
		api.baseURL = "http://127.0.0.1:11434"
		return ollama{api}, nil
	case "omlx":
		if key != "" && !omlxKeyPolicy.Validate(key) {
			return nil, errors.New("oMLX: invalid API key format")
		}
		api.baseURL = "http://127.0.0.1:8000"
		api.key = key
		return omlx{api}, nil
	case "llama-cpp":
		return newLlamaCpp(key, client, trace)
	case "ollama-cloud":
		return newOllamaCloud(key, client, trace)
	case "openai":
		return openai.New(client, account, trace)
	case "copilot":
		return copilot.New(client, trace)
	case "opencode", "opencode-go":
		return newOpenCode(name == "opencode-go", key, client, trace)
	default:
		return nil, fmt.Errorf("unknown provider %q; use -provider with ollama, omlx, ollama-cloud, openai, copilot, opencode, opencode-go, or llama-cpp", name)
	}
}
