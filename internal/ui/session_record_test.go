package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	journal "github.com/necsus/maki/internal/session"
)

type recordingProvider struct {
	sessions []string
	prompts  []agent.Prompt
	chat     func(context.Context, agent.Prompt, io.Writer) (agent.Usage, error)
}

func (p *recordingProvider) CheckModel(context.Context, string) (agent.ModelCapabilities, error) {
	return agent.ModelCapabilities{Tools: agent.ToolsSupported}, nil
}

func (p *recordingProvider) Chat(ctx context.Context, _ string, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
	p.sessions = append(p.sessions, prompt.SessionID)
	p.prompts = append(p.prompts, prompt)
	if p.chat != nil {
		return p.chat(ctx, prompt, out)
	}
	if _, err := io.WriteString(out, "R"); err != nil {
		return agent.Usage{}, err
	}
	input, output := 100, 10
	return agent.Usage{Input: &input, Output: &output}, nil
}

type recordingEnv struct {
	home    string
	project string
	m       *tui
	p       *recordingProvider
}

func newRecordingEnv(t *testing.T, p *recordingProvider, session SessionInfo) *recordingEnv {
	t.Helper()
	home := t.TempDir()
	project := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(project)
	session.Record = true
	if session.Provider == "" {
		session.Provider = "ollama"
	}
	if session.Model == "" {
		session.Model = "first"
	}
	if session.Profile == "" {
		session.Profile = "default"
	}
	a, err := agent.New(t.Context(), p, session.Model)
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, session, false)
	t.Cleanup(m.closeRecording)
	return &recordingEnv{home: home, project: project, m: m, p: p}
}

func (e *recordingEnv) sessionsDir() string {
	return filepath.Join(e.home, ".maki", "sessions")
}

func (e *recordingEnv) store() *journal.Store {
	return journal.NewStore(e.sessionsDir())
}

func readJournalBytes(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func intValue(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func TestRecordedTurnsSessionClearAndInterruption(t *testing.T) {
	env := newRecordingEnv(t, &recordingProvider{}, SessionInfo{})
	m := env.m
	id := m.recording.ID()
	if !strings.Contains(transcript(m), "Session recording enabled") || !strings.Contains(transcript(m), id) {
		t.Fatalf("annonce de lancement absente : %q", transcript(m))
	}
	if _, err := os.Stat(filepath.Join(env.sessionsDir(), id+".jsonl")); err != nil {
		t.Fatal(err)
	}
	sidecar, err := os.ReadFile(filepath.Join(env.sessionsDir(), id+".project"))
	var binding struct {
		Project string `json:"project"`
	}
	if err != nil || json.Unmarshal(sidecar, &binding) != nil || binding.Project != env.project {
		t.Fatalf("rattachement local : %q, %v", sidecar, err)
	}
	raw := readJournalBytes(t, m.recording.Path())
	if strings.Contains(raw, env.project) || strings.Contains(raw, "x-opencode-session") {
		t.Fatalf("le journal contient un chemin local ou un identifiant de transport : %s", raw)
	}

	now := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	m.now = func() time.Time {
		now = now.Add(time.Second)
		return now
	}
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/session")
	for _, want := range []string{"Mode: recorded", "Session ID: " + id, "Last confirmed turn: 1", "Journal records: 1", "Status: recording", "plain text"} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("absence de %q dans /session : %s", want, m.inspection)
		}
	}
	key(m, tea.KeyEsc)

	store := env.store()
	got, err := store.Read(id)
	if err != nil || len(got.Records) != 1 || got.Records[0].Type != "turn" {
		t.Fatalf("journal après un tour : %+v, %v", got, err)
	}
	first, err := journal.DecodeTurn(got.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	if first.Context.Provider != "ollama" || first.Context.Model != "first" || first.Context.Profile != "default" ||
		len(first.Messages) != 2 || first.Messages[0].Content != "Q1" || first.Messages[1].Content != "R" ||
		first.Messages[0].Role != "user" || first.Messages[1].Role != "assistant" ||
		intValue(first.Usage.Input) != 100 || intValue(first.Usage.Output) != 10 ||
		first.HasToolData || first.HasSummary || len(first.Context.Tools) != 0 {
		t.Fatalf("premier tour enregistré : %+v", first)
	}
	if strings.Contains(raw, env.p.sessions[0]) {
		t.Fatal("identifiant de transport dans le journal")
	}

	m.session.Model = "second"
	finishModelTurn(t, m, "Q2")
	got, err = store.Read(id)
	if err != nil || len(got.Records) != 2 {
		t.Fatalf("journal après deux tours : %+v, %v", got, err)
	}
	second, err := journal.DecodeTurn(got.Records[1])
	if err != nil {
		t.Fatal(err)
	}
	if second.Context.Model != "second" || len(second.Messages) != 2 || second.Messages[0].Content != "Q2" {
		t.Fatalf("changement de modèle non enregistré : %+v", second)
	}
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Last confirmed turn: 2") || !strings.Contains(m.inspection, "Journal records: 2") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)

	// Un troisième tour interrompu ne laisse aucun fragment.
	env.p.chat = func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
		if _, err := io.WriteString(out, "fragment secret"); err != nil {
			return agent.Usage{}, err
		}
		<-ctx.Done()
		return agent.Usage{}, ctx.Err()
	}
	submitModelTest(m, "Q3")
	if m.turn == nil {
		t.Fatal("tour non démarré")
	}
	msg := nextTranscriptFragment(m)
	m.Update(msg)
	key(m, tea.KeyEsc)
	end := nextTranscriptFragment(m)
	m.Update(end)
	if m.turn != nil {
		t.Fatal("tour interrompu encore actif")
	}
	got, err = store.Read(id)
	if err != nil || len(got.Records) != 2 || strings.Contains(readJournalBytes(t, filepath.Join(env.sessionsDir(), id+".jsonl")), "fragment secret") {
		t.Fatalf("fragment interrompu enregistré : %+v, %v", got, err)
	}
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Last confirmed turn: 2") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)

	// /clear conserve l'ancienne session et démarre un nouvel identifiant.
	transportBefore := env.p.sessions[0]
	submitModelTest(m, "/clear")
	newID := m.recording.ID()
	if newID == id || len(m.conversation.Messages) != 0 {
		t.Fatalf("nouvel identifiant ou contexte non réinitialisé : %q, %d messages", newID, len(m.conversation.Messages))
	}
	page := strings.Join(strings.Fields(transcript(m)), " ")
	for _, want := range []string{"Context cleared", id, "remains on disk", newID} {
		if !strings.Contains(page, want) {
			t.Fatalf("%q absent de l'annonce : %q", want, page)
		}
	}
	if _, err := store.Read(id); err != nil {
		t.Fatalf("ancienne session disparue : %v", err)
	}
	oldWriter, err := store.OpenForAppend(id)
	if err != nil {
		t.Fatalf("verrou de l'ancienne session non libéré : %v", err)
	}
	_ = oldWriter.Close()
	fresh, err := store.Read(newID)
	if err != nil || len(fresh.Records) != 0 {
		t.Fatalf("nouveau journal non vide : %+v, %v", fresh, err)
	}
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Session ID: "+newID) || !strings.Contains(m.inspection, "No confirmed turn yet.") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)

	env.p.chat = nil
	finishModelTurn(t, m, "Q4")
	fields := env.p.sessions
	if len(fields) < 2 || fields[len(fields)-1] == transportBefore {
		t.Fatalf("identifiant de transport réutilisé après /clear : %v", fields)
	}
	newRaw := readJournalBytes(t, filepath.Join(env.sessionsDir(), newID+".jsonl"))
	if strings.Contains(newRaw, fields[len(fields)-1]) || strings.Contains(newRaw, transportBefore) {
		t.Fatal("identifiant de transport écrit dans le nouveau journal")
	}
	gotNew, err := store.Read(newID)
	if err != nil || len(gotNew.Records) != 1 {
		t.Fatalf("tour après /clear non enregistré : %+v, %v", gotNew, err)
	}
}

func TestRecordedCompactionAndRetainedContext(t *testing.T) {
	calls := 0
	p := &recordingProvider{}
	p.chat = func(_ context.Context, prompt agent.Prompt, out io.Writer) (agent.Usage, error) {
		if strings.Contains(prompt.Messages[len(prompt.Messages)-1].Content, "Summarize the preceding conversation") {
			if _, err := io.WriteString(out, "Résumé compact"); err != nil {
				return agent.Usage{}, err
			}
			input, output := 5, 2
			return agent.Usage{Input: &input, Output: &output}, nil
		}
		calls++
		if _, err := io.WriteString(out, "R"+string(rune('0'+calls))); err != nil {
			return agent.Usage{}, err
		}
		input, output := 20, 4
		return agent.Usage{Input: &input, Output: &output}, nil
	}
	env := newRecordingEnv(t, p, SessionInfo{})
	m := env.m
	id := m.recording.ID()
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/compact")
	key(m, tea.KeyCtrlY)
	finishCompact(t, m)

	store := env.store()
	got, err := store.Read(id)
	if err != nil || len(got.Records) != 2 {
		t.Fatalf("journal après compactage : %+v, %v", got, err)
	}
	compact, err := journal.DecodeCompact(got.Records[1])
	if err != nil {
		t.Fatal(err)
	}
	if compact.Replaced != 2 || !strings.Contains(compact.Summary, "Résumé compact") || !compact.HasSummary || compact.HasToolData {
		t.Fatalf("compactage enregistré : %+v", compact)
	}
	if compact.Context.Provider != "ollama" || compact.Context.Model != "first" {
		t.Fatalf("contexte du compactage : %+v", compact.Context)
	}
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Last confirmed turn: 1 (record 1)") || !strings.Contains(m.inspection, "Journal records: 2") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)

	finishModelTurn(t, m, "Q2")
	got, err = store.Read(id)
	if err != nil || len(got.Records) != 3 {
		t.Fatalf("journal après compactage et suite : %+v, %v", got, err)
	}
	after, err := journal.DecodeTurn(got.Records[2])
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Messages) != 2 || after.Messages[0].Content != "Q2" || !after.HasSummary {
		t.Fatalf("tour après compactage : %+v", after)
	}

	// Contexte retenu après une mutation déjà exécutée et réponse en échec.
	previous := m.conversation
	next := &agent.Conversation{
		Files: previous.Files,
		Messages: append(slices.Clone(previous.Messages),
			agent.Message{Role: "user", Content: "Écris le fichier"},
			agent.Message{Batch: &agent.ToolBatch{Exchanges: []agent.ToolExchange{{
				Call:   agent.ToolCall{CallID: "call_9", Name: "write", Arguments: `{"path":"x.txt"}`},
				Output: "File created.",
			}}}}),
		UsageBeforeTools: []agent.ToolUsage{{Name: "write", Calls: 1}},
	}
	tr := &turn{
		ctx:       context.Background(),
		cancel:    func() {},
		meta:      m.currentTurnMeta(),
		result:    next,
		err:       errors.New("provider failed"),
		tool:      &agent.ToolExecution{Name: "write", Mutation: &agent.MutationResult{Preview: "+ x"}},
		fragments: make(chan fragmentMsg),
	}
	m.exchanges = append(m.exchanges, &exchange{question: "Écris le fichier"})
	m.turn = tr
	m.finishTurn(tr, m.current())
	if m.conversation != next || m.turn != nil {
		t.Fatal("contexte retenu non adopté")
	}
	got, err = store.Read(id)
	if err != nil || len(got.Records) != 4 {
		t.Fatalf("journal après contexte retenu : %+v, %v", got, err)
	}
	if got.Records[3].Type != "retained" {
		t.Fatalf("type attendu retained : %s", got.Records[3].Type)
	}
	retained, err := journal.DecodeRetained(got.Records[3])
	if err != nil {
		t.Fatal(err)
	}
	if len(retained.Messages) != 2 || retained.Messages[0].Content != "Écris le fichier" ||
		retained.Messages[1].Batch == nil || len(retained.Messages[1].Batch.Exchanges) != 1 ||
		retained.Messages[1].Batch.Exchanges[0].Call.Name != "write" ||
		retained.Messages[1].Batch.Exchanges[0].Output != "File created." {
		t.Fatalf("contexte retenu : %+v", retained)
	}
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Last confirmed turn: 2 (record 3)") || !strings.Contains(m.inspection, "Journal records: 4") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
}

func TestRecordedWriteFailureDivergesWithoutLosingConfirmedState(t *testing.T) {
	env := newRecordingEnv(t, &recordingProvider{}, SessionInfo{})
	m := env.m
	id := m.recording.ID()
	finishModelTurn(t, m, "Q1")
	store := env.store()
	if err := m.recording.Close(); err != nil {
		t.Fatal(err)
	}
	finishModelTurn(t, m, "Q2")
	if !m.recording.Status().Diverged {
		t.Fatalf("divergence non signalée : %+v", m.recording.Status())
	}
	if len(m.conversation.Messages) != 4 {
		t.Fatal("le contexte mémoire doit rester adopté")
	}
	got, err := store.Read(id)
	if err != nil || len(got.Records) != 1 {
		t.Fatalf("dernier état confirmé altéré : %+v, %v", got, err)
	}
	if !strings.Contains(transcript(m), "Session not saved") {
		t.Fatalf("échec d'enregistrement non signalé : %q", transcript(m))
	}
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Status: diverged") || !strings.Contains(m.inspection, "Last confirmed turn: 1") {
		t.Fatal(m.inspection)
	}
}

func TestRecordedSessionExcludesReasoningAndTransportID(t *testing.T) {
	p := &recordingProvider{}
	p.chat = func(ctx context.Context, _ agent.Prompt, out io.Writer) (agent.Usage, error) {
		if err := agent.WriteReasoning(ctx, "PENSEE_RECORD_SECRETE"); err != nil {
			return agent.Usage{}, err
		}
		_, err := io.WriteString(out, "réponse visible")
		return agent.Usage{}, err
	}
	env := newRecordingEnv(t, p, SessionInfo{})
	m := env.m
	finishModelTurn(t, m, "Question visible")
	raw := readJournalBytes(t, m.recording.Path())
	for _, secret := range []string{"PENSEE_RECORD_SECRETE", env.p.sessions[0], env.project, "Authorization", "Bearer"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("%q ne doit pas figurer dans le journal : %s", secret, raw)
		}
	}
	if !strings.Contains(raw, "réponse visible") || !strings.Contains(raw, "Question visible") {
		t.Fatal("contenu du tour absent du journal")
	}
}

func TestEphemeralSessionWritesNothingAndClearAnnouncesNoDiskCopy(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(project)
	a := testAgent(t, func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "R")
		return err
	})
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test"}, false)
	finishModelTurn(t, m, "Q1")
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Mode: memory only") || !strings.Contains(m.inspection, "cannot be resumed from disk") {
		t.Fatal(m.inspection)
	}
	key(m, tea.KeyEsc)
	submitModelTest(m, "/clear")
	page := strings.Join(strings.Fields(transcript(m)), " ")
	if !strings.Contains(page, "Context cleared. Memory only: this conversation is not saved and cannot be resumed from disk.") {
		t.Fatalf("annonce /clear absente : %q", transcript(m))
	}
	if _, err := os.Stat(filepath.Join(home, ".maki", "sessions")); !os.IsNotExist(err) {
		t.Fatalf("répertoire sessions créé en mode éphémère : %v", err)
	}
}

func TestRecordRequiresFullScreenAndReportsUnavailableStorage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TERM", "dumb")
	err := Run(t.Context(), SessionInfo{Provider: "ollama", Model: "test", Profile: "default", Record: true}, false, ProviderActions{})
	if !errors.Is(err, ErrRecordRequiresFullScreen) {
		t.Fatalf("refus hors plein écran attendu : %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".maki", "sessions")); !os.IsNotExist(err) {
		t.Fatalf("répertoire créé malgré le refus : %v", err)
	}

	// Un chemin de sessions occupé par un fichier rend l'enregistrement indisponible.
	if err := os.MkdirAll(filepath.Join(home, ".maki"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".maki", "sessions"), []byte("occupé"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	a := testAgent(t, func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "R")
		return err
	})
	m := newTUI(t.Context(), a, SessionInfo{Provider: "ollama", Model: "test", Record: true}, false)
	if m.recording != nil || m.recordingErr == nil || !strings.Contains(transcript(m), "Session recording unavailable") {
		t.Fatalf("échec de démarrage non signalé : %q, %v", transcript(m), m.recordingErr)
	}
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "Mode: recording unavailable") || !strings.Contains(m.inspection, "Nothing in this conversation is saved to disk") {
		t.Fatal(m.inspection)
	}
}

func TestSessionAndClearNotRecordedUnderAntigravity(t *testing.T) {
	env := newRecordingEnv(t, &recordingProvider{}, SessionInfo{})
	m := env.m
	id := m.recording.ID()
	finishModelTurn(t, m, "Q1")
	m.harness = harnessAntigravity
	submitModelTest(m, "/session")
	if !strings.Contains(m.inspection, "belongs to Maki") || strings.Contains(m.inspection, "Session ID:") {
		t.Fatal(m.inspection)
	}
	if m.recording == nil || m.recording.ID() != id {
		t.Fatal("la session Maki a changé sous Antigravity")
	}
	got, err := env.store().Read(id)
	if err != nil || len(got.Records) != 1 {
		t.Fatalf("journal modifié sous Antigravity : %+v, %v", got, err)
	}
}

func TestRecordedJournalIndependentOfProjectFolder(t *testing.T) {
	env := newRecordingEnv(t, &recordingProvider{}, SessionInfo{})
	m := env.m
	id := m.recording.ID()
	finishModelTurn(t, m, "Q1")
	m.closeRecording()
	t.Chdir(t.TempDir())
	journal, err := env.store().Read(id)
	if err != nil || len(journal.Records) != 1 {
		t.Fatalf("journal dépendant du dossier de projet : %+v, %v", journal, err)
	}
	if strings.Contains(readJournalBytes(t, filepath.Join(env.sessionsDir(), id+".jsonl")), env.project) {
		t.Fatal("chemin du projet présent dans le journal")
	}
}
