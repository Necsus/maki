package ui

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/pricing"
	"github.com/necsus/maki/internal/provider"
)

const testTariff = `{"text":{"input":{"price":2,"cache":{"read":0.4,"write":3}},"output":{"price":8}}}`

func assertUSD(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("montant %.12f USD, attendu %.12f", got, want)
	}
}

func TestPriceInference(t *testing.T) {
	tariff := pricing.Decode([]byte(testTariff), "fictif", "2026-01-02", "", false)
	n := func(tokens int) *int { return &tokens }
	for _, tc := range []struct {
		name          string
		usage         agent.Usage
		amount, saved float64
		partial       bool
	}{
		{"lecture", agent.Usage{Input: n(1000), Cached: n(500), CacheWrite: n(0), Output: n(100)}, 0.002, 0.0008, false},
		{"écriture incluse", agent.Usage{Input: n(1000), Cached: n(500), CacheWrite: n(200), Output: n(100)}, 0.0022, 0.0006, false},
		{"Messages ventilé", agent.Usage{Input: n(1000), Uncached: n(300), Cached: n(500), CacheWrite: n(200), Output: n(100)}, 0.0022, 0.0006, false},
		{"écriture inconnue", agent.Usage{Input: n(1000), Cached: n(500), Output: n(100)}, 0.001, 0, true},
		{"entrée inconnue", agent.Usage{Cached: n(500), CacheWrite: n(200), Output: n(100)}, 0.0016, 0.0006, true},
		{"écriture seule", agent.Usage{Input: n(1000), Cached: n(0), CacheWrite: n(1000), Output: n(0)}, 0.003, -0.001, false},
		{"zéro", agent.Usage{Input: n(0), Output: n(0)}, 0, 0, false},
		{"absent", agent.Usage{}, 0, 0, true},
		{"compteurs incohérents", agent.Usage{Input: n(1000), Cached: n(600), CacheWrite: n(500), Output: n(100)}, 0.0008, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := priceInference(tc.usage, tariff, false)
			var total costTotal
			total.add(entry)
			assertUSD(t, total.amount, tc.amount)
			comparable := !tc.partial || tc.saved != 0
			if entry.partial != tc.partial || (entry.saving != nil) != comparable {
				t.Fatalf("ventilation incorrecte : %+v", entry)
			}
			if comparable {
				assertUSD(t, *entry.saving, tc.saved)
			}
		})
	}
}

func TestSessionCostLabels(t *testing.T) {
	var s sessionCost
	if want := "—"; s.session.label(true) != want {
		t.Fatal(s.detail())
	}
	local := costRoute{"ollama", "fictif"}
	s.add(local, agent.Inference{Local: true})
	if s.session.label(true) != "Local" {
		t.Fatal(s.detail())
	}
	s.add(costRoute{"opencode-go", "modele-inconnu"}, agent.Inference{})
	if s.session.label(true) != "—" || !strings.Contains(s.detail(), "Tarif inconnu") {
		t.Fatal(s.detail())
	}
	tariff := pricing.Decode([]byte(testTariff), "fictif", "2026-01-02", "api/fictif", true)
	route := costRoute{"copilot", "fictif"}
	output := 50
	tiny := agent.Inference{Usage: agent.Usage{Input: new(int), Output: &output}, Tariff: tariff}
	s.add(route, tiny)
	if s.session.label(true) != "≈$0.01" {
		t.Fatal(s.detail())
	}
	for range 2 {
		s.add(route, tiny)
	}
	assertUSD(t, s.session.amount, 0.0012)
	if s.session.label(true) != "≈$0.01" || s.session.label(false) != "$0.0012*" {
		t.Fatal(s.detail())
	}
	for _, want := range []string{"Équivalent API", "abonnement", "api/fictif", "Sous-total partiel", "fictif (consulté le 2026-01-02, UTC)"} {
		if !strings.Contains(s.detail(), want) {
			t.Fatalf("%q absent de %q", want, s.detail())
		}
	}
}

func TestSessionCostRoundsOnlyHeaderUpToCent(t *testing.T) {
	for _, tc := range []struct {
		amount         float64
		header, detail string
	}{
		{0, "≈$0.00", "$0"},
		{0.000983606, "≈$0.01", "$0.000983606"},
		{0.069999999, "≈$0.07", "$0.069999999"},
		{0.07, "≈$0.07", "$0.07"},
		{0.070000001, "≈$0.08", "$0.070000001"},
		{12.30, "≈$12.30", "$12.3"},
	} {
		total := costTotal{estimates: 1, amount: tc.amount}
		if short, detail := total.label(true), total.label(false); short != tc.header || detail != tc.detail {
			t.Errorf("montant %.9f : bandeau %q, détail %q ; attendu %q, %q", tc.amount, short, detail, tc.header, tc.detail)
		}
	}
}

func TestCostRequiresConfirmedLocalInference(t *testing.T) {
	for _, tc := range []struct{ show, want string }{
		{`{"capabilities":["completion"]}`, "Local"},
		{`{"capabilities":["completion"],"remote_host":"https://remote.example"}`, "—"},
		{`{}`, "—"},
	} {
		t.Run(tc.show, func(t *testing.T) {
			tr := &localTransport{show: tc.show, streams: []string{plainStream}}
			m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test"}, false)
			finishModelTurn(t, m, "question fictive")
			if m.cost.session.label(true) != tc.want || tr.checks != 1 || len(tr.requests) != 1 {
				t.Fatal(m.cost.detail())
			}
		})
	}
}

const measuredCost = `{"input_tokens":1000,"output_tokens":100,"input_tokens_details":{"cached_tokens":500,"cache_write_tokens":0}}`

func costEvent(event, usage string) string {
	return fmt.Sprintf("data: {\"type\":%q,\"response\":{\"usage\":%s}}\n\n", event, usage)
}

type waitCostStream struct {
	ctx     context.Context
	waiting chan struct{}
}

func (r waitCostStream) Read([]byte) (int, error) {
	close(r.waiting)
	<-r.ctx.Done()
	return 0, r.ctx.Err()
}

func TestSessionCostOpenCode(t *testing.T) {
	t.Setenv("OPENCODE_API_KEY", openCodeConversationKey)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	waiting := make(chan struct{})
	var lists, calls int
	delta := `data: {"type":"response.output_text.delta","delta":"Réponse fictive"}` + "\n\n"
	answered := delta + costEvent("response.completed", measuredCost)
	called := strings.Replace(toolCallStream("echo_test", `{"word":"fictif"}`), `{"input_tokens":10,"output_tokens":3}`, measuredCost, 1)
	partial := costEvent("response.in_progress", `{"input_tokens":600,"input_tokens_details":{"cached_tokens":250,"cache_write_tokens":100}}`)
	tr := openCodeSelectionTransport(func(req *http.Request) (*http.Response, error) {
		var stream io.Reader
		switch req.Method + " " + req.URL.Path {
		case "GET /inference/v1/models":
			lists++
			stream = strings.NewReader(fmt.Sprintf(`{"data":[%s,%s]}`, costModel("fictif-a"), costModel("fictif-b")))
		case "POST /inference/openai/v1/responses":
			calls++
			switch calls {
			case 2:
				stream = strings.NewReader(called)
			case 3:
				stream = io.MultiReader(strings.NewReader(partial), waitCostStream{req.Context(), waiting})
			case 6:
				return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
			default:
				stream = strings.NewReader(answered)
			}
		default:
			return nil, fmt.Errorf("requête inattendue : %s %s", req.Method, req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(stream)}, nil
	})
	p, err := provider.New("opencode", "", &http.Client{Transport: tr}, nil)
	if err != nil {
		t.Fatal(err)
	}
	option := "echo_test"
	tools := selectTestTools(t, &option, syntheticTool(func(context.Context, map[string]any) (string, error) { return "résultat fictif", nil }))
	m := newTUI(ctx, agent.NewFromCatalog(p, "fictif-a"), SessionInfo{Provider: "opencode", Model: "fictif-a", Tools: tools}, false)
	finishModelTurn(t, m, "question privée fictive")
	previous, footer := m.conversation, m.footer()
	submitModelTest(m, "essaye l’outil")
	m.Update(m.turn.next()) // Mesure de la demande d’outil, avant la relance.
	if m.turn == nil || !strings.Contains(m.header(), "≈$0.01") || m.cost.last.inferences != 1 || m.footer() != footer {
		t.Fatalf("mise à jour intermédiaire : %q / %s", m.header(), m.cost.detail())
	}
	t.Logf("Barre pendant la génération : %q", m.header())
	checkCostHeader(t, m)
	m.Update(nextTranscriptFragment(m)) // Statut de l’outil, puis la relance attend une annulation.
	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatal("la relance n’a pas reçu ses compteurs")
	}
	key(m, tea.KeyEsc)
	m.Update(m.turn.next())
	if m.turn != nil || m.conversation != previous || m.footer() != footer || m.cost.session.inferences != 3 || m.cost.last.inferences != 2 {
		t.Fatal(m.cost.detail())
	}
	assertUSD(t, m.cost.last.amount, 0.0029)
	checkCostInspection(t, m)

	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)
	assertUSD(t, m.cost.last.amount, 0.002)
	before := m.cost.session
	m.selection = &selection{provider: "opencode", chosen: "fictif-b"}
	m.applySelection(agent.NewFromCatalog(p, "fictif-b"))
	submitModelTest(m, "/clear")
	if m.cost.session != before || len(m.conversation.Messages) != 0 {
		t.Fatal("le changement de modèle ou /clear a modifié le cumul")
	}
	finishModelTurn(t, m, "nouveau modèle")
	assertUSD(t, m.cost.session.amount, 0.0089)
	finishModelTurn(t, m, "requête refusée")
	if m.cost.last.label(false) != "—" || m.cost.last.unpriced != 1 || m.cost.session.inferences != 6 {
		t.Fatal(m.cost.detail())
	}
	assertUSD(t, m.cost.session.amount, 0.0089)
	if lists != 2 || calls != 6 || len(m.cost.groups) != 2 || !strings.Contains(m.cost.detail(), "fictif-b") {
		t.Fatalf("catalogues : %d, générations : %d, détails : %s", lists, calls, m.cost.detail())
	}
	fresh := newTUI(ctx, m.agent, m.session, false)
	if fresh.cost.session.inferences != 0 || !strings.Contains(fresh.header(), "—") {
		t.Fatal("cumul partagé entre lancements")
	}
}

func costModel(id string) string {
	return fmt.Sprintf(`{"id":%q,"type":"chat","modalities":{"input":["text"],"output":["text"]},"capabilities":{"tools":{"supported":true}},"cost":%s}`, id, testTariff)
}

func checkCostHeader(t *testing.T, m *tui) {
	t.Helper()
	width, height := m.width, m.height
	defer m.resize(width, height)
	m.resize(lipgloss.Width(m.model), height)
	if m.header() != m.model || lipgloss.Height(m.View()) != height || !strings.Contains(m.View(), m.editor.View()) {
		t.Fatalf("collision dans la barre : %q", m.header())
	}
}

func checkCostInspection(t *testing.T, m *tui) {
	t.Helper()
	before, conversation := m.cost.session, m.conversation
	key(m, tea.KeyEsc)
	typeKeys(m, "/cos")
	if !strings.Contains(m.commandMenuView(), "/cost") {
		t.Fatal("/cost absent du menu")
	}
	key(m, tea.KeyEnter)
	detail := m.inspection
	t.Logf("%s", detail)
	for _, want := range []string{"Session : $0.0049* · 3 inférence(s)", "Dernier tour : $0.0029* · 2", "$0.0019", "Écriture cache : 100 tokens", "compteur(s) absent(s)", "https://opencode.ai/inference/v1/models"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("%q absent de %q", want, detail)
		}
	}
	submitModelTest(m, "/cost")
	if m.turn != nil || m.inspection != detail || strings.Contains(detail, "privée") || m.cost.session != before || m.conversation != conversation {
		t.Fatal("l’inspection a changé le cumul, le contexte ou transmis une requête")
	}
}
