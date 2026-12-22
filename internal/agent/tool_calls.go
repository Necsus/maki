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
	CallID, Name, Arguments string
	Incomplete              bool
	Problem                 string // Motif local, jamais fourni par le modèle.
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

func (a *Agent) completeTool(ctx context.Context, prompt *Prompt, requests *ToolRequests, offered, known []catalogTool, confirm func(ReadRequest) bool, out io.Writer) (Usage, error) {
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
	if slices.ContainsFunc(prompt.Messages, func(m Message) bool { return m.CallID == call.CallID }) {
		return Usage{}, errors.New("outil refusé : identifiant d’appel déjà utilisé")
	}
	if err := ctx.Err(); err != nil {
		return Usage{}, err
	}
	result, err := tool.Run(ctx, args, confirm)
	if err != nil {
		return Usage{}, err
	}
	if err := ctx.Err(); err != nil {
		return Usage{}, err
	}
	prompt.Messages = append(prompt.Messages,
		Message{Type: "function_call", CallID: call.CallID, Name: call.Name, Arguments: call.Arguments},
		Message{Type: "function_call_output", CallID: call.CallID, Output: result})
	// Garder le préfixe transmis, sans exécuter de nouvelle demande d’outil.
	usage, err := a.provider.Chat(ctx, a.model, *prompt, out)
	var more *ToolRequests
	if errors.As(err, &more) {
		return Usage{}, errors.New("tour arrêté : le modèle a redemandé un outil après l’envoi du résultat")
	}
	if err != nil {
		return Usage{}, fmt.Errorf("relance après outil (le résultat a pu être transmis) : %w", err)
	}
	return usage, nil
}
