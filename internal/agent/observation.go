package agent

import (
	"context"
	"time"
)

// ToolRule décrit la règle qui a autorisé ou refusé un appel.
type ToolRule uint8

const (
	ToolRuleAutomatic ToolRule = iota
	ToolRuleApprovalOnce
	ToolRuleYOLO
	ToolRuleRefused
	ToolRuleNotEvaluated
)

type ToolOutcome uint8

const (
	ToolOutcomeNotExecuted ToolOutcome = iota
	ToolOutcomeSucceeded
	ToolOutcomeFailed
)

type ResultDelivery uint8

const (
	DeliveryNotSent ResultDelivery = iota
	DeliveryUnconfirmed
	DeliveryConfirmed
)

type StopReason uint8

const (
	StopComplete StopReason = iota
	StopInterrupted
	StopApprovalRefused
	StopLocalError
	StopProviderError
	StopProviderErrorAfterExecution
)

// ToolRecord décrit un appel sans conserver son chemin, ses arguments ni sa sortie.
type ToolRecord struct {
	Name         string
	Rule         ToolRule
	Outcome      ToolOutcome
	ApprovalWait *time.Duration
	Execution    *time.Duration
	ResultBytes  int
	ResultEmpty  bool
	Truncated    bool
	Delivery     ResultDelivery
}

type TurnStep struct {
	Inference *Inference
	Tool      *ToolRecord
}

// TurnReport constitue le bilan local d'un tour, livré avant la fermeture du canal du tour.
type TurnReport struct {
	Steps   []TurnStep
	Stop    StopReason
	failure failureKind
}

type failureKind uint8

const (
	failureNone failureKind = iota
	failureApprovalRefused
	failureLocalTool
	failureLocalValidation
	failureProvider
)

type clockKey struct{}
type turnObserverKey struct{}
type turnReportKey struct{}

// WithClock remplace l'horloge utilisée pour les mesures de tour.
func WithClock(ctx context.Context, now func() time.Time) context.Context {
	if now == nil {
		return ctx
	}
	return context.WithValue(ctx, clockKey{}, now)
}

func clockNow(ctx context.Context) time.Time {
	if ctx != nil {
		if now, ok := ctx.Value(clockKey{}).(func() time.Time); ok && now != nil {
			return now()
		}
	}
	return time.Now()
}

func ObserveTurn(ctx context.Context, observe func(TurnReport)) context.Context {
	if observe == nil {
		return ctx
	}
	return context.WithValue(ctx, turnObserverKey{}, observe)
}

func notifyTurn(ctx context.Context, report TurnReport) {
	if observe, _ := ctx.Value(turnObserverKey{}).(func(TurnReport)); observe != nil {
		observe(report)
	}
}

func reportFromContext(ctx context.Context) *TurnReport {
	if ctx == nil {
		return nil
	}
	report, _ := ctx.Value(turnReportKey{}).(*TurnReport)
	return report
}

func withTurnReport(ctx context.Context, report *TurnReport) context.Context {
	return context.WithValue(ctx, turnReportKey{}, report)
}

func (r *TurnReport) addInference(inference Inference) {
	r.Steps = append(r.Steps, TurnStep{Inference: &inference})
}

func (r *TurnReport) addToolExecution(event ToolExecution) *ToolRecord {
	outcome := ToolOutcomeSucceeded
	switch {
	case event.Refused || event.Rule == ToolRuleNotEvaluated:
		outcome = ToolOutcomeNotExecuted
	case event.Err != nil:
		outcome = ToolOutcomeFailed
	}
	record := &ToolRecord{
		Name:         event.Name,
		Rule:         event.Rule,
		Outcome:      outcome,
		ApprovalWait: cloneDuration(event.ApprovalWait),
		Execution:    cloneDuration(event.Execution),
		Delivery:     DeliveryNotSent,
	}
	if outcome == ToolOutcomeSucceeded {
		record.ResultBytes = event.ResultBytes
		record.ResultEmpty = event.ResultEmpty
		record.Truncated = event.ResultTruncated
	}
	r.Steps = append(r.Steps, TurnStep{Tool: record})
	return record
}

func (r *TurnReport) addNotEvaluated(calls []ToolCall) {
	for _, call := range calls {
		r.Steps = append(r.Steps, TurnStep{Tool: &ToolRecord{
			Name: call.Name, Rule: ToolRuleNotEvaluated, Outcome: ToolOutcomeNotExecuted, Delivery: DeliveryNotSent,
		}})
	}
}

func (r *TurnReport) setFailure(kind failureKind) {
	r.failure = kind
}

func (r *TurnReport) hasExecutedTool() bool {
	for _, step := range r.Steps {
		if step.Tool != nil && step.Tool.Outcome == ToolOutcomeSucceeded {
			return true
		}
	}
	return false
}

func (r *TurnReport) toolRecordsFrom(start int) []*ToolRecord {
	var records []*ToolRecord
	for _, step := range r.Steps[start:] {
		if step.Tool != nil {
			records = append(records, step.Tool)
		}
	}
	return records
}

func setDelivery(records []*ToolRecord, delivery ResultDelivery) {
	for _, record := range records {
		record.Delivery = delivery
	}
}

func finalizeTurnReport(ctx context.Context, report *TurnReport, err error) {
	switch {
	case ctx.Err() != nil:
		report.Stop = StopInterrupted
	case err == nil:
		report.Stop = StopComplete
	case report.failure == failureApprovalRefused:
		report.Stop = StopApprovalRefused
	case report.failure == failureLocalTool || report.failure == failureLocalValidation:
		report.Stop = StopLocalError
	case report.failure == failureProvider:
		if report.hasExecutedTool() {
			report.Stop = StopProviderErrorAfterExecution
		} else {
			report.Stop = StopProviderError
		}
	default:
		if report.hasExecutedTool() {
			report.Stop = StopProviderErrorAfterExecution
		} else {
			report.Stop = StopLocalError
		}
	}
}

func cloneDuration(duration *time.Duration) *time.Duration {
	if duration == nil {
		return nil
	}
	value := *duration
	return &value
}
