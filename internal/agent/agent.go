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

const SystemInstructions = "You are Maki, a terminal programming assistant. Use the information provided. Reply in the user's language unless asked otherwise."

// ErrModelUnavailable distingue un modèle absent d’un échec d’accès au catalogue.
var ErrModelUnavailable = errors.New("model unavailable")

// ErrContextWindowExceeded signale un dépassement déclaré par le fournisseur.
var ErrContextWindowExceeded = errors.New("context window exceeded")

// Message contient du texte ou les échanges d’outils d’une seule inférence.
type Message struct {
	Role, Content string
	Batch         *ToolBatch
}

// Prompt sépare les instructions du harnais des messages ordonnés du tour.
type Prompt struct {
	SessionID    string // Métadonnée de transport, hors instructions et messages.
	Instructions string
	Messages     []Message
	Tools        []ToolDefinition
	Reasoning    ReasoningEffort
	hasToolData  bool
}

func (p Prompt) HasToolHistory() bool {
	return slices.ContainsFunc(p.Messages, func(m Message) bool { return m.Batch != nil })
}

// HasToolData inclut les résultats encodés en texte et les résumés qui en dérivent.
func (p Prompt) HasToolData() bool { return p.hasToolData || p.HasToolHistory() }

// Usage décrit une seule inférence. nil distingue une mesure absente du zéro.
type Usage struct {
	Input, Output, Cached *int // Input includes cache, when the protocol reports a total.
	CacheWrite            *int
	Uncached              *int // Reported directly by Messages, not inferred from Input.
}

// ToolUsage associe une inférence d’un tour réussi à sa demande d’outils.
type ToolUsage struct {
	Name  string // Premier outil ; utilisé pour une demande individuelle.
	Calls int
	Usage
	mutation bool
}

func countToolResults(usages []ToolUsage) int {
	var count int
	for _, u := range usages {
		count += u.Calls
	}
	return count
}

// L’estimation ne vaut que pour le modèle actif, contrairement aux compteurs.
type Estimate struct {
	Occupied, Window *int
}

// Conversation conserve les tours terminés et les statuts des écritures traitées,
// même si leur réponse finale a échoué.
type Conversation struct {
	Files            InstructionFiles
	Messages         []Message
	Usage            Usage // Dernière inférence du dernier tour réussi.
	UsageBeforeTools []ToolUsage
	Estimate         *Estimate
	hasToolData      bool // Inclut un résumé dérivé d’un résultat d’outil.
	hasSummary       bool // Le premier message est le résumé généré.
	sessionID        string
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

func (c *Conversation) HasSummary() bool { return c != nil && c.hasSummary }

func (c *Conversation) LastToolResultCount() int { return countToolResults(c.UsageBeforeTools) }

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
	Tools            ToolSupport
	StaticWindow     int  // Zéro si inconnue ; la fenêtre chargée peut être mesurée après le tour.
	Local            bool // Le catalogue ou le serveur confirme une exécution locale.
	Tariff           *pricing.Tariff
	ReasoningEfforts []ReasoningEffort // Niveaux établis pour le modèle et le protocole actifs, par effort croissant.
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
	capabilities.ReasoningEfforts = NormalizeReasoningEfforts(capabilities.ReasoningEfforts)
	a.capabilities.Store(&capabilities)
	return nil
}

func (a *Agent) NeedsModelCheck() bool { return a.capabilities.Load() == nil }

// ReasoningEfforts renvoie les niveaux établis pour ce modèle sans appel réseau.
func (a *Agent) ReasoningEfforts() []ReasoningEffort {
	if a == nil {
		return nil
	}
	if caps := a.capabilities.Load(); caps != nil {
		return slices.Clone(caps.ReasoningEfforts)
	}
	if catalog, ok := a.provider.(ReasoningCatalog); ok {
		if levels, known := catalog.KnownReasoningEfforts(a.model); known {
			return NormalizeReasoningEfforts(levels)
		}
	}
	return nil
}

// NeedsCheckOnPick indique qu’un modèle choisi dans la liste doit être vérifié
// immédiatement pour connaître ses capacités de raisonnement.
func (a *Agent) NeedsCheckOnPick() bool {
	if a == nil || !a.NeedsModelCheck() {
		return false
	}
	if catalog, ok := a.provider.(ReasoningCatalog); ok {
		if _, known := catalog.KnownReasoningEfforts(a.model); known {
			return false
		}
	}
	checker, ok := a.provider.(ModelPickerChecker)
	return ok && checker.CheckModelOnPick()
}

// Ask propose un nouveau contexte que l’interface adopte après affichage.
// Un contexte nil conserve le mode indépendant, sans copie de la réponse.
func (a *Agent) Ask(ctx context.Context, current *Conversation, question string, out io.Writer) (*Conversation, error) {
	return a.AskWithTools(ctx, current, question, out, nil, ToolHooks{})
}

// AskWithTools sépare les interactions locales du texte produit par le modèle.
// Une écriture traitée peut rendre un contexte à conserver en plus d’une erreur de relance.
func (a *Agent) AskWithTools(ctx context.Context, current *Conversation, question string, out io.Writer, selection *ToolSelection, hooks ToolHooks) (next *Conversation, err error) {
	report := &TurnReport{}
	defer func() {
		finalizeTurnReport(ctx, report, err)
		notifyTurn(ctx, *report)
	}()
	if err := a.prepare(ctx); err != nil {
		report.setFailure(failureProvider)
		return nil, err
	}
	var prompt Prompt
	var answer strings.Builder
	var offered []catalogTool
	if current == nil {
		prompt.SessionID = current.session()
	} else {
		offered = selection.offered(a)
		prompt = current.NextPrompt(definitions(offered))
		out = io.MultiWriter(out, &answer)
	}
	prompt.Messages = append(prompt.Messages, Message{Role: "user", Content: question})
	a.applyReasoning(&prompt, hooks.Reasoning)
	usage, beforeTools, err := a.generateTurn(ctx, &prompt, offered, selection.all(), hooks, out, &answer, report)
	if err != nil {
		return current.afterUnansweredMutation(prompt, beforeTools), err
	}
	if err := ctx.Err(); err != nil {
		return current.afterUnansweredMutation(prompt, beforeTools), (ToolTransfer{Confirmed: countToolResults(beforeTools)}).wrap(err)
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
	}
	if err := ctx.Err(); err != nil {
		return current.afterUnansweredMutation(prompt, beforeTools), (ToolTransfer{Confirmed: countToolResults(beforeTools)}).wrap(err)
	}
	return &Conversation{
		Files:            current.Files,
		Messages:         append(prompt.Messages, Message{Role: "assistant", Content: answer.String()}),
		Usage:            usage,
		UsageBeforeTools: beforeTools,
		Estimate:         estimate,
		hasToolData:      current.hasToolData || len(beforeTools) != 0,
		hasSummary:       current.hasSummary,
		sessionID:        prompt.SessionID,
	}, nil
}

// applyReasoning valide le niveau comme AskWithTools : sans capacité connue
// ou hors des niveaux établis, la requête reste au réglage par défaut.
func (a *Agent) applyReasoning(prompt *Prompt, reasoning ReasoningEffort) {
	if reasoning == ReasoningDefault {
		return
	}
	if caps := a.capabilities.Load(); caps != nil && slices.Contains(caps.ReasoningEfforts, reasoning) {
		prompt.Reasoning = reasoning
	}
}

func (c *Conversation) afterUnansweredMutation(prompt Prompt, beforeTools []ToolUsage) *Conversation {
	if c == nil || len(beforeTools) == 0 || !beforeTools[len(beforeTools)-1].mutation {
		return nil
	}
	return &Conversation{
		Files: c.Files, Messages: prompt.Messages, UsageBeforeTools: beforeTools,
		hasToolData: true, hasSummary: c.hasSummary, sessionID: prompt.SessionID,
	}
}

// NextPrompt retourne le prompt structuré que Maki enverrait pour le prochain
// tour de cette conversation, avant toute sérialisation propre à un protocole.
func (c *Conversation) NextPrompt(tools []ToolDefinition) Prompt {
	if c == nil {
		return Prompt{Instructions: InstructionFiles{}.prefix()}
	}
	return historyPrompt(c, tools)
}

func historyPrompt(current *Conversation, tools []ToolDefinition) Prompt {
	prompt := Prompt{SessionID: current.session(), Instructions: current.Files.prefix(), Tools: tools, hasToolData: current.hasToolData}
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
	messages := make([]Message, 0, len(p.Messages))
	for _, m := range p.Messages {
		if m.Batch == nil {
			messages = append(messages, m)
			continue
		}
		for _, exchange := range m.Batch.Exchanges {
			call := exchange.Call
			messages = append(messages,
				Message{Role: "assistant", Content: "Previous tool call: " + call.Name + " " + call.Arguments},
				Message{Role: "assistant", Content: "Data returned by the tool in a previous turn:\n" + exchange.Output})
		}
	}
	p.Messages = messages
	p.hasToolData = true
	return p
}
