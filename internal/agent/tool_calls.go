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
	Unconfirmed bool // Le résultat suivant a pu être transmis.
}

func (t ToolTransfer) Notice() string {
	if t == (ToolTransfer{}) {
		return ""
	}
	message := fmt.Sprintf("Résultats d’outils transmis : %d.", t.Confirmed)
	if t.Unconfirmed {
		message += " L’envoi du résultat suivant n’a pas pu être confirmé."
	}
	return message
}

func (t ToolTransfer) wrap(err error) error {
	if t == (ToolTransfer{}) {
		return err
	}
	return &ToolTurnError{Transfer: t, Cause: err}
}

type ToolTurnError struct {
	Transfer ToolTransfer
	Cause    error
}

func (e *ToolTurnError) Error() string { return e.Cause.Error() + "\n" + e.Transfer.Notice() }
func (e *ToolTurnError) Unwrap() error { return e.Cause }

type ToolResult struct {
	CallID, Output string
}

// ToolExecution décrit le traitement local, pas la transmission du résultat.
// Le résultat de l’outil n’est pas recopié dans la trace.
type ToolExecution struct {
	Name              string
	Arguments         map[string]any
	ReceivedArguments string
	Err               error
	Refused           bool
}

// Sans Approve, un outil soumis à confirmation ne peut pas s’exécuter.
type ToolHooks struct {
	Observe func(ToolExecution)
	Approve func(warning string) bool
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
	for ctx.Err() == nil {
		usage, attempted, err := a.chat(ctx, prompt.forTransport(), out)
		var requests *ToolRequests
		requested := errors.As(err, &requests)
		if len(beforeTools) != 0 {
			if err == nil || requested && requests.Cause == nil {
				transfer = ToolTransfer{Confirmed: len(beforeTools)}
			} else {
				transfer.Unconfirmed = attempted
			}
		}
		if err == nil {
			return usage, beforeTools, nil
		}
		if !requested {
			return Usage{}, nil, transfer.wrap(err)
		}
		if err := appendToolResult(ctx, prompt, requests, offered, known, hooks); err != nil {
			return Usage{}, nil, transfer.wrap(err)
		}
		// Seule la réponse sans appel rejoint le contexte comme texte assistant.
		answer.Reset()
		beforeTools = append(beforeTools, ToolUsage{Name: requests.Calls[0].Name, Usage: usage})
	}
	return Usage{}, nil, transfer.wrap(ctx.Err())
}

func appendToolResult(ctx context.Context, prompt *Prompt, requests *ToolRequests, offered, known []catalogTool, hooks ToolHooks) error {
	rejected := *requests
	rejected.Calls = slices.Clone(requests.Calls)
	var tool Tool
	var args map[string]any
	for i, call := range requests.Calls {
		tool, args, rejected.Calls[i].Problem = checkCall(call, offered, known)
	}
	if requests.Cause != nil || requests.Overflow || len(requests.Calls) != 1 || args == nil {
		return &rejected
	}
	call := requests.Calls[0]
	if slices.ContainsFunc(prompt.Messages, func(m Message) bool { return m.Call != nil && m.Call.CallID == call.CallID }) {
		rejected.Calls[0].Problem = "identifiant d’appel déjà utilisé"
		return &rejected
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	result, err := runTool(ctx, tool, args, call.Arguments, hooks)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	prompt.Messages = append(prompt.Messages,
		Message{Call: &call},
		Message{Result: &ToolResult{CallID: call.CallID, Output: result}})
	return nil
}

func runTool(ctx context.Context, tool Tool, args map[string]any, received string, hooks ToolHooks) (_ string, err error) {
	event := ToolExecution{Name: tool.Name, Arguments: args, ReceivedArguments: received}
	if hooks.Observe != nil {
		defer func() {
			event.Err = err
			hooks.Observe(event)
		}()
	}
	if tool.Consent != nil {
		warning, err := tool.Consent(args)
		if err != nil {
			return "", err
		}
		approved := hooks.Approve != nil && hooks.Approve(warning)
		if err := ctx.Err(); err != nil {
			event.Refused = true
			return "", err
		}
		if !approved {
			event.Refused = true
			return "", errors.New("Accord refusé : aucun accès ni résultat transmis.")
		}
	}
	return tool.Run(ctx, args)
}
