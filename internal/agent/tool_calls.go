package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
)

// MaxToolCallsPerInference borne le lot décodé avant toute exécution.
const MaxToolCallsPerInference = 8

// ToolRequests signale les demandes d’outil d’une inférence. Cause indique un flux non confirmé.
// Les champs Name et Arguments proviennent du modèle et ne sont pas fiables.
type ToolRequests struct {
	Calls    []ToolCall
	Overflow bool
	Cause    error
}

func (*ToolRequests) Error() string { return "demande d’outil : non exécuté" }

func (r *ToolRequests) Unwrap() error { return r.Cause }

type ToolCall struct {
	CallID, Name string
	// Objet JSON brut, conservé pour détecter les clés dupliquées et citer les appels invalides.
	Arguments  string
	Incomplete bool
	Problem    string // Motif local, jamais fourni par le modèle.
}

// ToolTransfer décrit la transmission des résultats dans l’ordre des appels.
// Une réponse confirmée atteste l’envoi ; un passage au transport seul ne suffit pas.
type ToolTransfer struct {
	Confirmed   int
	Unconfirmed int // Résultats du lot suivant qui ont pu être transmis.
	Unsent      int // Succès locaux du lot qui n’ont pas été envoyés.
}

func (t ToolTransfer) Notice() string {
	if t == (ToolTransfer{}) {
		return ""
	}
	message := fmt.Sprintf("Résultats d’outils transmis : %d.", t.Confirmed)
	switch t.Unconfirmed {
	case 0:
	case 1:
		message += " L’envoi du résultat suivant n’a pas pu être confirmé."
	default:
		message += fmt.Sprintf(" L’envoi du lot suivant (%d résultats) n’a pas pu être confirmé.", t.Unconfirmed)
	}
	if t.Unsent != 0 {
		message += fmt.Sprintf(" Résultats du lot non envoyés : %d.", t.Unsent)
	}
	return message
}

func (t ToolTransfer) wrap(err error, skipped ...ToolCall) error {
	if t == (ToolTransfer{}) && len(skipped) == 0 {
		return err
	}
	return &ToolTurnError{Transfer: t, Cause: err, Skipped: skipped}
}

type ToolTurnError struct {
	Transfer ToolTransfer
	Cause    error
	Skipped  []ToolCall
}

func (e *ToolTurnError) Error() string {
	if notice := e.Transfer.Notice(); notice != "" {
		return e.Cause.Error() + "\n" + notice
	}
	return e.Cause.Error()
}

func (e *ToolTurnError) Unwrap() error { return e.Cause }

// ToolBatch conserve le lien entre un appel et son résultat, ainsi que l’inférence qui les groupe.
type ToolBatch struct {
	Exchanges []ToolExchange
}

type ToolExchange struct {
	Call   ToolCall
	Output string
}

// ToolExecution décrit le traitement local, pas la transmission du résultat.
// Le résultat de l’outil n’est pas recopié dans la trace.
type ToolExecution struct {
	Name              string
	Arguments         map[string]any
	ReceivedArguments string
	Err               error
	Refused           bool
	ApprovalReused    bool
	Mutation          *MutationResult // Aperçu local : jamais copié dans un ToolExchange.
}

// ToolScope identifie l’exception et les arguments exacts autorisés.
type ToolScope struct {
	Tool, Path, Pattern string
	Operation           string
	OldText, NewText    string
	Start, Count        int
	Outside             bool
}

type ToolConsent struct {
	Warning string
	Scope   ToolScope // Zéro si l’accord ne peut valoir que pour l’appel.
}

type ToolRun func(context.Context, map[string]any, ToolAuthorize) (string, error)
type ToolAuthorize func(ToolConsent) error

type ToolDecision uint8

const (
	ToolRefused ToolDecision = iota
	ToolApproved
	ToolApprovalReused
)

// Sans Approve, un outil soumis à confirmation ne peut pas s’exécuter.
type ToolHooks struct {
	Observe func(ToolExecution)
	Approve func(ToolConsent) ToolDecision
}

func checkCall(call ToolCall, offered, known []catalogTool) (Tool, map[string]any, string) {
	switch {
	case call.Incomplete:
		return Tool{}, nil, "demande incomplète"
	case call.CallID == "" || len(call.CallID) > 256 || strings.ContainsFunc(call.CallID, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}):
		return Tool{}, nil, "identifiant d’appel invalide"
	}
	for _, tool := range offered {
		if tool.Name == call.Name {
			args := tool.parseArguments(call.Arguments)
			if args == nil {
				return Tool{}, nil, "arguments invalides"
			}
			return tool.Tool, args, ""
		}
	}
	if slices.ContainsFunc(known, func(tool catalogTool) bool { return tool.Name == call.Name }) {
		return Tool{}, nil, "outil non proposé pour cette inférence"
	}
	return Tool{}, nil, "outil inconnu"
}

func (a *Agent) generateTurn(ctx context.Context, prompt *Prompt, offered, known []catalogTool, hooks ToolHooks, out io.Writer, answer *strings.Builder) (Usage, []ToolUsage, error) {
	var beforeTools []ToolUsage
	var transfer ToolTransfer
	var pending int
	var finalOnly bool
	for ctx.Err() == nil {
		usage, attempted, err := a.chat(ctx, prompt.forTransport(), out)
		var requests *ToolRequests
		requested := errors.As(err, &requests)
		switch {
		case err == nil || requested && requests.Cause == nil:
			transfer.Confirmed += pending
		case attempted:
			transfer.Unconfirmed = pending
		default:
			transfer.Unsent = pending
		}
		if err == nil {
			return usage, beforeTools, nil
		}
		if finalOnly {
			if requested {
				// Conserver les définitions pour les protocoles qui les exigent avec
				// un historique natif, mais n’autoriser aucun appel à la relance.
				_, err = planToolBatch(prompt.Messages, requests, nil, known)
			}
			return Usage{}, beforeTools, transfer.wrap(err)
		}
		if !requested {
			return Usage{}, nil, transfer.wrap(err)
		}
		plan, err := planToolBatch(prompt.Messages, requests, offered, known)
		if err != nil {
			return Usage{}, nil, transfer.wrap(err)
		}
		exchanges, skipped, err := executeToolBatch(ctx, requests.Calls, plan, hooks)
		if err != nil {
			transfer.Unsent = len(exchanges)
			return Usage{}, nil, transfer.wrap(err, skipped...)
		}
		prompt.Messages = append(prompt.Messages, Message{Batch: &ToolBatch{Exchanges: exchanges}})
		pending = len(exchanges)
		finalOnly = plan[0].tool.mutate != nil
		// Seule la réponse sans appel rejoint le contexte comme texte assistant.
		answer.Reset()
		beforeTools = append(beforeTools, ToolUsage{Name: requests.Calls[0].Name, Calls: pending, Usage: usage, mutation: finalOnly})
	}
	transfer.Unsent = pending
	return Usage{}, beforeTools, transfer.wrap(ctx.Err())
}

type plannedTool struct {
	tool Tool
	args map[string]any
}

func planToolBatch(history []Message, requests *ToolRequests, offered, known []catalogTool) ([]plannedTool, error) {
	n := len(requests.Calls)
	rejected := *requests
	rejected.Overflow = requests.Overflow || n > MaxToolCallsPerInference
	rejected.Calls = slices.Clone(requests.Calls[:min(n, MaxToolCallsPerInference)])
	valid := requests.Cause == nil && !rejected.Overflow && n > 0
	seen := make(map[string]bool, len(rejected.Calls))
	plan := make([]plannedTool, len(rejected.Calls))
	for i, call := range rejected.Calls {
		tool, args, problem := checkCall(call, offered, known)
		if problem == "" {
			switch {
			case seen[call.CallID] || hasToolCall(history, call.CallID):
				problem = "identifiant d’appel déjà utilisé"
			case n > 1 && (tool.mutate != nil || tool.preflight == nil):
				problem = "outil non autorisé dans un lot"
			case n > 1:
				if err := tool.preflight(args); err != nil {
					problem = err.Error()
				}
			}
		}
		seen[call.CallID] = true
		rejected.Calls[i].Problem = problem
		plan[i] = plannedTool{tool, args}
		valid = valid && problem == ""
	}
	if !valid {
		return nil, &rejected
	}
	return plan, nil
}

func hasToolCall(history []Message, id string) bool {
	for _, m := range history {
		if m.Batch != nil && slices.ContainsFunc(m.Batch.Exchanges, func(e ToolExchange) bool { return e.Call.CallID == id }) {
			return true
		}
	}
	return false
}

func executeToolBatch(ctx context.Context, calls []ToolCall, plan []plannedTool, hooks ToolHooks) ([]ToolExchange, []ToolCall, error) {
	exchanges := make([]ToolExchange, 0, len(plan))
	for i, p := range plan {
		if err := ctx.Err(); err != nil {
			return exchanges, calls[i:], err
		}
		call := calls[i]
		result, err := runTool(ctx, p.tool, p.args, call.Arguments, hooks)
		if err != nil {
			return exchanges, calls[i+1:], err
		}
		exchanges = append(exchanges, ToolExchange{Call: call, Output: result})
	}
	return exchanges, nil, nil
}

func runTool(ctx context.Context, tool Tool, args map[string]any, received string, hooks ToolHooks) (_ string, err error) {
	event := ToolExecution{Name: tool.Name, Arguments: args, ReceivedArguments: received}
	if hooks.Observe != nil {
		defer func() {
			event.Err = err
			hooks.Observe(event)
		}()
	}
	authorize := func(consent ToolConsent) error {
		if err := ctx.Err(); err != nil {
			event.Refused = true
			return err
		}
		decision := ToolRefused
		if hooks.Approve != nil {
			decision = hooks.Approve(consent)
		}
		if err := ctx.Err(); err != nil {
			event.Refused = true
			return err
		}
		reused := decision == ToolApprovalReused && consent.Scope.Tool != ""
		if decision != ToolApproved && !reused {
			event.Refused = true
			return errors.New("Accord refusé : aucun accès à la cible ni résultat transmis pour cet appel.")
		}
		event.ApprovalReused = event.ApprovalReused || reused
		return nil
	}
	if tool.mutate == nil {
		return tool.Run(ctx, args, authorize)
	}
	result, err := tool.mutate(ctx, args, authorize)
	if err != nil {
		return "", err
	}
	event.Mutation = &result
	if result.status == "" {
		return mutationUnchanged, nil
	}
	return result.status, nil
}
