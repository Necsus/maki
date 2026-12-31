package session

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func testStore(t *testing.T) (*Store, *int) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "sessions")
	store := NewStore(dir)
	counter := 0
	store.newID = func() (string, error) {
		counter++
		return fmt.Sprintf("00000000-0000-4000-8000-%012d", counter), nil
	}
	base := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	store.Now = func() time.Time {
		counter++
		return base.Add(time.Duration(counter) * time.Second)
	}
	return store, &counter
}

func intPtr(value int) *int { return &value }

func sampleTurn() Turn {
	return Turn{
		Context: Context{
			Provider:  "ollama",
			Model:     "test",
			Profile:   "default",
			Reasoning: "low",
			Instructions: Instructions{
				Global: Instruction{Text: "global\nligne", Status: "active"},
				Local:  Instruction{Status: "not found"},
			},
			Tools: []string{"read", "bash"},
		},
		Messages: []Message{
			{Role: "user", Content: "Question é\nsuite"},
			{Batch: &Batch{Exchanges: []Exchange{
				{Call: Call{ID: "call_1", Name: "read", Arguments: `{"path":"a.txt"}`}, Output: "contenu\nmultiligne 漢字"},
			}}},
			{Role: "assistant", Content: "Réponse finale"},
		},
		UsageBeforeTools: []ToolUsage{
			{Name: "read", Calls: 1, Usage: Usage{Input: intPtr(0), Output: intPtr(0)}},
		},
		Usage:       Usage{Input: intPtr(12400), Output: intPtr(842), Cached: intPtr(10240), CacheWrite: nil, Uncached: nil},
		Estimate:    &Estimate{Occupied: intPtr(13242), Window: intPtr(65536)},
		HasToolData: true,
		HasSummary:  false,
	}
}

func TestCreateHeaderAndReadRoundTrip(t *testing.T) {
	store, _ := testStore(t)
	writer, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	if !validID(id) || writer.Path() != filepath.Join(store.Dir, id+".jsonl") {
		t.Fatalf("identité inattendue : %q, %q", id, writer.Path())
	}
	status := writer.Status()
	if status.LastSeq != 0 || status.Turns != 0 || status.Diverged {
		t.Fatalf("état initial : %+v", status)
	}
	if _, err := os.Stat(writer.Path()); err != nil {
		t.Fatal(err)
	}
	journal, err := store.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	if journal.Header.Format != Format || journal.Header.Version != Version || journal.Header.ID != id ||
		len(journal.HeaderHash) != 64 || len(journal.Records) != 0 {
		t.Fatalf("en-tête inattendu : %+v", journal)
	}
	if _, err := time.Parse(time.RFC3339Nano, journal.Header.Created); err != nil {
		t.Fatal(err)
	}

	turn := sampleTurn()
	if err := writer.AppendTurn(turn); err != nil {
		t.Fatal(err)
	}
	compact := Compact{
		Context:     turn.Context,
		Summary:     "Résumé\nmultiligne",
		Replaced:    3,
		HasToolData: true,
		HasSummary:  true,
	}
	if err := writer.AppendCompact(compact); err != nil {
		t.Fatal(err)
	}
	retained := Retained{
		Context:          turn.Context,
		Messages:         []Message{{Role: "user", Content: "Question"}, {Batch: &Batch{Exchanges: []Exchange{{Call: Call{ID: "call_2", Name: "write", Arguments: "{}"}, Output: ""}}}}},
		UsageBeforeTools: []ToolUsage{{Name: "write", Calls: 1, Usage: Usage{}}},
		HasToolData:      true,
		HasSummary:       false,
	}
	if err := writer.AppendRetained(retained); err != nil {
		t.Fatal(err)
	}
	status = writer.Status()
	if status.LastSeq != 3 || status.Turns != 1 || status.LastTurnSeq != 1 || status.Diverged {
		t.Fatalf("état après ajouts : %+v", status)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	journal, err = store.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(journal.Records) != 3 {
		t.Fatalf("enregistrements : %d", len(journal.Records))
	}
	first := journal.Records[0]
	if first.Seq != 1 || first.Prev != journal.HeaderHash || first.Type != "turn" || len(first.Checksum) != 64 {
		t.Fatalf("premier enregistrement : %+v", first)
	}
	decodedTurn, err := DecodeTurn(first)
	if err != nil || !reflect.DeepEqual(decodedTurn, turn) {
		t.Fatalf("turn décodé : %+v, %v", decodedTurn, err)
	}
	decodedCompact, err := DecodeCompact(journal.Records[1])
	if err != nil || !reflect.DeepEqual(decodedCompact, compact) {
		t.Fatalf("compact décodé : %+v, %v", decodedCompact, err)
	}
	decodedRetained, err := DecodeRetained(journal.Records[2])
	if err != nil || !reflect.DeepEqual(decodedRetained, retained) {
		t.Fatalf("retained décodé : %+v, %v", decodedRetained, err)
	}

	// Absence et zéro restent distincts ; les outils vides restent un tableau.
	empty := sampleTurn()
	empty.Context.Provider = ""
	empty.Usage = Usage{Input: intPtr(0)}
	empty.Estimate = nil
	empty.Context.Tools = nil
	second, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	if err := second.AppendTurn(empty); err != nil {
		t.Fatal(err)
	}
	_ = second.Close()
	raw, err := os.ReadFile(second.Path())
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `"usage":{"input":0}`) || !strings.Contains(text, `"tools":[]`) {
		t.Fatalf("absence ou zéro mal encodés : %s", text)
	}
}

func TestAppendReopenAndConcurrentLock(t *testing.T) {
	store, _ := testStore(t)
	first, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := first.ID()
	if err := first.AppendTurn(sampleTurn()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.OpenForAppend(id); !errors.Is(err, ErrLocked) {
		t.Fatalf("second écrivain accepté : %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := store.OpenForAppend(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.OpenForAppend(id); !errors.Is(err, ErrLocked) {
		t.Fatalf("second écrivain accepté après réouverture : %v", err)
	}
	if err := second.AppendTurn(sampleTurn()); err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	journal, err := store.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(journal.Records) != 2 || journal.Records[1].Seq != 2 || journal.Records[1].Prev != journal.Records[0].Checksum {
		t.Fatalf("chaîne après réouverture : %+v", journal.Records)
	}
}

func TestIntegrityErrorsAndPreservation(t *testing.T) {
	store, _ := testStore(t)
	writer, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	if err := writer.AppendTurn(sampleTurn()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Dir, id+".jsonl")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	assertErr := func(want error) {
		t.Helper()
		before := mustRead(t, path)
		_, err := store.Read(id)
		if !errors.Is(err, want) {
			t.Fatalf("erreur %v, attendue %v", err, want)
		}
		if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
			t.Fatalf("la lecture a modifié le journal : %v", err)
		}
	}

	// Ligne tronquée sans fin de ligne.
	write(append(append([]byte(nil), original...), []byte(`{"seq":2`)...))
	assertErr(ErrTruncated)

	// En-tête tronqué.
	write([]byte(`{"format":"maki-session"`))
	assertErr(ErrTruncated)

	// Version future : refus explicite avant toute autre validation.
	headerEnd := bytes.IndexByte(original, '\n')
	future := bytes.Replace(original[:headerEnd], []byte(`"version":1`), []byte(`"version":2`), 1)
	write(append(append([]byte(nil), future...), original[headerEnd:]...))
	assertErr(ErrUnsupportedVersion)

	// Checksum altéré.
	corrupt := bytes.Replace(original, []byte(`"checksum":"`), []byte(`"checksum":"0`), 1)
	if bytes.Equal(corrupt, original) {
		t.Fatal("fixture sans checksum")
	}
	write(corrupt)
	assertErr(ErrCorrupt)

	// Lacune : deuxième enregistrement avec une séquence sautée.
	lines := bytes.Split(bytes.TrimSuffix(original, []byte("\n")), []byte("\n"))
	bad := append(append([]byte(nil), lines[0]...), '\n')
	bad = append(bad, `{"seq":2,"prev":"`...)
	bad = append(bad, strings.Repeat("0", 64)...)
	bad = append(bad, `","type":"turn","time":"2026-08-24T10:00:00Z","checksum":"`...)
	bad = append(bad, strings.Repeat("0", 64)...)
	bad = append(bad, `","data":{}}`...)
	bad = append(bad, '\n')
	write(bad)
	assertErr(ErrCorrupt)

	// Retour à l'original : toujours lisible et identique.
	write(original)
	if journal, err := store.Read(id); err != nil || len(journal.Records) != 1 {
		t.Fatalf("journal restauré : %+v, %v", journal, err)
	}
}

func assertIntegrity(t *testing.T, store *Store, id string, before []byte) {
	t.Helper()
	if _, err := store.Read(id); !errors.Is(err, ErrCorrupt) && !errors.Is(err, ErrTruncated) && !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("erreur d'intégrité attendue, obtenu %v", err)
	}
	if after, _ := os.ReadFile(filepath.Join(store.Dir, id+".jsonl")); !bytes.Equal(after, before) {
		t.Fatal("le journal a été modifié par la lecture")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDuplicateIDAndUnreadableNeighbor(t *testing.T) {
	store, _ := testStore(t)
	writer, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir, "unreadable.jsonl"), []byte("pas du json\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(id); err != nil {
		t.Fatalf("un voisin illisible ne doit pas masquer la session : %v", err)
	}
	data := mustRead(t, filepath.Join(store.Dir, id+".jsonl"))
	if err := os.WriteFile(filepath.Join(store.Dir, "copie.jsonl"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(id); !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("doublon accepté : %v", err)
	}
	if _, err := store.OpenForAppend(id); !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("ouverture d'un doublon acceptée : %v", err)
	}
}

func TestReadOnlyIntegrityCheckLeavesJournalUntouched(t *testing.T) {
	store, _ := testStore(t)
	writer, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	if err := writer.AppendTurn(sampleTurn()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Dir, id+".jsonl")
	data := mustRead(t, path)
	broken := append(append([]byte(nil), data[:len(data)-3]...), []byte("xx\n")...)
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	assertIntegrity(t, store, id, broken)
}

func TestRecordTooLargeAndDivergence(t *testing.T) {
	store, _ := testStore(t)
	writer, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	turn := sampleTurn()
	turn.Messages = []Message{{Role: "user", Content: strings.Repeat("a", MaxRecordBytes+1)}}
	if err := writer.AppendTurn(turn); !errors.Is(err, ErrRecordTooLarge) {
		t.Fatalf("limite ignorée : %v", err)
	}
	if status := writer.Status(); !status.Diverged || status.LastSeq != 0 || status.Err == "" {
		t.Fatalf("divergence non signalée : %+v", status)
	}
	if err := writer.AppendTurn(sampleTurn()); !errors.Is(err, ErrDiverged) {
		t.Fatalf("ajout après divergence : %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	journal, err := store.Read(id)
	if err != nil || len(journal.Records) != 0 {
		t.Fatalf("journal après refus : %+v, %v", journal, err)
	}

	// Échec d'écriture après fermeture du fichier sous-jacent.
	writer2, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id2 := writer2.ID()
	if err := writer2.AppendTurn(sampleTurn()); err != nil {
		t.Fatal(err)
	}
	if err := writer2.file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writer2.AppendTurn(sampleTurn()); err == nil {
		t.Fatal("écriture après fermeture acceptée")
	}
	status := writer2.Status()
	if !status.Diverged || status.LastSeq != 1 || status.Turns != 1 {
		t.Fatalf("état divergent : %+v", status)
	}
	_ = writer2.Close()
	journal, err = store.Read(id2)
	if err != nil || len(journal.Records) != 1 {
		t.Fatalf("dernier état confirmé perdu : %+v, %v", journal, err)
	}
}

func TestCollisionRetriesWithoutOverwriting(t *testing.T) {
	store, _ := testStore(t)
	ids := []string{
		"11111111-1111-4111-8111-111111111111",
		"11111111-1111-4111-8111-111111111111",
		"22222222-2222-4222-8222-222222222222",
	}
	call := 0
	store.newID = func() (string, error) {
		if call >= len(ids) {
			return "", errors.New("épuisé")
		}
		id := ids[call]
		call++
		return id, nil
	}
	first, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := first.ID()
	if err := first.AppendTurn(sampleTurn()); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	before := mustRead(t, filepath.Join(store.Dir, id+".jsonl"))
	second, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	if second.ID() == id {
		t.Fatal("collision d'identifiant réutilisée")
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	after := mustRead(t, filepath.Join(store.Dir, id+".jsonl"))
	if !bytes.Equal(before, after) || !strings.HasPrefix(second.ID(), "22222222") {
		t.Fatalf("premier journal modifié ou second identifiant inattendu : %q", second.ID())
	}
	journal, err := store.Read(id)
	if err != nil || len(journal.Records) != 1 {
		t.Fatalf("relecture du premier journal : %+v, %v", journal, err)
	}
}

func TestWriteProjectStaysOutOfJournal(t *testing.T) {
	store, _ := testStore(t)
	writer, err := store.Create()
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	if err := writer.AppendTurn(sampleTurn()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	const project = "/chemin/absolu/du/projet"
	if err := WriteProject(store.Dir, id, project); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(store.Dir, id+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), project) {
		t.Fatal("le chemin du projet ne doit pas entrer dans le journal portable")
	}
	sidecar, err := os.ReadFile(filepath.Join(store.Dir, id+".project"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Project string `json:"project"`
	}
	if err := decodeStrict(bytes.TrimSpace(sidecar), &decoded); err != nil || decoded.Project != project {
		t.Fatalf("rattachement local : %q, %v", sidecar, err)
	}
	entries, err := os.ReadDir(store.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("fichier temporaire laissé : %s", entry.Name())
		}
	}
	if err := WriteProject(store.Dir, id, " "); err == nil {
		t.Fatal("chemin de projet vide accepté")
	}
	if err := WriteProject(store.Dir, "pas-un-uuid", project); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("identifiant invalide accepté : %v", err)
	}
	journal, err := store.Read(id)
	if err != nil || len(journal.Records) != 1 {
		t.Fatalf("journal illisible après rattachement : %+v, %v", journal, err)
	}
}

func TestInvalidIDsAndMissingSession(t *testing.T) {
	store, _ := testStore(t)
	if _, err := store.Read("pas-un-uuid"); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("identifiant invalide : %v", err)
	}
	missing := "33333333-3333-4333-8333-333333333333"
	if _, err := store.Read(missing); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session inconnue : %v", err)
	}
	if _, err := store.OpenForAppend(missing); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ouverture inconnue : %v", err)
	}
	if _, err := store.Read("../" + missing); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("traversée acceptée : %v", err)
	}
}

func TestGenerateUUIDV4(t *testing.T) {
	seen := map[string]bool{}
	for range 32 {
		id, err := newUUID()
		if err != nil {
			t.Fatal(err)
		}
		if !validID(id) || len(id) != 36 || id[14] != '4' || !strings.Contains("89ab", id[19:20]) {
			t.Fatalf("UUID inattendu : %q", id)
		}
		if seen[id] {
			t.Fatalf("UUID dupliqué : %q", id)
		}
		seen[id] = true
	}
}
