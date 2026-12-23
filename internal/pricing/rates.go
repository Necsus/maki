// Package pricing describes text inference tariffs in USD per million tokens.
package pricing

import (
	_ "embed"
	"encoding/json"
	"math"
	"sync"
	"time"
)

const (
	Input = iota
	Read
	Write
	Output
	Categories
)

const ModelsDev = "https://models.dev/experimental/v2.0/api.json?include=openai-chatgpt&type=chat"

// Tariff is immutable after publication. A nil price is not a zero price.
type Tariff struct {
	Source, Date, Reference string
	Equivalent, Variable    bool
	Prices                  [Categories]Price
}

type Price struct {
	Applicable  bool
	Base, Above *float64
	Threshold   int // Use Above when total input is strictly greater.
}

func (p Price) At(input *int) *float64 {
	if p.Threshold > 0 {
		if input == nil {
			return nil
		}
		if *input > p.Threshold {
			return p.Above
		}
	}
	return p.Base
}

type rate struct {
	Price json.RawMessage `json:"price"`
	Cache struct {
		Read, Write json.RawMessage
	} `json:"cache"`
}

type textRate struct {
	rate
	Overrides []struct {
		rate
		When map[string]json.RawMessage `json:"when"`
	} `json:"overrides"`
}

func number(raw json.RawMessage) *float64 {
	var n *float64
	if json.Unmarshal(raw, &n) != nil || n == nil || *n < 0 || math.IsInf(*n, 0) {
		return nil
	}
	return n
}

func (r textRate) prices(fields ...func(rate) json.RawMessage) []Price {
	prices := make([]Price, len(fields))
	for i, get := range fields {
		raw := get(r.rate)
		prices[i] = Price{Applicable: len(raw) != 0, Base: number(raw)}
	}
	for _, override := range r.Overrides {
		var condition map[string]int
		known := len(r.Overrides) == 1 && len(override.When) == 1 &&
			json.Unmarshal(override.When["context"], &condition) == nil && len(condition) == 1 && condition["gt"] > 0
		for i, get := range fields {
			if raw := get(override.rate); len(raw) != 0 {
				if known {
					prices[i].Applicable = true
					prices[i].Threshold, prices[i].Above = condition["gt"], number(raw)
				} else {
					prices[i] = Price{Applicable: true}
				}
			}
		}
	}
	return prices
}

// Decode reads the cost object used by models.dev and OpenCode. Rates by cache
// lifetime are intentionally left unpriced unless a single rate is supplied.
func Decode(raw json.RawMessage, source, date, reference string, equivalent bool) *Tariff {
	var data struct {
		Text        struct{ Input, Output textRate }
		Multipliers []struct {
			When   map[string]json.RawMessage
			Factor json.RawMessage
		}
	}
	if len(raw) == 0 || json.Unmarshal(raw, &data) != nil {
		return nil
	}
	price := func(r rate) json.RawMessage { return r.Price }
	read := func(r rate) json.RawMessage { return r.Cache.Read }
	write := func(r rate) json.RawMessage { return r.Cache.Write }
	t := &Tariff{Source: source, Date: date, Reference: reference, Equivalent: equivalent}
	copy(t.Prices[:], data.Text.Input.prices(price, read, write))
	t.Prices[Output] = data.Text.Output.prices(price)[0]
	if !t.Prices[Input].Applicable && !t.Prices[Output].Applicable {
		return nil
	}
	for _, mult := range data.Multipliers {
		if affectsText(mult.Factor) && !standardRate(mult.When, equivalent) {
			t.Variable = true
		}
	}
	return t
}

func affectsText(raw json.RawMessage) bool {
	var byKind map[string]json.RawMessage
	if json.Unmarshal(raw, &byKind) == nil && byKind != nil {
		return len(byKind["text"]) != 0
	}
	return true // A scalar applies to all categories; unknown forms are not safe to ignore.
}

// Maki sends neither batch requests nor a special service tier. A comparison
// with a public API uses its standard global rate, not regional surcharges.
func standardRate(when map[string]json.RawMessage, equivalent bool) bool {
	if len(when) != 1 {
		return false
	}
	var batch struct{ Equals bool }
	if json.Unmarshal(when["batch"], &batch) == nil {
		return batch.Equals
	}
	var tier struct{ Equals string }
	if json.Unmarshal(when["service_tier"], &tier) == nil {
		return tier.Equals == "flex" || tier.Equals == "priority"
	}
	var not struct{ Region struct{ Equals string } }
	return equivalent && json.Unmarshal(when["not"], &not) == nil && not.Region.Equals == "global"
}

//go:embed catalog.json
var catalogJSON []byte

var equivalents = sync.OnceValue(func() map[string]map[string]*Tariff { return loadCatalog(catalogJSON) })

func loadCatalog(data []byte) map[string]map[string]*Tariff {
	var book struct {
		Date   string
		Routes map[string]map[string]struct {
			Reference string
			Cost      json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &book); err != nil {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, book.Date); err != nil {
		return nil
	}
	routes := make(map[string]map[string]*Tariff, len(book.Routes))
	for route, models := range book.Routes {
		routes[route] = make(map[string]*Tariff, len(models))
		for id, entry := range models {
			if entry.Reference != "" {
				routes[route][id] = Decode(entry.Cost, ModelsDev, book.Date, entry.Reference, true)
			}
		}
	}
	return routes
}

func APIEquivalent(route, model string) *Tariff { return equivalents()[route][model] }
