package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/necsus/maki/internal/agent"
)

type sessionStats struct {
	attempt      *agent.TurnReport
	success      *agent.TurnReport
	peakOccupied *int
}

func (s *sessionStats) clear() {
	*s = sessionStats{}
}

func (s *sessionStats) record(report *agent.TurnReport, success bool) {
	if report == nil {
		return
	}
	s.attempt = report
	if success {
		s.success = report
		if occupied := occupancyOf(lastInference(report)); occupied != nil {
			if s.peakOccupied == nil || *occupied > *s.peakOccupied {
				value := *occupied
				s.peakOccupied = &value
			}
		}
	}
}

func (s *sessionStats) detail() string {
	var b strings.Builder
	b.WriteString("Stats · Esc to return\n")
	writeTurnsDetail(&b, *s)
	return b.String()
}

func writeTurnsDetail(b *strings.Builder, s sessionStats) {
	if s.attempt == nil {
		b.WriteString("\nNo turn recorded since startup.")
		return
	}
	b.WriteString("\nLast attempt\n")
	writeTurnReport(b, s.attempt)
	b.WriteString("\nLast successful turn\n")
	if s.success == nil {
		b.WriteString("No successful turn since startup.")
		return
	}
	writeTurnReport(b, s.success)
}

func writeTurnReport(b *strings.Builder, report *agent.TurnReport) {
	inference := 0
	for _, step := range report.Steps {
		switch {
		case step.Inference != nil:
			inference++
			writeInference(b, inference, step.Inference)
		case step.Tool != nil:
			writeTool(b, step.Tool)
		}
	}
	fmt.Fprintf(b, "Stop: %s\n", stopLabel(report.Stop))
	writeTurnTotals(b, report)
}

func writeInference(b *strings.Builder, number int, inference *agent.Inference) {
	status := "confirmed"
	if !inference.Confirmed {
		status = "incomplete"
	}
	fmt.Fprintf(b, "Inference %d · %s · duration %s · first text %s · throughput %s\n",
		number, status, durationText(inference.Duration), durationText(inference.FirstText), throughputText(inference))
	var usage strings.Builder
	writeUsage(&usage, inference.Usage)
	for line := range strings.SplitSeq(usage.String(), "\n") {
		if line != "" {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
}

func durationText(duration *time.Duration) string {
	if duration == nil {
		return "—"
	}
	ms := duration.Round(time.Millisecond).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	return fmt.Sprintf("%d ms", ms)
}

func throughputText(inference *agent.Inference) string {
	if !inference.Confirmed || inference.Duration == nil || *inference.Duration <= 0 ||
		inference.Usage.Output == nil || *inference.Usage.Output < 0 {
		return "—"
	}
	rate := float64(*inference.Usage.Output) / inference.Duration.Seconds()
	return fmt.Sprintf("%.1f tokens/s", rate)
}

func writeTool(b *strings.Builder, tool *agent.ToolRecord) {
	name := statusText(tool.Name)
	if name == "" {
		name = "(empty)"
	}
	fmt.Fprintf(b, "Tool: %s\n", name)
	fmt.Fprintf(b, "  Rule: %s\n", toolRuleLabel(tool.Rule))
	if tool.ApprovalWait != nil {
		fmt.Fprintf(b, "  Approval wait: %s\n", durationText(tool.ApprovalWait))
	} else {
		b.WriteString("  Approval wait: — (not applicable)\n")
	}
	switch tool.Outcome {
	case agent.ToolOutcomeSucceeded:
		fmt.Fprintf(b, "  Execution: %s\n", durationText(tool.Execution))
	case agent.ToolOutcomeFailed:
		fmt.Fprintf(b, "  Execution: failed locally (%s)\n", durationText(tool.Execution))
	default:
		b.WriteString("  Execution: none\n")
	}
	writeToolResult(b, tool)
}

func writeToolResult(b *strings.Builder, tool *agent.ToolRecord) {
	if tool.Outcome != agent.ToolOutcomeSucceeded {
		b.WriteString("  Result: not sent\n")
		return
	}
	switch tool.Delivery {
	case agent.DeliveryConfirmed:
		parts := []string{fmt.Sprintf("%d bytes", tool.ResultBytes)}
		if tool.ResultEmpty {
			parts = append(parts, "empty")
		}
		if tool.Truncated {
			parts = append(parts, "truncated")
		}
		parts = append(parts, "confirmed")
		fmt.Fprintf(b, "  Result: sent (%s)\n", strings.Join(parts, ", "))
	case agent.DeliveryUnconfirmed:
		parts := []string{fmt.Sprintf("%d bytes prepared", tool.ResultBytes)}
		if tool.ResultEmpty {
			parts = append(parts, "empty")
		}
		if tool.Truncated {
			parts = append(parts, "truncated")
		}
		fmt.Fprintf(b, "  Result: delivery unconfirmed (%s)\n", strings.Join(parts, ", "))
	default:
		b.WriteString("  Result: not sent\n")
	}
}

func toolRuleLabel(rule agent.ToolRule) string {
	switch rule {
	case agent.ToolRuleAutomatic:
		return "automatic"
	case agent.ToolRuleApprovalOnce:
		return "approved once"
	case agent.ToolRuleYOLO:
		return "YOLO"
	case agent.ToolRuleRefused:
		return "refused"
	case agent.ToolRuleNotEvaluated:
		return "not evaluated"
	default:
		return "not evaluated"
	}
}

func stopLabel(reason agent.StopReason) string {
	switch reason {
	case agent.StopComplete:
		return "final answer"
	case agent.StopInterrupted:
		return "interrupted"
	case agent.StopApprovalRefused:
		return "approval refused"
	case agent.StopLocalError:
		return "local error"
	case agent.StopProviderError:
		return "provider error"
	case agent.StopProviderErrorAfterExecution:
		return "provider error after execution"
	default:
		return "local error"
	}
}

type turnTotals struct {
	inferences, measuredInput, measuredOutput, measuredCache int
	missingInput, missingOutput, missingCache                int
	input, output, cache                                     int
}

func writeTurnTotals(b *strings.Builder, report *agent.TurnReport) {
	var totals turnTotals
	var last *agent.Inference
	for _, step := range report.Steps {
		if step.Inference == nil {
			continue
		}
		inference := step.Inference
		last = inference
		totals.inferences++
		addCount(&totals.input, &totals.measuredInput, &totals.missingInput, inference.Usage.Input)
		addCount(&totals.output, &totals.measuredOutput, &totals.missingOutput, inference.Usage.Output)
		addCount(&totals.cache, &totals.measuredCache, &totals.missingCache, inference.Usage.Cached)
	}
	if totals.inferences == 0 {
		return
	}
	fmt.Fprintf(b, "Turn total · Inferences: %d · Input: %s (cache %s) · Output: %s\n",
		totals.inferences,
		countTotal(totals.input, totals.measuredInput),
		countTotal(totals.cache, totals.measuredCache),
		countTotal(totals.output, totals.measuredOutput),
	)
	if totals.missingInput+totals.missingCache+totals.missingOutput > 0 {
		fmt.Fprintf(b, "Missing data · input: %d · cache: %d · output: %d\n",
			totals.missingInput, totals.missingCache, totals.missingOutput)
	}
	fmt.Fprintf(b, "Context after last inference: %s\n", occupancyText(last))
}

func addCount(total, measured, missing *int, value *int) {
	if value == nil || *value < 0 {
		(*missing)++
		return
	}
	*total += *value
	(*measured)++
}

func countTotal(total, measured int) string {
	if measured == 0 {
		return "—"
	}
	return fmt.Sprintf("%d", total)
}

func occupancyOf(inference *agent.Inference) *int {
	if inference == nil || inference.Usage.Input == nil || inference.Usage.Output == nil ||
		*inference.Usage.Input < 0 || *inference.Usage.Output < 0 ||
		*inference.Usage.Input > math.MaxInt-*inference.Usage.Output {
		return nil
	}
	occupied := *inference.Usage.Input + *inference.Usage.Output
	return &occupied
}

func occupancyText(inference *agent.Inference) string {
	if occupied := occupancyOf(inference); occupied != nil {
		return fmt.Sprintf("%d tokens", *occupied)
	}
	return "—"
}

func lastInference(report *agent.TurnReport) *agent.Inference {
	if report == nil {
		return nil
	}
	for i := len(report.Steps) - 1; i >= 0; i-- {
		if report.Steps[i].Inference != nil {
			return report.Steps[i].Inference
		}
	}
	return nil
}
