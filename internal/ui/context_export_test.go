package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/necsus/maki/internal/agent"
)

type contextExportProvider struct {
	chats int
}

func (p *contextExportProvider) CheckModel(context.Context, string) (agent.ModelCapabilities, error) {
	return agent.ModelCapabilities{Tools: agent.ToolsSupported}, nil
}

func (p *contextExportProvider) Chat(context.Context, string, agent.Prompt, io.Writer) (agent.Usage, error) {
	p.chats++
	return agent.Usage{}, errors.New("unexpected provider request")
}

func intPointer(v int) *int { return &v }

func contextExportToolSelection(t *testing.T) *agent.ToolSelection {
	t.Helper()
	tools := []agent.Tool{{
		ToolDefinition: agent.ToolDefinition{
			Name:        "lire",
			Description: "Lire un fichier\navec détail.",
			Parameters: map[string]agent.ToolParameter{
				"path":  {Type: "string", Description: "Chemin du fichier"},
				"start": {Type: "integer", Description: "Ligne de départ"},
				"limit": {
					Type: "integer", DefaultInt: intPointer(0), Minimum: intPointer(0),
					Maximum: intPointer(200), Description: "Nombre maximal de lignes",
				},
			},
		},
		Run: func(context.Context, map[string]any, agent.ToolAuthorize) (string, error) {
			return "", nil
		},
	}}
	option := "lire"
	selection, err := agent.SelectTools(tools, &option)
	if err != nil {
		t.Fatal(err)
	}
	return selection
}

func contextExportTUI(t *testing.T, dir string, now time.Time, color bool) (*tui, *contextExportProvider) {
	t.Helper()
	provider := &contextExportProvider{}
	a, err := agent.New(t.Context(), provider, "test")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test", Tools: contextExportToolSelection(t)}, color)
	m.resize(80, 24)
	m.downloadDir = func() (string, error) { return dir, nil }
	m.now = func() time.Time { return now }
	return m, provider
}

func readExportedJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		t.Fatalf("fichier exporté non UTF-8 ou JSON invalide : %q", data)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	return root
}

func exportField(t *testing.T, object map[string]any, name string) any {
	t.Helper()
	value, ok := object[name]
	if !ok {
		t.Fatalf("champ %q absent de %v", name, object)
	}
	return value
}

func TestContextExportWritesStructuredJSON(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	dir := t.TempDir()
	m, provider := contextExportTUI(t, dir, fixed, false)

	const (
		userText  = "  Question 界\nseconde ligne  "
		assistant = "Réponse finale\navec tab\tet 界"
	)
	longResult := "ligne 界\t" + strings.Repeat("abcdefghij", 30) + "\nfin\x1b[2J"
	m.conversation.Files = agent.InstructionFiles{
		Global: agent.InstructionFile{Text: "GLOBAL\nligne conservée", Status: "active"},
		Local:  agent.InstructionFile{Text: "PROJET 界", Status: "active"},
	}
	m.conversation.Messages = []agent.Message{
		{Role: "user", Content: userText},
		{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{
			{
				Call:   agent.ToolCall{Name: "lire", CallID: "call_1", Arguments: `{"path":"a  b界.txt","start":1}`},
				Output: longResult,
			},
			{
				Call:   agent.ToolCall{Name: "lire", CallID: "call_2", Arguments: `{"path":"second.txt","start":2}`},
				Output: "second résultat\nmultiligne",
			},
		}}},
		{Role: "assistant", Content: assistant},
	}
	input, output, cached := 1200, 34, 1000
	m.conversation.Usage = agent.Usage{Input: &input, Output: &output, Cached: &cached}
	m.conversation.Estimate = &agent.Estimate{Occupied: &input, Window: &input}
	beforePrompt := m.conversation.NextPrompt(m.session.offeredTools().Definitions(m.agent))
	beforeUsage := m.conversation.Usage
	beforeStats, beforeSession, beforeCost, beforeCache := m.stats, m.usage, m.cost, m.cache
	beforeFooter := m.footer()
	var copied string
	m.copyText = func(context.Context, string) error {
		copied = "clipboard modifié"
		return nil
	}

	submitModelTest(m, "/context")
	beforeInspection := m.inspection
	beforeContext := slices.Clone(m.inspectedContext)
	beforeViewport := m.viewport.View()
	cmd := key(m, tea.KeyCtrlS)
	if cmd == nil {
		t.Fatal("l’export n’a pas confirmé son résultat")
	}

	path := filepath.Join(dir, "maki-context-20260102-030405.json")
	root := readExportedJSON(t, path)
	if root["format"] != "maki-context" || root["version"] != float64(1) {
		t.Fatalf("en-tête inattendu : %v", root)
	}
	if root["instructions"] != agent.SystemInstructions {
		t.Fatalf("instruction de Maki différente : %q", root["instructions"])
	}
	agents := root["agents"].([]any)
	if len(agents) != 2 {
		t.Fatalf("sources AGENTS.md inattendues : %v", agents)
	}
	global, project := agents[0].(map[string]any), agents[1].(map[string]any)
	if global["scope"] != "global" || global["source"] != "~/.maki/AGENTS.md" || global["status"] != "active" ||
		global["content"] != "GLOBAL\nligne conservée" || project["scope"] != "project" ||
		project["source"] != "./AGENTS.md" || project["status"] != "active" || project["content"] != "PROJET 界" {
		t.Fatalf("consignes AGENTS.md incorrectes : %v", agents)
	}
	tools := root["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("outils exportés : %v", tools)
	}
	tool := tools[0].(map[string]any)
	if tool["name"] != "lire" || tool["description"] != "Lire un fichier\navec détail." {
		t.Fatalf("définition d’outil tronquée : %v", tool)
	}
	params := tool["parameters"].([]any)
	if len(params) != 3 {
		t.Fatalf("paramètres inattendus : %v", params)
	}
	for i, name := range []string{"limit", "path", "start"} {
		if params[i].(map[string]any)["name"] != name {
			t.Fatalf("ordre des paramètres non stable : %v", params)
		}
	}
	limit, pathParam, start := params[0].(map[string]any), params[1].(map[string]any), params[2].(map[string]any)
	if limit["required"] != false || limit["default"] != float64(0) || limit["minimum"] != float64(0) ||
		limit["maximum"] != float64(200) || limit["description"] != "Nombre maximal de lignes" {
		t.Fatalf("paramètre facultatif altéré : %v", limit)
	}
	if pathParam["type"] != "string" || pathParam["required"] != true || pathParam["description"] != "Chemin du fichier" {
		t.Fatalf("paramètre requis altéré : %v", pathParam)
	}
	if _, present := pathParam["default"]; present {
		t.Fatalf("valeur par défaut inventée : %v", pathParam)
	}
	if start["type"] != "integer" || start["required"] != true {
		t.Fatalf("second paramètre requis altéré : %v", start)
	}
	messages := root["messages"].([]any)
	if len(messages) != 3 {
		t.Fatalf("messages exportés : %v", messages)
	}
	first := messages[0].(map[string]any)
	if first["role"] != "user" || first["content"] != userText {
		t.Fatalf("message utilisateur altéré : %v", first)
	}
	batch := messages[1].(map[string]any)
	if _, hasRole := batch["role"]; hasRole {
		t.Fatalf("rôle inventé pour un lot d’outils : %v", batch)
	}
	calls := batch["tool_batch"].(map[string]any)["calls"].([]any)
	if len(calls) != 2 {
		t.Fatalf("lot d’outils fusionné : %v", calls)
	}
	call1, call2 := calls[0].(map[string]any), calls[1].(map[string]any)
	if call1["name"] != "lire" || call1["id"] != "call_1" || call1["result"] != longResult {
		t.Fatalf("premier appel altéré : %v", call1)
	}
	args := call1["arguments"].(map[string]any)
	if args["path"] != "a  b界.txt" || args["start"] != float64(1) {
		t.Fatalf("arguments du premier appel altérés : %v", args)
	}
	if call2["name"] != "lire" || call2["id"] != "call_2" || call2["result"] != "second résultat\nmultiligne" {
		t.Fatalf("second appel altéré : %v", call2)
	}
	last := messages[2].(map[string]any)
	if last["role"] != "assistant" || last["content"] != assistant {
		t.Fatalf("message assistant altéré : %v", last)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"SYSTEM", "Maki instructions:", "TOOLS", "│", `"usage"`, `"estimate"`, "Estimated"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("décoration ou mesure %q présente dans le JSON : %s", forbidden, raw)
		}
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("permissions du fichier exporté : %v, %v", info, err)
		}
	}
	footer := ansi.Strip(m.footer())
	if !strings.Contains(footer, "Exported") || !strings.Contains(footer, filepath.Base(path)) {
		t.Fatalf("confirmation absente : %q", footer)
	}
	if copied != "" || provider.chats != 0 || m.inspection != beforeInspection || !reflect.DeepEqual(m.inspectedContext, beforeContext) ||
		m.viewport.View() != beforeViewport || !reflect.DeepEqual(m.conversation.Usage, beforeUsage) ||
		!reflect.DeepEqual(m.stats, beforeStats) || !reflect.DeepEqual(m.usage, beforeSession) ||
		!reflect.DeepEqual(m.cost, beforeCost) || !reflect.DeepEqual(m.cache, beforeCache) ||
		!reflect.DeepEqual(m.conversation.NextPrompt(m.session.offeredTools().Definitions(m.agent)), beforePrompt) {
		t.Fatalf("l’export a modifié l’état ou déclenché un effet : chats=%d, copie=%q", provider.chats, copied)
	}
	m.Update(statusNoticeExpired{now: fixed.Add(statusNoticeDuration + time.Second)})
	if m.footer() != beforeFooter {
		t.Fatalf("pied de page non rétabli : %q", m.footer())
	}
}

func TestContextExportAbsentStatesAndNarrowDisplay(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	dir := t.TempDir()
	m, _ := contextExportTUI(t, dir, fixed, false)
	m.session.Tools = nil
	m.agent = nil
	m.conversation = &agent.Conversation{Files: agent.InstructionFiles{
		Global: agent.InstructionFile{Status: "not found"},
		Local:  agent.InstructionFile{Status: "excluded by .agentignore"},
	}}
	submitModelTest(m, "/context")
	key(m, tea.KeyCtrlS)
	root := readExportedJSON(t, filepath.Join(dir, "maki-context-20260102-030405.json"))
	if tools, ok := root["tools"]; !ok || tools != nil {
		t.Fatalf("outils non proposés attendus à null : %v", root)
	}
	agents := root["agents"].([]any)
	global, project := agents[0].(map[string]any), agents[1].(map[string]any)
	if global["status"] != "not found" || global["content"] != nil || project["status"] != "excluded by .agentignore" || project["content"] != nil {
		t.Fatalf("consignes absentes mal distinguées : %v", agents)
	}
	messages := root["messages"].([]any)
	if messages == nil || len(messages) != 0 {
		t.Fatalf("messages vides attendus en tableau : %v", root["messages"])
	}
	raw, err := os.ReadFile(filepath.Join(dir, "maki-context-20260102-030405.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"tools": null`) || !strings.Contains(string(raw), `"messages": []`) {
		t.Fatalf("absence non sérialisée explicitement : %s", raw)
	}

	m.conversation.Files.Global = agent.InstructionFile{Text: "global", Status: "active"}
	m.conversation.Messages = []agent.Message{{Role: "user", Content: "secret utilisateur"}}
	m.now = func() time.Time { return fixed.Add(time.Second) }
	m.resize(24, 10)
	key(m, tea.KeyCtrlS)
	if lipgloss.Width(m.View()) != 24 || lipgloss.Height(m.View()) != 10 {
		t.Fatalf("confirmation non contenue en largeur étroite : %q", m.View())
	}
	footer := ansi.Strip(m.footer())
	if !strings.Contains(footer, "Exported") || !strings.Contains(footer, ".json") || ansi.StringWidth(footer) > 24 {
		t.Fatalf("confirmation illisible en largeur étroite : %q", footer)
	}
	if _, err := os.Stat(filepath.Join(dir, "maki-context-20260102-030406.json")); err != nil {
		t.Fatal(err)
	}
}

func TestContextExportNeverOverwritesAndFailureKeepsState(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	dir := t.TempDir()
	m, provider := contextExportTUI(t, dir, fixed, false)
	m.conversation.Messages = []agent.Message{{Role: "user", Content: "SECRET_DU_CONTEXTE_104"}}
	submitModelTest(m, "/context")
	occupied := filepath.Join(dir, "maki-context-20260102-030405.json")
	if err := os.WriteFile(occupied, []byte("existant"), 0o600); err != nil {
		t.Fatal(err)
	}

	key(m, tea.KeyCtrlS)
	second := filepath.Join(dir, "maki-context-20260102-030405-2.json")
	if data, err := os.ReadFile(occupied); err != nil || string(data) != "existant" {
		t.Fatalf("fichier existant écrasé : %q, %v", data, err)
	}
	firstExported, err := os.ReadFile(second)
	if err != nil || !json.Valid(firstExported) {
		t.Fatalf("second fichier absent ou invalide : %v", err)
	}
	beforeConversation := m.conversation
	key(m, tea.KeyCtrlS)
	third := filepath.Join(dir, "maki-context-20260102-030405-3.json")
	if _, err := os.Stat(third); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(second); err != nil || !reflect.DeepEqual(after, firstExported) {
		t.Fatal("l’export répété a modifié le fichier précédent")
	}
	if m.conversation != beforeConversation || provider.chats != 0 {
		t.Fatal("l’export répété a modifié la conversation ou contacté le fournisseur")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 3 {
		t.Fatalf("fichiers inattendus dans le dossier : %v, %v", entries, err)
	}

	missing := filepath.Join(t.TempDir(), "absent")
	m.downloadDir = func() (string, error) { return missing, nil }
	key(m, tea.KeyCtrlS)
	footer := ansi.Strip(m.footer())
	if !strings.Contains(footer, "Export failed") || strings.Contains(footer, "Exported") {
		t.Fatalf("échec non signalé clairement : %q", footer)
	}
	if strings.Contains(m.statusNotice, "SECRET_DU_CONTEXTE_104") || strings.Contains(footer, "SECRET_DU_CONTEXTE_104") {
		t.Fatalf("contenu du contexte recopié dans l’erreur : %q", m.statusNotice)
	}
	if m.conversation != beforeConversation {
		t.Fatal("un échec d’export a modifié le contexte")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("repli silencieux ou fichier créé hors du dossier : %v", err)
	}

	partial := filepath.Join(t.TempDir(), "partiel.json")
	file, err := os.OpenFile(partial, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writeExportFile(file, partial, []byte("données")); err == nil {
		t.Fatal("écriture sur fichier fermé acceptée")
	}
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatalf("fichier partiel laissé après échec : %v", err)
	}
}

func TestContextExportKeyScopeAndEscape(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	dir := t.TempDir()
	m, _ := contextExportTUI(t, dir, fixed, false)
	m.conversation.Messages = []agent.Message{{Role: "user", Content: "Question"}}
	countFiles := func() int {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	expectNoExport := func(name string) {
		t.Helper()
		before := countFiles()
		key(m, tea.KeyCtrlS)
		if countFiles() != before {
			t.Fatalf("Ctrl+S a exporté hors du cas attendu : %s", name)
		}
	}

	expectNoExport("conversation")
	for _, command := range []string{"/stats", "/cost", "/tools", "/permissions"} {
		submitModelTest(m, command)
		expectNoExport(command)
		key(m, tea.KeyEsc)
	}
	submitModelTest(m, "/context")
	key(m, tea.KeyEsc)
	if m.inspection != "" {
		t.Fatal("Échap n’a pas fermé /context")
	}
	expectNoExport("après Échap")

	submitModelTest(m, "/context")
	m.compactConsent = consentAutoCompact
	expectNoExport("consentement")
	key(m, tea.KeyEsc)
	if m.compactConsent != noCompactConsent || m.inspection == "" {
		t.Fatal("Échap n’a pas seulement fermé le consentement")
	}

	m.harnessUI = &harnessPanel{step: harnessSelect}
	expectNoExport("panneau modal")
	key(m, tea.KeyEsc)

	m.harness = harnessAntigravity
	expectNoExport("Antigravity")
	m.harness = harnessMaki

	before := countFiles()
	key(m, tea.KeyCtrlS)
	if countFiles() != before+1 {
		t.Fatal("Ctrl+S n’a pas exporté depuis /context")
	}
	key(m, tea.KeyEsc)
	if m.inspection != "" || len(m.inspectedContext) != 0 {
		t.Fatal("Échap n’a pas refermé /context après export")
	}
}

func TestContextExportDownloadDirResolution(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "Téléchargements")
	dir, err := linuxDownloadDir(func(name string) string {
		if name == "XDG_DOWNLOAD_DIR" {
			return abs
		}
		return ""
	}, func() (string, error) { return "", errors.New("ne doit pas être lu") })
	if err != nil || dir != abs {
		t.Fatalf("XDG_DOWNLOAD_DIR ignoré : %q, %v", dir, err)
	}
	home := t.TempDir()
	dir, err = linuxDownloadDir(func(string) string { return "" }, func() (string, error) { return home, nil })
	if err != nil || dir != filepath.Join(home, "Downloads") {
		t.Fatalf("repli ~/Downloads incorrect : %q, %v", dir, err)
	}
	if _, err := linuxDownloadDir(func(string) string { return "relatif" }, func() (string, error) { return home, nil }); err == nil {
		t.Fatal("chemin relatif accepté pour XDG_DOWNLOAD_DIR")
	}
	if _, err := linuxDownloadDir(func(string) string { return "" }, func() (string, error) { return "", errors.New("indisponible") }); err == nil {
		t.Fatal("absence de dossier personnel ignorée")
	}
}
