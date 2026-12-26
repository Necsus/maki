package pricing

import (
	"strings"
	"testing"
)

func TestRatesForContextTier(t *testing.T) {
	raw := []byte(`{"text":{"input":{"price":2,"cache":{"read":0.4,"write":{"30m":2.5}},"overrides":[{"when":{"context":{"gt":1000}},"price":4,"cache":{"read":0.8}}]},"output":{"price":8}},"multipliers":[{"when":{"batch": { "equals": true }},"factor":0.5}]}`)
	tariff := Decode(raw, "fictif", "2026-01-02", "", false)
	if tariff == nil || tariff.Variable || !tariff.Prices[Write].Applicable || tariff.Prices[Write].Base != nil {
		t.Fatalf("tarif fictif incorrect : %+v", tariff)
	}
	base, above := 1000, 1001
	for _, tc := range []struct {
		input *int
		want  float64
	}{{nil, -1}, {&base, 2}, {&above, 4}} {
		got := tariff.Prices[Input].At(tc.input)
		if tc.want < 0 && got != nil || tc.want >= 0 && (got == nil || *got != tc.want) {
			t.Fatalf("tarif d’entrée incorrect pour %v : %v", tc.input, got)
		}
	}
	variable := strings.Replace(string(raw), `"batch": { "equals": true }`, `"date":{"gte":"2027-01-01"}`, 1)
	if rate := Decode([]byte(variable), "fictif", "2026-01-02", "", false); rate == nil || !rate.Variable {
		t.Fatal("un coefficient conditionnel inconnu ne doit pas fournir de montant")
	}
}

func TestEmbeddedCatalog(t *testing.T) {
	book := equivalents()
	for _, route := range []string{"openai", "copilot", "opencode-go"} {
		if len(book[route]) == 0 {
			t.Fatalf("catalogue vide : %s", route)
		}
		for model, tariff := range book[route] {
			if tariff == nil || !tariff.Equivalent || tariff.Date == "" || tariff.Source != ModelsDev || tariff.Reference == "" {
				t.Fatalf("équivalent API non traçable : %s / %s (%+v)", route, model, tariff)
			}
		}
	}
	if APIEquivalent("opencode", "inexistant") != nil || APIEquivalent("openai", "inexistant") != nil {
		t.Fatal("Maki doit laisser le tarif inconnu sans correspondance exacte")
	}
}
