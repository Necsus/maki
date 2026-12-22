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
)

const SystemInstructions = "Tu es Maki, un assistant de programmation dans le terminal. Aide l’utilisateur à partir des informations qu’il te fournit."

// ErrModelUnavailable distingue un modèle absent d’un échec d’accès au catalogue.
var ErrModelUnavailable = errors.New("modèle indisponible")

type Message struct {
	Role      string `json:"role,omitempty"`
	Content   string `json:"content,omitempty"`
	Type      string `json:"type,omitempty"`
	CallID    string `json:"call_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
	Output    string `json:"output,omitempty"`
}

// Prompt sépare les instructions du harnais des messages ordonnés du tour.
type Prompt struct {
	SessionID    string `json:"-"` // Métadonnée de transport, hors instructions et messages.
	Instructions string
	Messages     []Message
	ReadTool     string
	hasReadData  bool
}

func (p Prompt) HasReadResult() bool {
	return slices.ContainsFunc(p.Messages, func(m Message) bool { return m.Type == "function_call_output" })
}

// HasReadData inclut les extraits encodés en texte et les résumés qui en dérivent.
func (p Prompt) HasReadData() bool { return p.hasReadData || p.HasReadResult() }

// Usage décrit une seule inférence. nil distingue une mesure absente du zéro.
type Usage struct {
	Input, Output, Cached *int
}

// L’estimation ne vaut que pour le modèle actif, contrairement aux compteurs.
type Estimate struct {
	Occupied, Window *int
}

// Conversation ne contient que les tours terminés, dans l’ordre d’envoi.
type Conversation struct {
	Messages        []Message
	Usage           Usage  // Dernière inférence du dernier tour réussi.
	UsageBeforeRead *Usage // Première inférence si le tour a été relancé après lecture.
	Estimate        *Estimate
	hasReadResult   bool // Inclut un résumé dérivé d’un extrait.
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

func (c *Conversation) HasReadResult() bool { return c.hasReadResult }

type windowProvider interface {
	ContextWindow(ctx context.Context, model string) *int
}

// Provider reçoit le prompt d’un tour en lecture seule, sans le conserver.
type Provider interface {
	CheckModel(ctx context.Context, model string) error
	// Chat écrit les fragments dans l’ordre. Un texte partiel peut précéder
	// une erreur. Une demande d’outil confirmée (ToolRequests sans Cause)
	// peut être accompagnée des mesures déclarées pour cette inférence.
	Chat(ctx context.Context, model string, prompt Prompt, out io.Writer) (Usage, error)
}

type readModelProvider interface {
	CheckModelWithRead(ctx context.Context, model string) (bool, error)
}

// Une fenêtre statique peut être obtenue lors de la vérification, sans nouvel appel après le tour.
type modelWindowProvider interface {
	CheckModelWithWindow(ctx context.Context, model string) (int, error)
}

type modelCapabilities struct {
	read   bool
	window int
}

type Agent struct {
	provider Provider
	model    string
	// La vue peut inspecter les capacités pendant que le tour les découvre.
	capabilities atomic.Pointer[modelCapabilities]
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
	var capabilities modelCapabilities
	var err error
	switch p := a.provider.(type) {
	case readModelProvider:
		capabilities.read, err = p.CheckModelWithRead(ctx, a.model)
	case modelWindowProvider:
		capabilities.window, err = p.CheckModelWithWindow(ctx, a.model)
	default:
		err = a.provider.CheckModel(ctx, a.model)
	}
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

// ReadTool renvoie le schéma disponible pour un tour interactif, ou rien.
func (a *Agent) ReadTool() string {
	if a != nil && readSupported {
		if capabilities := a.capabilities.Load(); capabilities != nil && capabilities.read {
			return readTool
		}
	}
	return ""
}

// Ask propose un nouveau contexte que l’interface adopte après affichage.
// Un contexte nil conserve le mode indépendant, sans copie de la réponse.
func (a *Agent) Ask(ctx context.Context, current *Conversation, question string, out io.Writer) (*Conversation, error) {
	return a.AskWithRead(ctx, current, question, out, nil)
}

// AskWithRead n’active l’outil qu’avec une interface capable de confirmer la lecture.
func (a *Agent) AskWithRead(ctx context.Context, current *Conversation, question string, out io.Writer, confirm func(ReadRequest) bool) (*Conversation, error) {
	if err := a.prepare(ctx); err != nil {
		return nil, err
	}
	var prompt Prompt
	var answer strings.Builder
	var hasReadResult bool
	if current == nil {
		prompt.SessionID = current.session()
	} else {
		prompt = a.historyPrompt(current, confirm != nil)
		hasReadResult = current.hasReadResult
		out = io.MultiWriter(out, &answer)
	}
	prompt.Messages = append(prompt.Messages, Message{Role: "user", Content: question})
	usage, err := a.provider.Chat(ctx, a.model, prompt.forTransport(), out)
	var beforeRead *Usage
	var requests *ToolRequests
	if prompt.ReadTool != "" && errors.As(err, &requests) {
		answer.Reset()
		first := usage
		beforeRead = &first
		usage, err = a.completeRead(ctx, &prompt, requests, confirm, out)
		hasReadResult = true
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
	if window := a.capabilities.Load().window; window > 0 {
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
		UsageBeforeRead: beforeRead,
		Estimate:        estimate,
		hasReadResult:   hasReadResult,
		hasSummary:      current.hasSummary,
		sessionID:       prompt.SessionID,
	}, nil
}

func (a *Agent) historyPrompt(current *Conversation, offerRead bool) Prompt {
	prompt := Prompt{SessionID: current.session(), Instructions: SystemInstructions, hasReadData: current.hasReadResult}
	if offerRead {
		prompt.ReadTool = a.ReadTool()
	}
	prompt.Messages = make([]Message, len(current.Messages), len(current.Messages)+2)
	copy(prompt.Messages, current.Messages)
	return prompt
}

// Les fournisseurs sans read reçoivent le même contenu en texte ordinaire,
// sans rejouer l’outil ni modifier l’historique gardé par Maki.
func (p Prompt) forTransport() Prompt {
	if p.ReadTool != "" || !p.HasReadResult() {
		return p
	}
	messages := slices.Clone(p.Messages)
	for i, m := range messages {
		switch m.Type {
		case "function_call":
			messages[i] = Message{Role: "assistant", Content: "Appel d’outil précédent : " + m.Name + " " + m.Arguments}
		case "function_call_output":
			messages[i] = Message{Role: "assistant", Content: "Données renvoyées par l’outil lors d’un tour précédent :\n" + m.Output}
		}
	}
	p.Messages = messages
	p.hasReadData = true
	return p
}
