package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/necsus/maki/internal/pricing"
)

const SystemInstructions = "Tu es Maki, un assistant de programmation dans le terminal. Aide l’utilisateur à partir des informations qu’il te fournit."

// ErrModelUnavailable distingue un modèle absent d’un échec d’accès au catalogue.
var ErrModelUnavailable = errors.New("modèle indisponible")

// Message contient soit du texte, soit un appel ou un résultat d’outil.
type Message struct {
	Role, Content string
	Call          *ToolCall
	Result        *ToolResult
}

// Prompt sépare les instructions du harnais des messages ordonnés du tour.
type Prompt struct {
	SessionID    string // Métadonnée de transport, hors instructions et messages.
	Instructions string
	Messages     []Message
	Tools        []ToolDefinition
	hasToolData  bool
}

func (p Prompt) HasToolHistory() bool {
	return slices.ContainsFunc(p.Messages, func(m Message) bool { return m.Call != nil || m.Result != nil })
}

// HasToolData inclut les résultats encodés en texte et les résumés qui en dérivent.
func (p Prompt) HasToolData() bool { return p.hasToolData || p.HasToolHistory() }

// Usage décrit une seule inférence. nil distingue une mesure absente du zéro.
type Usage struct {
	Input, Output, Cached *int // Input includes cache, when the protocol reports a total.
	CacheWrite            *int
	Uncached              *int // Reported directly by Messages, not inferred from Input.
}

// ToolUsage associe la première inférence d’un tour réussi à l’outil demandé.
type ToolUsage struct {
	Name string
	Usage
}

// L’estimation ne vaut que pour le modèle actif, contrairement aux compteurs.
type Estimate struct {
	Occupied, Window *int
}

// Conversation ne contient que les tours terminés, dans l’ordre d’envoi.
type Conversation struct {
	Messages        []Message
	Usage           Usage // Dernière inférence du dernier tour réussi.
	UsageBeforeTool *ToolUsage
	Estimate        *Estimate
	hasToolData     bool // Inclut un résumé dérivé d’un résultat d’outil.
	hasSummary      bool // Le premier message est le résumé généré.
	sessionID       string
}

func NewConversation() *Conversation {
	return &Conversation{sessionID: rand.Text()}
}

func (c *Conversation) session() string {
	if c == nil || c.sessionID == "" {
		return rand.Text()
	}
	return c.sessionID
}

func (c *Conversation) HasToolData() bool { return c.hasToolData }

type windowProvider interface {
	ContextWindow(ctx context.Context, model string) *int
}

// Provider reçoit le prompt d’un tour en lecture seule, sans le conserver.
type Provider interface {
	CheckModel(ctx context.Context, model string) (ModelCapabilities, error)
	// Chat écrit les fragments dans l’ordre. Un texte partiel peut précéder
	// une erreur. Une demande d’outil confirmée (ToolRequests sans Cause)
	// peut être accompagnée des mesures déclarées pour cette inférence.
	Chat(ctx context.Context, model string, prompt Prompt, out io.Writer) (Usage, error)
}

type ToolSupport uint8

const (
	ToolsUnknown ToolSupport = iota
	ToolsUnsupported
	ToolsSupported
)

// ModelCapabilities décrit le modèle sur la route vérifiée par le fournisseur.
type ModelCapabilities struct {
	Tools        ToolSupport
	StaticWindow int  // Zéro si inconnue ; la fenêtre chargée peut être mesurée après le tour.
	Local        bool // Le catalogue ou le serveur confirme une exécution locale.
	Tariff       *pricing.Tariff
}

type Agent struct {
	provider Provider
	model    string
	// La vue peut inspecter les capacités pendant que le tour les découvre.
	capabilities atomic.Pointer[ModelCapabilities]
}

// NewFromCatalog sélectionne un modèle listé sans requête. La vérification a lieu au premier envoi.
func NewFromCatalog(provider Provider, model string) *Agent {
	return &Agent{provider: provider, model: model}
}

func New(ctx context.Context, provider Provider, model string) (*Agent, error) {
	a := NewFromCatalog(provider, model)
	if err := a.prepare(ctx); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *Agent) prepare(ctx context.Context) error {
	if err := ctx.Err(); err != nil || !a.NeedsModelCheck() {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	capabilities, err := a.provider.CheckModel(ctx, a.model)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	a.capabilities.Store(&capabilities)
	return nil
}

func (a *Agent) NeedsModelCheck() bool { return a.capabilities.Load() == nil }

// Ask propose un nouveau contexte que l’interface adopte après affichage.
// Un contexte nil conserve le mode indépendant, sans copie de la réponse.
func (a *Agent) Ask(ctx context.Context, current *Conversation, question string, out io.Writer) (*Conversation, error) {
	return a.AskWithTools(ctx, current, question, out, nil, ToolHooks{})
}

// AskWithTools sépare les interactions locales du texte produit par le modèle.
func (a *Agent) AskWithTools(ctx context.Context, current *Conversation, question string, out io.Writer, selection *ToolSelection, hooks ToolHooks) (*Conversation, error) {
	if err := a.prepare(ctx); err != nil {
		return nil, err
	}
	var prompt Prompt
	var answer strings.Builder
	var hasToolData bool
	var offered []catalogTool
	if current == nil {
		prompt.SessionID = current.session()
	} else {
		offered = selection.offered(a)
		prompt = historyPrompt(current, definitions(offered))
		hasToolData = current.hasToolData
		out = io.MultiWriter(out, &answer)
	}
	prompt.Messages = append(prompt.Messages, Message{Role: "user", Content: question})
	usage, err := a.chat(ctx, prompt.forTransport(), out)
	var beforeTool *ToolUsage
	var requests *ToolRequests
	if errors.As(err, &requests) {
		answer.Reset()
		first := usage
		usage, err = a.completeTool(ctx, &prompt, requests, offered, selection.all(), hooks, out)
		if err == nil {
			beforeTool = &ToolUsage{Name: requests.Calls[0].Name, Usage: first}
			hasToolData = true
		}
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if current == nil {
		return nil, nil
	}
	estimate := &Estimate{}
	if usage.Input != nil && usage.Output != nil && *usage.Input <= math.MaxInt-*usage.Output {
		occupied := *usage.Input + *usage.Output
		estimate.Occupied = &occupied
	}
	if window := a.capabilities.Load().StaticWindow; window > 0 {
		estimate.Window = &window
	} else if p, ok := a.provider.(windowProvider); ok {
		lookup, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		estimate.Window = p.ContextWindow(lookup, a.model)
		cancel()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &Conversation{
		Messages:        append(prompt.Messages, Message{Role: "assistant", Content: answer.String()}),
		Usage:           usage,
		UsageBeforeTool: beforeTool,
		Estimate:        estimate,
		hasToolData:     hasToolData,
		hasSummary:      current.hasSummary,
		sessionID:       prompt.SessionID,
	}, nil
}

func historyPrompt(current *Conversation, tools []ToolDefinition) Prompt {
	prompt := Prompt{SessionID: current.session(), Instructions: SystemInstructions, Tools: tools, hasToolData: current.hasToolData}
	prompt.Messages = make([]Message, len(current.Messages), len(current.Messages)+2)
	copy(prompt.Messages, current.Messages)
	return prompt
}

// Sans outil annoncé, transporter les anciens résultats en texte ordinaire,
// sans rejouer l’outil ni modifier l’historique gardé par Maki.
func (p Prompt) forTransport() Prompt {
	if len(p.Tools) != 0 || !p.HasToolHistory() {
		return p
	}
	messages := slices.Clone(p.Messages)
	for i, m := range messages {
		switch {
		case m.Call != nil:
			messages[i] = Message{Role: "assistant", Content: "Appel d’outil précédent : " + m.Call.Name + " " + m.Call.Arguments}
		case m.Result != nil:
			messages[i] = Message{Role: "assistant", Content: "Données renvoyées par l’outil lors d’un tour précédent :\n" + m.Result.Output}
		}
	}
	p.Messages = messages
	p.hasToolData = true
	return p
}
