package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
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

func (*ToolRequests) Error() string { return "tool request not executed" }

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
	message := fmt.Sprintf("Tool results sent: %d.", t.Confirmed)
	switch t.Unconfirmed {
	case 0:
	case 1:
		message += " Could not confirm delivery of the next result."
	default:
		message += fmt.Sprintf(" Could not confirm delivery of the next batch (%d results).", t.Unconfirmed)
	}
	if t.Unsent != 0 {
		message += fmt.Sprintf(" Batch results not sent: %d.", t.Unsent)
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
// Le résultat brut des outils de lecture n’est pas recopié dans la trace.
type ToolExecution struct {
	Name              string
	Arguments         map[string]any
	ReceivedArguments string
	Err               error
	Refused           bool
	Mutation          *MutationResult // Aperçu local : jamais copié dans un ToolExchange.
	Output            string          // Aperçu local borné, jamais copié dans un ToolExchange.
	CommandFailed     bool            // Statut de la commande, distinct d’une erreur de l’outil.
	ShellDirect       bool            // Réponse du harnais sans démarrer de processus.
	Rule              ToolRule
	ApprovalWait      *time.Duration
	Execution         *time.Duration
	ResultBytes       int
	ResultEmpty       bool
	ResultTruncated   bool
}

// ToolProgress décrit un aperçu local transitoire pendant l’exécution d’un outil.
type ToolProgress struct {
	Name    string
	Command string
	Output  string
}

// ToolScope identifie l’exception et les arguments exacts autorisés pour cet appel.
type ToolScope struct {
	Tool, Path, Pattern string
	Command             string
	TimeoutSec          int
	Operation           string
	OldText, NewText    string
	Start, Count        int
	Outside             bool
	Ignored             bool
	IgnoreRule          bool
}

type ToolConsent struct {
	Warning string
	Scope   ToolScope
}

type ToolRun func(context.Context, map[string]any, ToolAuthorize) (string, error)
type ToolAuthorize func(ToolConsent) error

type ToolDecision uint8

const (
	ToolRefused ToolDecision = iota
	ToolApproved
)

type ToolMode uint8

const (
	ToolModeNormal ToolMode = iota
	ToolModeYOLO
)

// Sans Approve, un outil soumis à confirmation ne peut pas s’exécuter.
type ToolHooks struct {
	Mode      ToolMode
	Reasoning ReasoningEffort
	Observe   func(ToolExecution)
	Approve   func(ToolConsent) ToolDecision
	Progress  func(ToolProgress)
}

type toolProgressKey struct{}
type toolExecutionKey struct{}
type toolModeKey struct{}

func toolProgressFromContext(ctx context.Context) func(ToolProgress) {
	fn, _ := ctx.Value(toolProgressKey{}).(func(ToolProgress))
	return fn
}

func toolModeYOLO(ctx context.Context) bool {
	mode, _ := ctx.Value(toolModeKey{}).(ToolMode)
	return mode == ToolModeYOLO
}

// YOLO lève les confirmations du shell et du périmètre hors dossier de lancement,
// mais conserve les règles d’exclusion .agentignore des outils de fichiers.
func yoloAllows(scope ToolScope) bool {
	if scope.IgnoreRule || scope.Ignored {
		return false
	}
	return IsShellTool(scope.Tool) || scope.Outside
}

func checkCall(call ToolCall, offered, known []catalogTool) (Tool, map[string]any, string) {
	switch {
	case call.Incomplete:
		return Tool{}, nil, "incomplete request"
	case call.CallID == "" || len(call.CallID) > 256 || strings.ContainsFunc(call.CallID, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}):
		return Tool{}, nil, "invalid call ID"
	}
	for _, tool := range offered {
		if tool.Name == call.Name {
			args := tool.parseArguments(call.Arguments)
			if args == nil {
				return Tool{}, nil, "invalid arguments"
			}
			return tool.Tool, args, ""
		}
	}
	if slices.ContainsFunc(known, func(tool catalogTool) bool { return tool.Name == call.Name }) {
		return Tool{}, nil, "tool not offered for this inference"
	}
	return Tool{}, nil, "unknown tool"
}

func (a *Agent) generateTurn(ctx context.Context, prompt *Prompt, offered, known []catalogTool, hooks ToolHooks, out io.Writer, answer *strings.Builder, report *TurnReport) (Usage, []ToolUsage, error) {
	ctx = withTurnReport(ctx, report)
	var beforeTools []ToolUsage
	var transfer ToolTransfer
	var pending int
	var pendingRecords []*ToolRecord
	var finalOnly bool
	for ctx.Err() == nil {
		usage, attempted, err := a.chat(ctx, prompt.forTransport(), out)
		var requests *ToolRequests
		requested := errors.As(err, &requests)
		switch {
		case err == nil || requested && requests.Cause == nil:
			transfer.Confirmed += pending
			setDelivery(pendingRecords, DeliveryConfirmed)
		case attempted:
			transfer.Unconfirmed = pending
			setDelivery(pendingRecords, DeliveryUnconfirmed)
		default:
			transfer.Unsent = pending
			setDelivery(pendingRecords, DeliveryNotSent)
		}
		pending, pendingRecords = 0, nil
		if err == nil {
			return usage, beforeTools, nil
		}
		if finalOnly {
			if requested {
				// Conserver les définitions pour les protocoles qui les exigent avec
				// un historique natif, mais n’autoriser aucun appel à la relance.
				_, err = planToolBatch(prompt.Messages, requests, nil, known)
				recordRejected(report, err)
			}
			report.setFailure(failureKindFor(err, ctx))
			return Usage{}, beforeTools, transfer.wrap(err)
		}
		if !requested {
			report.setFailure(failureKindFor(err, ctx))
			return Usage{}, beforeTools, transfer.wrap(err)
		}
		plan, err := planToolBatch(prompt.Messages, requests, offered, known)
		if err != nil {
			recordRejected(report, err)
			report.setFailure(failureKindFor(err, ctx))
			return Usage{}, beforeTools, transfer.wrap(err)
		}
		start := len(report.Steps)
		exchanges, skipped, err := executeToolBatch(ctx, requests.Calls, plan, hooks)
		batchRecords := report.toolRecordsFrom(start)
		if err != nil {
			report.addNotEvaluated(skipped)
			transfer.Unsent = len(exchanges)
			if ctx.Err() == nil {
				report.setFailure(batchFailure(batchRecords))
			}
			return Usage{}, beforeTools, transfer.wrap(err, skipped...)
		}
		prompt.Messages = append(prompt.Messages, Message{Batch: &ToolBatch{Exchanges: exchanges}})
		pending = len(exchanges)
		pendingRecords = batchRecords
		finalOnly = plan[0].tool.mutate != nil
		sideEffect := finalOnly || slices.ContainsFunc(plan, func(p plannedTool) bool { return IsShellTool(p.tool.Name) })
		// Seule la réponse sans appel rejoint le contexte comme texte assistant.
		answer.Reset()
		beforeTools = append(beforeTools, ToolUsage{Name: requests.Calls[0].Name, Calls: pending, Usage: usage, mutation: sideEffect})
	}
	transfer.Unsent = pending
	setDelivery(pendingRecords, DeliveryNotSent)
	return Usage{}, beforeTools, transfer.wrap(ctx.Err())
}

func recordRejected(report *TurnReport, err error) {
	var requests *ToolRequests
	if errors.As(err, &requests) {
		report.addNotEvaluated(requests.Calls)
	}
}

func failureKindFor(err error, ctx context.Context) failureKind {
	if ctx.Err() != nil {
		return failureLocalTool
	}
	var requests *ToolRequests
	if errors.As(err, &requests) {
		if requests.Cause != nil {
			return failureProvider
		}
		return failureLocalValidation
	}
	return failureProvider
}

func batchFailure(records []*ToolRecord) failureKind {
	for _, record := range records {
		if record.Rule == ToolRuleRefused && record.Outcome == ToolOutcomeNotExecuted {
			return failureApprovalRefused
		}
	}
	return failureLocalTool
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
				problem = "call ID already used"
			case n > 1 && (tool.mutate != nil || tool.preflight == nil):
				problem = "tool not allowed in a batch"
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

func markToolResultTruncated(ctx context.Context) {
	if event, ok := ctx.Value(toolExecutionKey{}).(*ToolExecution); ok {
		event.ResultTruncated = true
	}
}

func runTool(ctx context.Context, tool Tool, args map[string]any, received string, hooks ToolHooks) (result string, err error) {
	event := ToolExecution{Name: tool.Name, Arguments: args, ReceivedArguments: received, Rule: ToolRuleAutomatic}
	started := clockNow(ctx)
	defer func() {
		event.Err = err
		event.ResultBytes = len(result)
		event.ResultEmpty = result == ""
		if event.Refused || event.Rule == ToolRuleNotEvaluated {
			event.ResultBytes, event.ResultEmpty = 0, false
		} else {
			elapsed := clockNow(ctx).Sub(started)
			if event.ApprovalWait != nil {
				elapsed -= *event.ApprovalWait
			}
			elapsed = nonNegative(elapsed)
			event.Execution = &elapsed
		}
		if report := reportFromContext(ctx); report != nil {
			report.addToolExecution(event)
		}
		if hooks.Observe != nil {
			hooks.Observe(event)
		}
	}()
	if hooks.Progress != nil {
		ctx = context.WithValue(ctx, toolProgressKey{}, hooks.Progress)
	}
	if hooks.Mode == ToolModeYOLO {
		ctx = context.WithValue(ctx, toolModeKey{}, ToolModeYOLO)
	}
	ctx = context.WithValue(ctx, toolExecutionKey{}, &event)
	authorize := func(consent ToolConsent) error {
		if err := ctx.Err(); err != nil {
			event.Refused = true
			event.Rule = ToolRuleNotEvaluated
			return err
		}
		if hooks.Mode == ToolModeYOLO && yoloAllows(consent.Scope) {
			if event.Rule == ToolRuleAutomatic {
				event.Rule = ToolRuleYOLO
			}
			return nil
		}
		decision := ToolRefused
		if hooks.Approve != nil {
			waitStart := clockNow(ctx)
			decision = hooks.Approve(consent)
			wait := nonNegative(clockNow(ctx).Sub(waitStart))
			if event.ApprovalWait == nil {
				event.ApprovalWait = &wait
			} else {
				total := *event.ApprovalWait + wait
				event.ApprovalWait = &total
			}
		}
		if err := ctx.Err(); err != nil {
			event.Refused = true
			event.Rule = ToolRuleNotEvaluated
			return err
		}
		if decision != ToolApproved {
			event.Refused = true
			event.Rule = ToolRuleRefused
			if IsShellTool(tool.Name) {
				if hooks.Approve == nil {
					return errShellNoApproval
				}
				return errors.New("Approval denied: command not run.")
			}
			return errors.New("Approval denied: the target was not accessed and no result was sent for this call.")
		}
		event.Rule = ToolRuleApprovalOnce
		return nil
	}
	if tool.mutate == nil {
		return tool.Run(ctx, args, authorize)
	}
	mutation, err := tool.mutate(ctx, args, authorize)
	if err != nil {
		return "", err
	}
	event.Mutation = &mutation
	if mutation.status == "" {
		return mutationUnchanged, nil
	}
	return mutation.status, nil
}
