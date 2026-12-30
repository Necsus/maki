package ui

import (
	"fmt"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/pricing"
)

// usageCounts est la lecture normalisée des compteurs d’une inférence.
// nil signifie toujours une mesure absente, jamais zéro.
type usageCounts struct {
	input, output, cacheRead, cacheWrite, uncached *int
	cacheRate                                      *float64
	invalid                                        bool
	pricingInput                                   *int
}

func usableCount(n *int) *int {
	if n != nil && *n >= 0 {
		return n
	}
	return nil
}

func normalizeUsage(usage agent.Usage) usageCounts {
	total := usableCount(usage.Input)
	counts := usageCounts{
		input:      total,
		output:     usableCount(usage.Output),
		cacheRead:  usableCount(usage.Cached),
		cacheWrite: usableCount(usage.CacheWrite),
		uncached:   usableCount(usage.Uncached),
	}
	reportedUncached := counts.uncached != nil
	if total != nil {
		remainder := *total
		for _, n := range []*int{counts.cacheRead, counts.cacheWrite} {
			if n == nil {
				continue
			}
			if *n > remainder {
				counts.invalid = true
				break
			}
			remainder -= *n
		}
	}
	switch {
	case counts.invalid:
		// Conserver les mesures déclarées, sans en déduire une ventilation fiable.
	case !reportedUncached && total != nil && counts.cacheRead != nil:
		remainder := *total - *counts.cacheRead
		if counts.cacheWrite != nil {
			remainder -= *counts.cacheWrite
		}
		if remainder >= 0 {
			counts.uncached = &remainder
		}
	case !reportedUncached && total != nil && *total == 0:
		zero := 0
		counts.uncached = &zero
	}
	knownSplit := counts.cacheRead != nil && counts.cacheWrite != nil
	if total != nil && !counts.invalid && (!reportedUncached || knownSplit) {
		counts.pricingInput = total
		if counts.cacheRead != nil && *total > 0 {
			rate := 100 * float64(*counts.cacheRead) / float64(*total)
			counts.cacheRate = &rate
		}
	}
	return counts
}

// costCounts adapte la lecture normalisée aux catégories tarifaires. Une
// catégorie non facturée reste sans incidence sur le coût ; si le tarif
// distingue l’écriture du cache, une mesure absente rend la ventilation partielle.
func costCounts(usage agent.Usage, tariff *pricing.Tariff) ([pricing.Categories]*int, *int, bool) {
	normalized := normalizeUsage(usage)
	counts := [pricing.Categories]*int{
		normalized.uncached,
		normalized.cacheRead,
		normalized.cacheWrite,
		normalized.output,
	}
	total := normalized.pricingInput
	if normalized.invalid {
		return counts, nil, true
	}
	if usableCount(usage.Uncached) == nil && counts[pricing.Write] == nil &&
		total != nil && *total > 0 && tariff != nil && tariff.Prices[pricing.Write].Applicable {
		counts[pricing.Input] = nil
	}
	return counts, total, false
}

type usageSum struct {
	value, measured, missing int
}

func (s *usageSum) add(n *int) {
	if n == nil {
		s.missing++
		return
	}
	s.value += *n
	s.measured++
}

func (s usageSum) text() string {
	if s.measured == 0 {
		return "—"
	}
	return fmt.Sprintf("%d", s.value)
}

type usageTotal struct {
	inferences                                     int
	input, output, cacheRead, cacheWrite, uncached usageSum
}

func (u *usageTotal) add(usage agent.Usage) {
	u.inferences++
	normalized := normalizeUsage(usage)
	u.input.add(normalized.input)
	u.output.add(normalized.output)
	u.cacheRead.add(normalized.cacheRead)
	u.cacheWrite.add(normalized.cacheWrite)
	u.uncached.add(normalized.uncached)
}

func (u usageTotal) missingLine() string {
	if u.input.missing+u.output.missing+u.cacheRead.missing+u.cacheWrite.missing+u.uncached.missing == 0 {
		return ""
	}
	parts := []string{
		fmt.Sprintf("input: %d", u.input.missing),
		fmt.Sprintf("output: %d", u.output.missing),
		fmt.Sprintf("cache read: %d", u.cacheRead.missing),
		fmt.Sprintf("cache write: %d", u.cacheWrite.missing),
		fmt.Sprintf("uncached: %d", u.uncached.missing),
	}
	return "Missing counts · " + strings.Join(parts, " · ")
}
