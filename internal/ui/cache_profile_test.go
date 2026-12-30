package ui

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/cachemeta"
	"github.com/necsus/maki/internal/provider/responses"
)

func testSegment(kind agent.SegmentKind, position int, raw string) agent.EncodedSegment {
	return agent.EncodedSegment{Kind: kind, Position: position, Bytes: len(raw), Fingerprint: sha256.Sum256([]byte(raw))}
}

func toCacheSegments(segments ...agent.EncodedSegment) []cacheSegment {
	out := make([]cacheSegment, len(segments))
	for i, segment := range segments {
		out[i] = cacheSegment{kind: segment.Kind, position: segment.Position, bytes: segment.Bytes, fingerprint: segment.Fingerprint}
	}
	return out
}

func TestCacheComparisonSeveritiesAndFullFingerprint(t *testing.T) {
	base := func() []agent.EncodedSegment {
		return []agent.EncodedSegment{
			testSegment(agent.SegmentParameters, 0, `{"store":false}`),
			testSegment(agent.SegmentInstructions, 0, "instructions"),
			testSegment(agent.SegmentTools, 0, "tools"),
			testSegment(agent.SegmentMessage, 0, "message 0"),
			testSegment(agent.SegmentMessage, 1, "message 1"),
		}
	}
	prev := cacheColumn{route: "responses", segments: toCacheSegments(base()...)}
	ident := func(mutate func([]agent.EncodedSegment) []agent.EncodedSegment) cacheColumn {
		segments := base()
		if mutate != nil {
			segments = mutate(segments)
		}
		return cacheColumn{route: "responses", segments: toCacheSegments(segments...)}
	}
	for _, tc := range []struct {
		name      string
		next      cacheColumn
		divergent bool
		full      bool
		first     cacheRowKey
	}{
		{"identique", ident(nil), false, false, cacheRowKey{}},
		{"paramètres", ident(func(s []agent.EncodedSegment) []agent.EncodedSegment {
			s[0] = testSegment(agent.SegmentParameters, 0, `{"reasoning":{"effort":"high"},"store":false}`)
			return s
		}), true, true, cacheRowKey{agent.SegmentParameters, 0}},
		{"paramètres apparus", cacheColumn{route: "responses", segments: toCacheSegments(base()[1:]...)}, true, true, cacheRowKey{agent.SegmentParameters, 0}},
		{"instructions", ident(func(s []agent.EncodedSegment) []agent.EncodedSegment {
			s[1] = testSegment(agent.SegmentInstructions, 0, "instructions modifiées")
			return s
		}), true, true, cacheRowKey{agent.SegmentInstructions, 0}},
		{"outils", ident(func(s []agent.EncodedSegment) []agent.EncodedSegment {
			s[2] = testSegment(agent.SegmentTools, 0, "autre outil")
			return s
		}), true, true, cacheRowKey{agent.SegmentTools, 0}},
		{"outils disparus", ident(func(s []agent.EncodedSegment) []agent.EncodedSegment {
			return append(s[:2], s[3:]...)
		}), true, true, cacheRowKey{agent.SegmentTools, 0}},
		{"message intermédiaire", ident(func(s []agent.EncodedSegment) []agent.EncodedSegment {
			s[3] = testSegment(agent.SegmentMessage, 0, "message 0 modifié")
			return s
		}), true, true, cacheRowKey{agent.SegmentMessage, 0}},
		{"dernier message", ident(func(s []agent.EncodedSegment) []agent.EncodedSegment {
			s[4] = testSegment(agent.SegmentMessage, 1, "message 1 modifié")
			return s
		}), true, false, cacheRowKey{agent.SegmentMessage, 1}},
		{"message ajouté en fin", ident(func(s []agent.EncodedSegment) []agent.EncodedSegment {
			return append(s, testSegment(agent.SegmentMessage, 2, "nouveau"))
		}), false, false, cacheRowKey{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareCacheColumns(prev, tc.next)
			if !tc.divergent {
				if got != nil {
					t.Fatalf("divergence inattendue : %+v", got)
				}
				return
			}
			if got == nil || got.full != tc.full || got.first != tc.first {
				t.Fatalf("divergence : %+v, attendu full=%v first=%+v", got, tc.full, tc.first)
			}
		})
	}

	// Même préfixe affiché sur 4 caractères hexadécimaux, empreintes complètes différentes.
	samePrefixA := cacheColumn{route: "responses", segments: []cacheSegment{{kind: agent.SegmentParameters, fingerprint: [32]byte{0xab, 0xcd}}}}
	samePrefixB := cacheColumn{route: "responses", segments: []cacheSegment{{kind: agent.SegmentParameters, fingerprint: [32]byte{0xab, 0xcd, 0x01}}}}
	if shortFingerprint(samePrefixA.segments[0].fingerprint) != shortFingerprint(samePrefixB.segments[0].fingerprint) {
		t.Fatal("préfixe de test identique attendu")
	}
	if got := compareCacheColumns(samePrefixA, samePrefixB); got == nil {
		t.Fatal("collision sur quatre caractères non détectée")
	}
}

func TestCacheHistoryChainsRestartsAndBound(t *testing.T) {
	var history cacheHistory
	encoded := agent.EncodedRequest{Route: agent.RouteResponses, Segments: []agent.EncodedSegment{
		testSegment(agent.SegmentInstructions, 0, "instructions"),
		testSegment(agent.SegmentMessage, 0, "q1"),
	}}
	history.restart("/clear") // sans historique : aucun marqueur
	history.record("ollama", "m1", encoded, agent.Usage{})
	history.record("ollama", "m1", agent.EncodedRequest{Route: agent.RouteResponses, Segments: append(encoded.Segments, testSegment(agent.SegmentMessage, 1, "a1"))}, agent.Usage{})
	history.restart("/clear")
	history.restart("compaction") // avant la prochaine requête : même chaîne, raisons cumulées
	history.record("ollama", "m1", encoded, agent.Usage{})
	history.record("openai", "m1", agent.EncodedRequest{Route: agent.RouteResponses, Segments: encoded.Segments}, agent.Usage{})
	history.record("openai", "m2", agent.EncodedRequest{Route: agent.RouteResponses, Segments: encoded.Segments}, agent.Usage{})
	history.record("openai", "m2", agent.EncodedRequest{Route: agent.RouteMessages, Segments: encoded.Segments}, agent.Usage{})
	if len(history.chains) != 5 {
		t.Fatalf("chaînes : %+v", history.chains)
	}
	if history.chains[0].restart != "" || len(history.chains[0].columns) != 2 {
		t.Fatalf("chaîne initiale : %+v", history.chains[0])
	}
	if !strings.Contains(history.chains[1].restart, "/clear") || !strings.Contains(history.chains[1].restart, "compaction") {
		t.Fatalf("raisons cumulées : %q", history.chains[1].restart)
	}
	for i, want := range []string{"provider changed", "model changed", "protocol route changed"} {
		if !strings.Contains(history.chains[i+2].restart, want) {
			t.Fatalf("chaîne %d : %q, attendu %q", i+2, history.chains[i+2].restart, want)
		}
	}

	// Historique borné : les plus anciennes colonnes disparaissent, sans contenu.
	var bounded cacheHistory
	for i := 0; i < cacheHistoryLimit+5; i++ {
		segment := testSegment(agent.SegmentMessage, 0, "message "+strings.Repeat("x", i+1))
		bounded.record("ollama", "m1", agent.EncodedRequest{Route: agent.RouteResponses, Segments: []agent.EncodedSegment{segment}}, agent.Usage{})
	}
	count := 0
	for _, chain := range bounded.chains {
		count += len(chain.columns)
	}
	if count != cacheHistoryLimit || len(bounded.chains) != 1 || bounded.chains[0].columns[0].chainPosition != 6 {
		t.Fatalf("borne : %d colonnes, chaînes %+v", count, bounded.chains)
	}
	detail := bounded.detail()
	if strings.Contains(detail, "xxxxxx") || strings.Contains(detail, "message ") {
		t.Fatal("contenu conservé dans l'historique ou la vue")
	}
}

func (h cacheHistory) detail() string {
	return h.detailWidth(0)
}

func (h cacheHistory) detailWidth(width int) string {
	var b strings.Builder
	writeCacheDetail(&b, h, width)
	return b.String()
}

func TestCacheGridCountersWidthAndNoColor(t *testing.T) {
	i := func(value int) *int { return &value }
	var history cacheHistory
	segments := []agent.EncodedSegment{
		testSegment(agent.SegmentParameters, 0, `{"store":false}`),
		testSegment(agent.SegmentInstructions, 0, "instructions"),
		testSegment(agent.SegmentTools, 0, "tools"),
		testSegment(agent.SegmentMessage, 0, "message stable"),
	}
	for _, usage := range []agent.Usage{
		{Input: i(1000), Cached: i(500), Output: i(100)},
		{},
		{Input: i(800), Uncached: i(300), Cached: i(500), CacheWrite: i(200), Output: i(100)},
		{Input: i(1200), Cached: i(0), CacheWrite: i(0), Output: i(50)},
	} {
		history.record("ollama", "test", agent.EncodedRequest{Route: agent.RouteResponses, Segments: segments}, usage)
	}
	// Divergence sur la deuxième requête seulement, puis stabilité.
	history.chains[0].columns[1].divergence = &cacheDivergence{
		full: true, first: cacheRowKey{agent.SegmentParameters, 0},
		rows: []cacheRowKey{{agent.SegmentParameters, 0}},
	}
	detail := history.detail()
	for _, want := range []string{
		"Prefix and cache (encoded JSON on the wire)",
		"Chain 1",
		"Cells: first 4 hex characters of the SHA-256 fingerprint and encoded JSON bytes on the wire.",
		"#1",
		"#2!",
		"Provider cache counters (per inference)",
		"Input",
		"Cache read",
		"Cache write",
		"Cache rate",
		"50.0%",
		"Divergences",
		"full prefix invalidation",
		"first divergent row 1: Parameters",
		"—",
	} {
		if !strings.Contains(detail, want) {
			t.Fatalf("%q absent :\n%s", want, detail)
		}
	}
	if strings.Contains(detail, "50.0%                ") && strings.Contains(detail, "NaN") {
		t.Fatal("taux de cache incohérent")
	}

	plain := newPalette(false).statsView(history.detailWidth(32), 32)
	if strings.Contains(plain, "\x1b") {
		t.Fatalf("couleur avec NO_COLOR : %q", plain)
	}
	for _, line := range strings.Split(plain, "\n") {
		if ansi.StringWidth(line) > 32 {
			t.Fatalf("ligne trop large (%d) : %q", ansi.StringWidth(line), line)
		}
	}
	flat := strings.Join(strings.Fields(plain), " ")
	for _, want := range []string{"Prefix and cache", "Divergences", "full prefix invalidation", "first divergent row 1: Parameters"} {
		if !strings.Contains(flat, want) {
			t.Fatalf("%q absent en largeur étroite :\n%s", want, plain)
		}
	}
	color := palette{command: tint("35"), gray: tint("90"), rule: tint("90"), green: tint("32"), red: tint("31")}
	colored := color.statsView(history.detailWidth(80), 80)
	if ansi.Strip(colored) != newPalette(false).statsView(history.detailWidth(80), 80) {
		t.Fatalf("la couleur modifie le texte :\n%s", colored)
	}
	first := history.chains[0].columns[0].segments[0]
	if !strings.Contains(colored, color.green.paint(shortFingerprint(first.fingerprint))) {
		t.Fatalf("empreinte stable non verte :\n%s", colored)
	}
	if !strings.Contains(colored, color.red.paint(shortFingerprint(first.fingerprint))) {
		t.Fatalf("empreinte divergente non rouge :\n%s", colored)
	}
	for _, line := range strings.Split(colored, "\n") {
		if ansi.StringWidth(line) > 80 {
			t.Fatalf("ligne colorée trop large (%d) : %q", ansi.StringWidth(line), line)
		}
	}
}

func TestCacheGridFingerprintColors(t *testing.T) {
	p := palette{green: tint("32"), red: tint("31"), gray: tint("90")}
	line := "Parameters  2411 45B  9f2c 45B!  2411 45B  —"
	got := p.cacheGridLine(line)
	if ansi.Strip(got) != line {
		t.Fatalf("texte modifié : %q", got)
	}
	for _, want := range []string{
		p.green.paint("2411"),
		p.red.paint("9f2c"),
		p.red.paint("!"),
		p.gray.paint("  —"),
		p.gray.paint(" 45B"),
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q absent de %q", want, got)
		}
	}
	if strings.Contains(got, p.red.paint("2411")) || strings.Contains(got, p.green.paint("9f2c")) {
		t.Fatalf("couleur de divergence incorrecte : %q", got)
	}
	compact := "Message 0  abcd  9f2c!  abcd"
	gotCompact := p.cacheGridLine(compact)
	if ansi.Strip(gotCompact) != compact {
		t.Fatalf("texte compact modifié : %q", gotCompact)
	}
	if !strings.Contains(gotCompact, p.green.paint("abcd")) || !strings.Contains(gotCompact, p.red.paint("9f2c")) || !strings.Contains(gotCompact, p.red.paint("!")) {
		t.Fatalf("couleur compacte incorrecte : %q", gotCompact)
	}
	if plain := newPalette(false).cacheGridLine(compact); plain != compact {
		t.Fatalf("NO_COLOR modifié : %q", plain)
	}
}

func TestCacheGridFindReadNoDivergenceThenToolSelection(t *testing.T) {
	clock := newStatsClock()
	provider := &statsProvider{
		scripts: []statsScript{
			func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				return statsUsage(100, 3, 0), &agent.ToolRequests{Calls: []agent.ToolCall{{CallID: "c1", Name: "find", Arguments: `{"path":".","pattern":"*.txt"}`}}}
			},
			func(ctx context.Context, _ agent.Prompt, _ io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				return statsUsage(300, 4, 100), &agent.ToolRequests{Calls: []agent.ToolCall{{CallID: "c2", Name: "read", Arguments: `{"path":"docs/fictif.txt"}`}}}
			},
			func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				_, err := io.WriteString(out, "La réponse finale.")
				return statsUsage(600, 80, 200), err
			},
			func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				_, err := io.WriteString(out, "Suite.")
				return statsUsage(700, 20, 300), err
			},
		},
		meta: func(ctx context.Context, prompt agent.Prompt) {
			request := responses.NewRequest("test", prompt)
			request.Reasoning = responses.Reasoning(prompt.Reasoning)
			store := false
			request.Store = &store
			body, _ := json.Marshal(request)
			cachemeta.Responses(ctx, body)
		},
	}
	m, _ := newStatsTUI(t, clock, provider, statsFindReadTools(clock), "find,read")
	finishModelTurn(t, m, "Explore")
	requests := len(provider.requests)
	submitModelTest(m, "/stats")
	for _, want := range []string{"Chain 1", "Requests: 3", "#1", "#2", "#3", "Provider cache counters"} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent après find/read :\n%s", want, m.inspection)
		}
	}
	if strings.Contains(m.inspection, "Divergences") || strings.Contains(m.inspection, "#2!") || strings.Contains(m.inspection, "#3!") {
		t.Fatalf("divergence sur un préfixe stable :\n%s", m.inspection)
	}
	for _, forbidden := range []string{"Explore", "docs/fictif.txt", "*.txt", "extrait synthétique"} {
		if strings.Contains(m.inspection, forbidden) {
			t.Fatalf("contenu dans la grille : %q\n%s", forbidden, m.inspection)
		}
	}
	if len(provider.requests) != requests {
		t.Fatal("/stats a émis une requête")
	}
	key(m, tea.KeyEsc)

	submitModelTest(m, "/tools disable find")
	finishModelTurn(t, m, "Suite")
	submitModelTest(m, "/stats")
	for _, want := range []string{"Requests: 4", "#4!", "Divergences", "full prefix invalidation", "Tools"} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent après changement d'outils :\n%s", want, m.inspection)
		}
	}
	for _, forbidden := range []string{"Suite", "docs/fictif.txt"} {
		if strings.Contains(m.inspection, forbidden) {
			t.Fatalf("contenu dans la grille : %q", forbidden)
		}
	}
	if len(provider.requests) != 4 {
		t.Fatalf("requêtes : %d", len(provider.requests))
	}
}

func TestCacheGridReasoningCompactionAndClear(t *testing.T) {
	clock := newStatsClock()
	provider := &statsProvider{
		reasoningEfforts: []agent.ReasoningEffort{agent.ReasoningLow, agent.ReasoningHigh},
		scripts: []statsScript{
			func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				_, err := io.WriteString(out, "Réponse initiale.")
				return statsUsage(20, 2, 0), err
			},
			func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				_, err := io.WriteString(out, "Résumé.")
				return statsUsage(10, 1, 0), err
			},
			func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
				agent.InferenceDispatched(ctx)
				_, err := io.WriteString(out, "Après résumé.")
				return statsUsage(30, 3, 0), err
			},
		},
		meta: func(ctx context.Context, prompt agent.Prompt) {
			request := responses.NewRequest("test", prompt)
			request.Reasoning = responses.Reasoning(prompt.Reasoning)
			store := false
			request.Store = &store
			body, _ := json.Marshal(request)
			cachemeta.Responses(ctx, body)
		},
	}
	m, _ := newStatsTUI(t, clock, provider, nil, "")
	key(m, tea.KeyShiftTab) // low
	key(m, tea.KeyShiftTab) // high
	finishModelTurn(t, m, "Question longue")
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	submitModelTest(m, "/stats")
	for _, want := range []string{"Chain 1", "Requests: 2", "Chain 2", "Restart: compaction", "No request yet in this chain."} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent après compactage :\n%s", want, m.inspection)
		}
	}
	if strings.Contains(m.inspection, "Divergences") {
		t.Fatalf("le compactage a créé une fausse divergence :\n%s", m.inspection)
	}
	key(m, tea.KeyEsc)

	finishModelTurn(t, m, "Suite")
	submitModelTest(m, "/stats")
	if !strings.Contains(m.inspection, "Chain 2") || !strings.Contains(m.inspection, "Requests: 1") {
		t.Fatalf("chaîne après compactage absente :\n%s", m.inspection)
	}
	key(m, tea.KeyEsc)

	submitModelTest(m, "/clear")
	submitModelTest(m, "/stats")
	for _, want := range []string{"Chain 1", "Chain 2", "Chain 3", "Restart: /clear", "Prefix and cache"} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent après /clear :\n%s", want, m.inspection)
		}
	}
	if strings.Contains(m.inspection, "Réponse initiale") || strings.Contains(m.inspection, "Après résumé") {
		t.Fatalf("contenu dans la grille :\n%s", m.inspection)
	}
}

func TestCacheGridCapturedByOllamaAdapter(t *testing.T) {
	tr := &localTransport{streams: []string{measuredAnswer(100)}}
	m := newTUI(t.Context(), readAgent(t, "ollama", tr), SessionInfo{Provider: "ollama", Model: "test"}, false)
	m.resize(100, 25)
	finishModelTurn(t, m, "Question privée")
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Prefix and cache (encoded JSON on the wire)",
		"Chain 1 · Ollama / test · Route: responses · Requests: 1",
		"Segment", "#1", "Instructions", "Message 0",
		"Provider cache counters (per inference)",
		"Input", "Cache read", "Cache write", "Cache rate",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent du /stats réel :\n%s", want, m.inspection)
		}
	}
	if strings.Contains(m.inspection, "Question privée") || strings.Contains(m.inspection, "La réponse finale.") {
		t.Fatalf("contenu dans la grille réelle :\n%s", m.inspection)
	}
	if len(tr.requests) != 1 {
		t.Fatalf("/stats ou le tour a émis %d requêtes", len(tr.requests))
	}
}
