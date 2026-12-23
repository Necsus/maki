package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/pricing"
)

type costRoute struct{ provider, model string }

type sessionCost struct {
	session, last costTotal
	groups        map[costRoute]*costGroup
}

type costTotal struct {
	inferences, local, partial, unpriced int
	estimates                            int
	amount                               float64
	equivalent                           bool
}

type costGroup struct {
	costTotal
	categories     [pricing.Categories]costCategory
	saving         float64
	comparisons    int
	tariff         *pricing.Tariff
	firstDate      string
	variableCount  int
	unknownTariffs int
	invalidUsage   int
}

type costCategory struct {
	tokens                         uint64
	measured, priced, missingPrice int
	amount                         float64
	minRate, maxRate               float64
	hasRate                        bool
}

func (s *sessionCost) add(route costRoute, inference agent.Inference) {
	if s.groups == nil {
		s.groups = make(map[costRoute]*costGroup)
	}
	g := s.groups[route]
	if g == nil {
		g = new(costGroup)
		s.groups[route] = g
	}
	local := inference.Local
	tariff := inference.Tariff
	if tariff == nil && !local {
		tariff = pricing.APIEquivalent(route.provider, route.model)
	}
	entry := priceInference(inference.Usage, tariff, local)
	g.add(entry, tariff)
	s.session.add(entry)
	s.last.add(entry)
}

type inferenceCost struct {
	counts            [pricing.Categories]*int
	amounts, rates    [pricing.Categories]*float64
	saving            *float64
	local, equivalent bool
	partial, invalid  bool
}

func usableCount(n *int) *int {
	if n != nil && *n >= 0 {
		return n
	}
	return nil
}

// Inclusive protocols report total input; Messages also supplies non-cache
// input directly. An absent count is only redundant for an inapplicable category.
func costCounts(usage agent.Usage, tariff *pricing.Tariff) ([pricing.Categories]*int, *int, bool) {
	total := usableCount(usage.Input)
	counts := [pricing.Categories]*int{usableCount(usage.Uncached), usableCount(usage.Cached), usableCount(usage.CacheWrite), usableCount(usage.Output)}
	for _, i := range []int{pricing.Read, pricing.Write} {
		if counts[i] == nil && (total != nil && *total == 0 || tariff != nil && !tariff.Prices[i].Applicable) {
			counts[i] = new(int)
		}
	}
	knownSplit := counts[pricing.Read] != nil && counts[pricing.Write] != nil
	if total != nil {
		remainder := *total
		for _, i := range []int{pricing.Read, pricing.Write} {
			if n := counts[i]; n != nil {
				if *n > remainder {
					return counts, nil, true
				}
				remainder -= *n
			}
		}
		if counts[pricing.Input] == nil && knownSplit {
			counts[pricing.Input] = &remainder
		}
	}
	if usage.Uncached != nil && !knownSplit {
		total = nil // The Messages adapter's total can omit counters the stream did not report.
	}
	return counts, total, false
}

func priceInference(usage agent.Usage, tariff *pricing.Tariff, local bool) inferenceCost {
	if local {
		tariff = nil
	}
	counts, input, invalid := costCounts(usage, tariff)
	entry := inferenceCost{counts: counts, local: local, invalid: invalid, equivalent: tariff != nil && tariff.Equivalent}
	for i, n := range counts {
		if tariff != nil && !tariff.Variable {
			entry.rates[i] = tariff.Prices[i].At(input)
		}
		switch {
		case local && n != nil:
			entry.amounts[i] = new(float64)
		case tariff == nil || n == nil || invalid && i != pricing.Output:
			entry.partial = entry.partial || !local
		case *n == 0:
			entry.amounts[i] = new(float64)
		case entry.rates[i] != nil:
			amount := float64(*n) * (*entry.rates[i] / 1e6)
			entry.amounts[i] = &amount
		default:
			entry.partial = true
		}
	}
	if !invalid && entry.rates[pricing.Input] != nil &&
		entry.amounts[pricing.Read] != nil && entry.amounts[pricing.Write] != nil {
		var saving float64
		for _, i := range []int{pricing.Read, pricing.Write} {
			if n := *counts[i]; n > 0 {
				saving += float64(n) * ((*entry.rates[pricing.Input] - *entry.rates[i]) / 1e6)
			}
		}
		entry.saving = &saving
	}
	return entry
}

func (t *costTotal) add(entry inferenceCost) {
	t.inferences++
	if entry.local {
		t.local++
		return
	}
	if entry.partial {
		t.partial++
	}
	var known bool
	for _, amount := range entry.amounts {
		if amount != nil {
			t.amount += *amount
			known = true
		}
	}
	if known {
		t.estimates++
		t.equivalent = t.equivalent || entry.equivalent
	} else {
		t.unpriced++
	}
}

func (g *costGroup) add(entry inferenceCost, tariff *pricing.Tariff) {
	g.costTotal.add(entry)
	if tariff != nil {
		g.tariff = tariff
		if g.firstDate == "" {
			g.firstDate = tariff.Date
		}
		if tariff.Variable {
			g.variableCount++
		}
	} else if !entry.local {
		g.unknownTariffs++
	}
	if entry.invalid {
		g.invalidUsage++
	}
	for i, n := range entry.counts {
		c := &g.categories[i]
		if n != nil {
			c.tokens += uint64(*n)
			c.measured++
		}
		if amount := entry.amounts[i]; amount != nil {
			c.amount += *amount
			c.priced++
		} else if n != nil && !entry.local {
			c.missingPrice++
		}
		if rate := entry.rates[i]; rate != nil {
			if !c.hasRate {
				c.minRate, c.maxRate, c.hasRate = *rate, *rate, true
			}
			c.minRate, c.maxRate = min(c.minRate, *rate), max(c.maxRate, *rate)
		}
	}
	if entry.saving != nil {
		g.saving += *entry.saving
		g.comparisons++
	}
}

func (t costTotal) label(short bool) string {
	switch {
	case t.inferences != 0 && t.local == t.inferences:
		return "Local"
	case t.estimates == 0:
		return "—"
	}
	if short {
		// Le passage en centimes peut placer un montant exact un cran au-dessus de l’entier.
		cents := math.Ceil(math.Nextafter(t.amount*100, 0))
		return fmt.Sprintf("≈$%.2f", cents/100)
	}
	text := dollars(t.amount)
	if t.partial != 0 || t.equivalent {
		text += "*"
	}
	return text
}

func dollars(n float64) string {
	if n < 0 {
		return "−" + dollars(-n)
	}
	if n > 0 && n < 0.000000001 {
		return "< $0.000000001"
	}
	return "$" + strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.9f", n), "0"), ".")
}

func (s sessionCost) detail() string {
	var text strings.Builder
	fmt.Fprintf(&text, "Coût estimé · Échap pour revenir\n\nSession : %s · %d inférence(s)\nDernier tour : %s · %d inférence(s)\n",
		s.session.label(false), s.session.inferences, s.last.label(false), s.last.inferences)
	if s.session.inferences == 0 {
		text.WriteString("\nAucun envoi mesuré depuis le lancement.")
		return text.String()
	}
	if s.session.partial != 0 {
		fmt.Fprintf(&text, "\n* Sous-total partiel : %d inférence(s) incomplètement chiffrée(s), dont %d sans estimation.", s.session.partial, s.session.unpriced)
	}
	if s.session.equivalent {
		text.WriteString("\n* Équivalent API pour un abonnement : ce montant n’est pas débité par Maki.")
	}
	text.WriteString("\nMontants en USD, pas une facture.\n")
	keys := make([]costRoute, 0, len(s.groups))
	for route := range s.groups {
		keys = append(keys, route)
	}
	slices.SortFunc(keys, func(a, b costRoute) int {
		if a.provider != b.provider {
			return strings.Compare(a.provider, b.provider)
		}
		return strings.Compare(a.model, b.model)
	})
	for _, route := range keys {
		s.groups[route].describe(&text, route)
	}
	return text.String()
}

func (g *costGroup) describe(text *strings.Builder, route costRoute) {
	fmt.Fprintf(text, "\n%s / %s : %s · %d inférence(s)\n", SessionInfo{Provider: route.provider}.providerLabel(), statusText(route.model), g.label(false), g.inferences)
	if t := g.tariff; t != nil {
		date := t.Date
		if date != g.firstDate {
			date = g.firstDate + " à " + date
		}
		if t.Equivalent {
			fmt.Fprintf(text, "  Équivalent API standard : %s\n", t.Reference)
		}
		fmt.Fprintf(text, "  Tarifs : %s (consulté le %s, UTC)\n", t.Source, date)
	}
	if g.unknownTariffs > 0 {
		fmt.Fprintf(text, "  Tarif inconnu : %d inférence(s).\n", g.unknownTariffs)
	}
	if g.variableCount > 0 {
		fmt.Fprintf(text, "  Tarif conditionnel non résolu : %d inférence(s).\n", g.variableCount)
	}
	if g.invalidUsage > 0 {
		fmt.Fprintf(text, "  Compteurs d’entrée incohérents : %d inférence(s).\n", g.invalidUsage)
	}
	for i, category := range [...]string{"Entrée hors cache", "Lecture cache", "Écriture cache", "Sortie"} {
		g.categories[i].describe(text, category, g.inferences, g.local == g.inferences)
	}
	if g.comparisons > 0 {
		fmt.Fprintf(text, "  Économie estimée face à la même entrée sans cache : %s (%d/%d inférences).\n", dollars(g.saving), g.comparisons, g.inferences)
	}
}

func (c costCategory) describe(text *strings.Builder, name string, inferences int, local bool) {
	count, amount := "—", "—"
	if c.measured > 0 {
		count = fmt.Sprint(c.tokens)
	}
	if c.priced > 0 || local {
		amount = dollars(c.amount)
	}
	fmt.Fprintf(text, "  %s : %s tokens · %s", name, count, amount)
	if c.hasRate {
		rate := dollars(c.minRate)
		if c.minRate != c.maxRate {
			rate += " à " + dollars(c.maxRate)
		}
		fmt.Fprintf(text, " · %s / million", rate)
	}
	if missing := inferences - c.measured; missing > 0 {
		fmt.Fprintf(text, " · %d compteur(s) absent(s)", missing)
	}
	if c.missingPrice > 0 {
		fmt.Fprintf(text, " · %d montant(s) indéterminé(s)", c.missingPrice)
	}
	text.WriteByte('\n')
}
