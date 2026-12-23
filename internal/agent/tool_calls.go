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

// ToolRequests signale un tour sans résultat d’outil, qui ne peut pas rejoindre l’historique.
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

// ToolRetryRequests conserve les appels ignorés après la relance, sans
// les présenter comme des candidats à une nouvelle exécution.
type ToolRetryRequests struct{ Requests *ToolRequests }

func (*ToolRetryRequests) Error() string {
	return "tour arrêté : le modèle a redemandé un outil après l’envoi du résultat"
}

type ToolResult struct {
	CallID, Output string
}

// ToolExecution décrit le traitement local, pas la réussite de la relance.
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

func (a *Agent) completeTool(ctx context.Context, prompt *Prompt, requests *ToolRequests, offered, known []catalogTool, hooks ToolHooks, out io.Writer) (Usage, error) {
	rejected := *requests
	rejected.Calls = slices.Clone(requests.Calls)
	var tool Tool
	var args map[string]any
	for i, call := range requests.Calls {
		tool, args, rejected.Calls[i].Problem = checkCall(call, offered, known)
	}
	if requests.Cause != nil || requests.Overflow || len(requests.Calls) != 1 || args == nil {
		return Usage{}, &rejected
	}
	call := requests.Calls[0]
	if slices.ContainsFunc(prompt.Messages, func(m Message) bool { return m.Call != nil && m.Call.CallID == call.CallID }) {
		rejected.Calls[0].Problem = "identifiant d’appel déjà utilisé"
		return Usage{}, &rejected
	}
	if err := ctx.Err(); err != nil {
		return Usage{}, err
	}
	result, err := runTool(ctx, tool, args, call.Arguments, hooks)
	if err != nil {
		return Usage{}, err
	}
	if err := ctx.Err(); err != nil {
		return Usage{}, err
	}
	prompt.Messages = append(prompt.Messages,
		Message{Call: &call},
		Message{Result: &ToolResult{CallID: call.CallID, Output: result}})
	// Garder le préfixe transmis, sans exécuter de nouvelle demande d’outil.
	usage, err := a.chat(ctx, *prompt, out)
	var more *ToolRequests
	if errors.As(err, &more) {
		return Usage{}, &ToolRetryRequests{Requests: more}
	}
	if err != nil {
		return Usage{}, fmt.Errorf("relance après outil (le résultat a pu être transmis) : %w", err)
	}
	return usage, nil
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
