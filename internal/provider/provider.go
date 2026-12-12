package provider

import (
	"fmt"
	"net/http"
	"os"

	"github.com/necsus/maki/internal/agent"
)

func New(name string, client *http.Client, trace func(string, ...any)) (agent.Provider, error) {
	api := localAPI{client: client, trace: trace}
	switch name {
	case "ollama":
		api.baseURL = "http://127.0.0.1:11434/api"
		return ollama{api}, nil
	case "omlx":
		api.baseURL = "http://127.0.0.1:8000/v1"
		api.key = os.Getenv("OMLX_API_KEY")
		return omlx{api}, nil
	default:
		return nil, fmt.Errorf("fournisseur %q inconnu ; choisir ollama ou omlx avec -provider", name)
	}
}
