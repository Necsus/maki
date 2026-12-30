package ui

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

// cacheHistoryLimit borne l'historique en mémoire : seules les dernières
// requêtes encodées restent disponibles pour la grille de /stats.
const cacheHistoryLimit = 32

type cacheSegment struct {
	kind        agent.SegmentKind
	position    int
	bytes       int
	fingerprint [32]byte
}

type cacheRowKey struct {
	kind     agent.SegmentKind
	position int
}

type cacheDivergence struct {
	full  bool // invalidation totale du préfixe, sinon fin de chaîne
	first cacheRowKey
	rows  []cacheRowKey
}

type cacheColumn struct {
	provider, model, route string
	chainPosition          int
	segments               []cacheSegment
	usage                  agent.Usage
	divergence             *cacheDivergence
}

type cacheChain struct {
	index                  int
	restart                string
	provider, model, route string
	hasBaseline            bool
	columns                []cacheColumn
}

type cacheHistory struct {
	chains []cacheChain
}

func (h *cacheHistory) record(provider, model string, encoded agent.EncodedRequest, usage agent.Usage) {
	segments := make([]cacheSegment, len(encoded.Segments))
	for i, segment := range encoded.Segments {
		segments[i] = cacheSegment{
			kind:        segment.Kind,
			position:    segment.Position,
			bytes:       segment.Bytes,
			fingerprint: segment.Fingerprint,
		}
	}
	column := cacheColumn{provider: provider, model: model, route: encoded.Route, segments: segments, usage: usage}
	if len(h.chains) == 0 {
		h.chains = append(h.chains, cacheChain{index: 1})
	}
	chain := &h.chains[len(h.chains)-1]
	var reasons []string
	if chain.hasBaseline {
		if chain.provider != provider {
			reasons = append(reasons, "provider changed")
		}
		if chain.model != model {
			reasons = append(reasons, "model changed")
		}
		if chain.route != encoded.Route {
			reasons = append(reasons, "protocol route changed")
		}
	}
	if len(reasons) != 0 {
		if len(chain.columns) == 0 && chain.restart != "" {
			chain.restart = appendCacheReason(chain.restart, reasons...)
		} else {
			h.newChain(reasons...)
			chain = &h.chains[len(h.chains)-1]
		}
	}
	chain.provider, chain.model, chain.route, chain.hasBaseline = provider, model, encoded.Route, true
	column.chainPosition = 1
	if n := len(chain.columns); n > 0 {
		column.chainPosition = chain.columns[n-1].chainPosition + 1
		column.divergence = compareCacheColumns(chain.columns[n-1], column)
	}
	chain.columns = append(chain.columns, column)
	h.prune()
}

// restart ouvre une nouvelle chaîne sans fausse divergence. Un événement
// survenu avant la première requête de la chaîne courante s'y accumule.
func (h *cacheHistory) restart(reason string) {
	if len(h.chains) == 0 {
		return
	}
	last := &h.chains[len(h.chains)-1]
	if len(last.columns) == 0 {
		last.restart = appendCacheReason(last.restart, reason)
		return
	}
	h.newChain(reason)
}

func (h *cacheHistory) newChain(reasons ...string) {
	previous := h.chains[len(h.chains)-1]
	chain := cacheChain{index: previous.index + 1, restart: strings.Join(reasons, " · "), hasBaseline: previous.hasBaseline}
	if previous.hasBaseline {
		chain.provider, chain.model, chain.route = previous.provider, previous.model, previous.route
	}
	h.chains = append(h.chains, chain)
}

func appendCacheReason(existing string, additions ...string) string {
	parts := []string{}
	if existing != "" {
		parts = strings.Split(existing, " · ")
	}
	for _, addition := range additions {
		if addition != "" && !slices.Contains(parts, addition) {
			parts = append(parts, addition)
		}
	}
	return strings.Join(parts, " · ")
}

func (h *cacheHistory) prune() {
	total := 0
	for _, chain := range h.chains {
		total += len(chain.columns)
	}
	for total > cacheHistoryLimit {
		removed := false
		for i := range h.chains {
			if len(h.chains[i].columns) == 0 {
				continue
			}
			h.chains[i].columns = h.chains[i].columns[1:]
			total--
			if len(h.chains[i].columns) == 0 && i < len(h.chains)-1 {
				h.chains = append(h.chains[:i], h.chains[i+1:]...)
			}
			removed = true
			break
		}
		if !removed {
			return
		}
	}
	for i := range h.chains {
		h.chains[i].index = i + 1
	}
}

func (h cacheHistory) hasData() bool {
	for _, chain := range h.chains {
		if len(chain.columns) != 0 || chain.restart != "" {
			return true
		}
	}
	return false
}

func compareCacheColumns(previous, current cacheColumn) *cacheDivergence {
	prev := make(map[cacheRowKey]cacheSegment, len(previous.segments))
	cur := make(map[cacheRowKey]cacheSegment, len(current.segments))
	union := make(map[cacheRowKey]bool, len(previous.segments)+len(current.segments))
	add := func(column []cacheSegment, target map[cacheRowKey]cacheSegment) {
		for _, segment := range column {
			key := cacheRowKey{kind: segment.kind, position: segment.position}
			target[key] = segment
			union[key] = true
		}
	}
	add(previous.segments, prev)
	add(current.segments, cur)
	keys := make([]cacheRowKey, 0, len(union))
	lastMessage := -1
	for key := range union {
		keys = append(keys, key)
		if key.kind == agent.SegmentMessage && key.position > lastMessage {
			lastMessage = key.position
		}
	}
	slices.SortFunc(keys, compareCacheRows)
	previousLast := -1
	for _, segment := range previous.segments {
		if segment.kind == agent.SegmentMessage && segment.position > previousLast {
			previousLast = segment.position
		}
	}
	var divergent []cacheRowKey
	for _, key := range keys {
		p, pok := prev[key]
		c, cok := cur[key]
		switch {
		case !pok && cok:
			// Une ligne ajoutée en fin de messages est neutre.
			if key.kind == agent.SegmentMessage && key.position > previousLast {
				continue
			}
			divergent = append(divergent, key)
		case pok && !cok:
			divergent = append(divergent, key)
		case pok && cok && p.fingerprint != c.fingerprint:
			divergent = append(divergent, key)
		}
	}
	if len(divergent) == 0 {
		return nil
	}
	full := false
	for _, key := range divergent {
		if key.kind != agent.SegmentMessage || key.position != lastMessage {
			full = true
			break
		}
	}
	return &cacheDivergence{full: full, first: divergent[0], rows: divergent}
}

func compareCacheRows(a, b cacheRowKey) int {
	if rankA, rankB := cacheRowRank(a.kind), cacheRowRank(b.kind); rankA != rankB {
		if rankA < rankB {
			return -1
		}
		return 1
	}
	return a.position - b.position
}

func cacheRowRank(kind agent.SegmentKind) int {
	switch kind {
	case agent.SegmentParameters:
		return 0
	case agent.SegmentInstructions:
		return 1
	case agent.SegmentTools:
		return 2
	default:
		return 3
	}
}

func cacheRowLabel(key cacheRowKey) string {
	switch key.kind {
	case agent.SegmentParameters:
		return "Parameters"
	case agent.SegmentInstructions:
		return "Instructions"
	case agent.SegmentTools:
		return "Tools"
	default:
		return fmt.Sprintf("Message %d", key.position)
	}
}

func shortFingerprint(fingerprint [32]byte) string {
	return hex.EncodeToString(fingerprint[:])[:4]
}

func chainColumnRows(columns []cacheColumn) []cacheRowKey {
	seen := make(map[cacheRowKey]bool)
	for _, column := range columns {
		for _, segment := range column.segments {
			seen[cacheRowKey{kind: segment.kind, position: segment.position}] = true
		}
	}
	rows := make([]cacheRowKey, 0, len(seen))
	for key := range seen {
		rows = append(rows, key)
	}
	slices.SortFunc(rows, compareCacheRows)
	return rows
}

func chainRowIndex(chain cacheChain, key cacheRowKey) int {
	for i, row := range chainColumnRows(chain.columns) {
		if row == key {
			return i + 1
		}
	}
	return 0
}

func columnSegments(column cacheColumn) map[cacheRowKey]cacheSegment {
	segments := make(map[cacheRowKey]cacheSegment, len(column.segments))
	for _, segment := range column.segments {
		segments[cacheRowKey{kind: segment.kind, position: segment.position}] = segment
	}
	return segments
}

func (d *cacheDivergence) rowMarked(key cacheRowKey) bool {
	if d == nil {
		return false
	}
	return slices.Contains(d.rows, key)
}

type cacheTableLayout struct {
	columns       []int
	rows          []cacheRowKey
	header        []string
	gridCells     [][]string
	gridLabel     int
	gridWidths    []int
	counterCells  [][]string
	counterLabel  int
	counterWidths []int
}

func cacheLabels() []string {
	return []string{"Input", "Cache read", "Cache write", "Cache rate"}
}

func chooseCacheLayout(chain cacheChain, width int) cacheTableLayout {
	rows := chainColumnRows(chain.columns)
	if len(chain.columns) == 0 {
		return cacheTableLayout{}
	}
	available := 0
	if width > 0 {
		available = max(1, width-len("  "))
	}
	if available == 0 {
		return buildCacheLayout(chain, rows, 0, false)
	}
	for _, compact := range []bool{false, true} {
		for start := 0; start < len(chain.columns); start++ {
			layout := buildCacheLayout(chain, rows, start, compact)
			if layout.width() <= available {
				return layout
			}
		}
	}
	return buildCacheLayout(chain, rows, len(chain.columns)-1, true)
}

func buildCacheLayout(chain cacheChain, rows []cacheRowKey, start int, compact bool) cacheTableLayout {
	count := len(chain.columns) - start
	layout := cacheTableLayout{
		rows:         rows,
		gridLabel:    len("Segment"),
		counterLabel: len("Counter"),
		gridCells:    make([][]string, len(rows)),
		counterCells: make([][]string, len(cacheLabels())),
	}
	for r := range layout.gridCells {
		layout.gridCells[r] = make([]string, 0, count)
	}
	for r := range layout.counterCells {
		layout.counterCells[r] = make([]string, 0, count)
	}
	for _, label := range cacheLabels() {
		layout.counterLabel = max(layout.counterLabel, ansi.StringWidth(label))
	}
	for _, row := range rows {
		layout.gridLabel = max(layout.gridLabel, ansi.StringWidth(cacheRowLabel(row)))
	}
	for i := start; i < len(chain.columns); i++ {
		column := chain.columns[i]
		header := fmt.Sprintf("#%d", column.chainPosition)
		if column.divergence != nil {
			header += "!"
		}
		layout.columns = append(layout.columns, i)
		layout.header = append(layout.header, header)
		segments := columnSegments(column)
		gridWidth := ansi.StringWidth(header)
		for r := range rows {
			key := rows[r]
			cell := "—"
			if segment, ok := segments[key]; ok {
				cell = shortFingerprint(segment.fingerprint)
				if !compact {
					cell += fmt.Sprintf(" %dB", segment.bytes)
				}
			}
			if column.divergence.rowMarked(key) {
				cell += "!"
			}
			layout.gridCells[r] = append(layout.gridCells[r], cell)
			gridWidth = max(gridWidth, ansi.StringWidth(cell))
		}
		layout.gridWidths = append(layout.gridWidths, gridWidth)
		counterWidth := ansi.StringWidth(header)
		for r, cell := range cacheCounterTexts(column) {
			layout.counterCells[r] = append(layout.counterCells[r], cell)
			counterWidth = max(counterWidth, ansi.StringWidth(cell))
		}
		layout.counterWidths = append(layout.counterWidths, counterWidth)
	}
	return layout
}

func (l cacheTableLayout) width() int {
	grid := l.gridLabel
	for _, width := range l.gridWidths {
		grid += 2 + width
	}
	counter := l.counterLabel
	for _, width := range l.counterWidths {
		counter += 2 + width
	}
	return max(grid, counter)
}

func cacheCounterTexts(column cacheColumn) []string {
	normalized := normalizeUsage(column.usage)
	return []string{
		count(normalized.input),
		count(normalized.cacheRead),
		count(normalized.cacheWrite),
		cacheRateText(normalized.cacheRate),
	}
}

func writeCacheDetail(b *strings.Builder, history cacheHistory, width int) {
	b.WriteString("\nPrefix and cache (encoded JSON on the wire)\n")
	if !history.hasData() {
		b.WriteString("No encoded requests recorded yet.\n")
		return
	}
	for _, chain := range history.chains {
		writeCacheChain(b, chain, width)
	}
}

func writeCacheChain(b *strings.Builder, chain cacheChain, width int) {
	b.WriteString("\n")
	if chain.route != "" {
		provider := SessionInfo{Provider: chain.provider}.providerLabel()
		fmt.Fprintf(b, "Chain %d · %s / %s · Route: %s · Requests: %d\n",
			chain.index, provider, statusText(chain.model), statusText(chain.route), len(chain.columns))
	} else {
		fmt.Fprintf(b, "Chain %d · Requests: %d\n", chain.index, len(chain.columns))
	}
	if chain.restart != "" {
		fmt.Fprintf(b, "  Restart: %s\n", chain.restart)
	}
	if len(chain.columns) == 0 {
		b.WriteString("  No request yet in this chain.\n")
		return
	}
	layout := chooseCacheLayout(chain, width)
	b.WriteString("  Columns are sent requests; rows are encoded prefix segments.\n")
	b.WriteString("  Cells: first 4 hex characters of the SHA-256 fingerprint and encoded JSON bytes on the wire.\n")
	writeCacheGrid(b, layout)
	writeCacheCounters(b, layout)
	writeCacheDivergences(b, chain)
}

func writeCacheGrid(b *strings.Builder, layout cacheTableLayout) {
	b.WriteString("  " + padRight("Segment", layout.gridLabel))
	for i, header := range layout.header {
		b.WriteString("  " + padRight(header, layout.gridWidths[i]))
	}
	b.WriteByte('\n')
	for r, row := range layout.rows {
		b.WriteString("  " + padRight(cacheRowLabel(row), layout.gridLabel))
		for i, cell := range layout.gridCells[r] {
			b.WriteString("  " + padRight(cell, layout.gridWidths[i]))
		}
		b.WriteByte('\n')
	}
}

func writeCacheCounters(b *strings.Builder, layout cacheTableLayout) {
	b.WriteString("  Provider cache counters (per inference)\n")
	b.WriteString("  " + padRight("Counter", layout.counterLabel))
	for i, header := range layout.header {
		b.WriteString("  " + padRight(header, layout.counterWidths[i]))
	}
	b.WriteByte('\n')
	for r, label := range cacheLabels() {
		b.WriteString("  " + padRight(label, layout.counterLabel))
		for i, cell := range layout.counterCells[r] {
			b.WriteString("  " + padRight(cell, layout.counterWidths[i]))
		}
		b.WriteByte('\n')
	}
}

func writeCacheDivergences(b *strings.Builder, chain cacheChain) {
	var lines []string
	for _, column := range chain.columns {
		if column.divergence == nil {
			continue
		}
		severity := "full prefix invalidation"
		if !column.divergence.full {
			severity = "end-of-chain invalidation"
		}
		rowIndex := chainRowIndex(chain, column.divergence.first)
		lines = append(lines, fmt.Sprintf("  #%d (chain position %d): %s · first divergent row %d: %s",
			column.chainPosition, column.chainPosition, severity, rowIndex, cacheRowLabel(column.divergence.first)))
	}
	if len(lines) == 0 {
		return
	}
	b.WriteString("  Divergences\n")
	for _, line := range lines {
		b.WriteString(line + "\n")
	}
}

func padRight(s string, width int) string {
	if current := ansi.StringWidth(s); current >= width {
		return s
	} else {
		return s + strings.Repeat(" ", width-current)
	}
}
