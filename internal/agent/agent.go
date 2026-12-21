package agent

import (
	"context"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
	"time"
)

const SystemInstructions = "Tu es Maki, un assistant de programmation dans le terminal. Aide l’utilisateur à partir des informations qu’il te fournit."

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
	Instructions string
	Messages     []Message
	ReadTool     string
}

func (p Prompt) HasReadResult() bool {
	return slices.ContainsFunc(p.Messages, func(m Message) bool { return m.Type == "function_call_output" })
}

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
	readFrom        *Agent
	hasSummary      bool // Le premier message est le résumé généré.
}

// HasReadResult inclut un résumé dérivé d’un extrait.
func (c *Conversation) HasReadResult() bool { return c.readFrom != nil }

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

type Agent struct {
	provider  Provider
	model     string
	offerRead bool
}

func New(ctx context.Context, provider Provider, model string) (*Agent, error) {
	a := &Agent{provider: provider, model: model}
	var err error
	if p, ok := provider.(readModelProvider); ok {
		a.offerRead, err = p.CheckModelWithRead(ctx, model)
	} else {
		err = provider.CheckModel(ctx, model)
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// ReadTool renvoie le schéma proposé au prochain tour interactif, ou rien.
func (a *Agent) ReadTool() string {
	if a == nil || !a.offerRead || !readSupported {
		return ""
	}
	return readTool
}

// Ask propose un nouveau contexte que l’interface adopte après affichage.
// Un contexte nil conserve le mode indépendant, sans copie de la réponse.
func (a *Agent) Ask(ctx context.Context, current *Conversation, question string, out io.Writer) (*Conversation, error) {
	return a.AskWithRead(ctx, current, question, out, nil)
}

// AskWithRead n’active l’outil qu’avec une interface capable de confirmer la lecture.
func (a *Agent) AskWithRead(ctx context.Context, current *Conversation, question string, out io.Writer, confirm func(ReadRequest) bool) (*Conversation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var prompt Prompt
	var answer strings.Builder
	var readFrom *Agent
	if current != nil {
		var err error
		prompt, err = a.historyPrompt(current, confirm != nil)
		if err != nil {
			return nil, err
		}
		readFrom = current.readFrom
		out = io.MultiWriter(out, &answer)
	}
	prompt.Messages = append(prompt.Messages, Message{Role: "user", Content: question})
	usage, err := a.provider.Chat(ctx, a.model, prompt, out)
	var beforeRead *Usage
	var requests *ToolRequests
	if prompt.ReadTool != "" && errors.As(err, &requests) {
		answer.Reset()
		first := usage
		beforeRead = &first
		usage, err = a.completeRead(ctx, &prompt, requests, confirm, out)
		readFrom = a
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
	if p, ok := a.provider.(windowProvider); ok {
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
		readFrom:        readFrom,
		hasSummary:      current.hasSummary,
	}, nil
}

func (a *Agent) historyPrompt(current *Conversation, offerRead bool) (Prompt, error) {
	prompt := Prompt{Instructions: SystemInstructions}
	if offerRead {
		prompt.ReadTool = a.ReadTool()
	}
	if current.readFrom != nil && (current.readFrom != a || prompt.ReadTool == "") {
		return Prompt{}, errors.New("contexte avec données de lecture : réinitialisez-le avant de changer de destinataire ou de mode")
	}
	prompt.Messages = make([]Message, len(current.Messages), len(current.Messages)+2)
	copy(prompt.Messages, current.Messages)
	return prompt, nil
}
