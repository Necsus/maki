package session

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Store gère les journaux d'un répertoire. Now et newID sont injectables pour les tests.
type Store struct {
	Dir   string
	Now   func() time.Time
	newID func() (string, error)
}

func NewStore(dir string) *Store {
	return &Store{Dir: dir, Now: time.Now, newID: newUUID}
}

type Status struct {
	ID          string
	Path        string
	LastSeq     uint64
	Turns       uint64
	LastTurnSeq uint64
	Diverged    bool
	Err         string
}

// Writer ajoute des enregistrements complets sous verrou exclusif.
type Writer struct {
	id          string
	path        string
	file        *os.File
	lock        *os.File
	lastSeq     uint64
	lastHash    string
	turns       uint64
	lastTurnSeq uint64
	diverged    bool
	lastErr     error
	closed      bool
	now         func() time.Time
}

func (w *Writer) ID() string { return w.id }

func (w *Writer) Path() string { return w.path }

func (w *Writer) Status() Status {
	if w == nil {
		return Status{}
	}
	status := Status{
		ID:          w.id,
		Path:        w.path,
		LastSeq:     w.lastSeq,
		Turns:       w.turns,
		LastTurnSeq: w.lastTurnSeq,
		Diverged:    w.diverged,
	}
	if w.lastErr != nil {
		status.Err = w.lastErr.Error()
	}
	return status
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Create ouvre un nouveau journal sous un UUID aléatoire, sans écraser de fichier existant.
func (s *Store) Create() (*Writer, error) {
	if s.Dir == "" {
		return nil, errors.New("session directory unavailable")
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(s.Dir, 0700); err != nil {
		return nil, err
	}
	generate := s.newID
	if generate == nil {
		generate = newUUID
	}
	for range 8 {
		id, err := generate()
		if err != nil {
			return nil, err
		}
		if !validID(id) {
			return nil, ErrInvalidID
		}
		path := filepath.Join(s.Dir, id+".jsonl")
		if _, err := os.Lstat(path); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		lockPath := filepath.Join(s.Dir, id+".lock")
		lock, err := lockFile(lockPath)
		if err != nil {
			if _, statErr := os.Lstat(path); statErr == nil {
				continue
			}
			return nil, err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|os.O_APPEND, 0600)
		if errors.Is(err, fs.ErrExist) {
			_ = lock.Close()
			continue
		}
		if err != nil {
			_ = lock.Close()
			return nil, err
		}
		header := Header{Format: Format, Version: Version, ID: id, Created: formatTime(s.Now)}
		headerLine, err := encodeJSON(header)
		if err == nil {
			err = file.Chmod(0600)
		}
		var headerHash string
		if err == nil {
			line := append(append([]byte(nil), headerLine...), '\n')
			var n int
			n, err = file.Write(line)
			if err == nil && n != len(line) {
				err = io.ErrShortWrite
			}
			if err == nil {
				err = file.Sync()
			}
			headerHash = hashBytes(headerLine)
		}
		if err != nil {
			_ = file.Close()
			_ = os.Remove(path)
			_ = lock.Close()
			_ = os.Remove(lockPath)
			return nil, err
		}
		store := s
		return &Writer{
			id:       id,
			path:     path,
			file:     file,
			lock:     lock,
			lastHash: headerHash,
			now:      store.now,
		}, nil
	}
	return nil, errors.New("could not allocate a unique session ID")
}

// OpenForAppend rouvre un journal existant après validation complète et prise du verrou.
func (s *Store) OpenForAppend(id string) (*Writer, error) {
	path, err := s.resolvePath(id)
	if err != nil {
		return nil, err
	}
	lockPath := filepath.Join(s.Dir, id+".lock")
	lock, err := lockFile(lockPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLocked, err)
	}
	journal, err := readJournalFile(path)
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	writer := &Writer{
		id:       id,
		path:     path,
		file:     file,
		lock:     lock,
		lastHash: journal.HeaderHash,
		now:      s.now,
	}
	for _, record := range journal.Records {
		writer.lastSeq = record.Seq
		writer.lastHash = record.Checksum
		if record.Type == "turn" {
			writer.turns++
			writer.lastTurnSeq = record.Seq
		}
	}
	return writer, nil
}

// Read renvoie un journal validé sans le modifier.
func (s *Store) Read(id string) (Journal, error) {
	path, err := s.resolvePath(id)
	if err != nil {
		return Journal{}, err
	}
	return readJournalFile(path)
}

// ResolvePath renvoie le chemin unique associé à un identifiant.
func (s *Store) ResolvePath(id string) (string, error) { return s.resolvePath(id) }

func (s *Store) resolvePath(id string) (string, error) {
	if !validID(id) {
		return "", ErrInvalidID
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", ErrNotFound
		}
		return "", err
	}
	expected := filepath.Join(s.Dir, id+".jsonl")
	var expectedErr error
	var matches []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(s.Dir, entry.Name())
		header, err := readHeaderFile(path)
		if err != nil {
			if filepath.Clean(path) == filepath.Clean(expected) {
				expectedErr = err
			}
			continue
		}
		if header.ID == id {
			matches = append(matches, path)
		}
	}
	slices.Sort(matches)
	if len(matches) > 1 {
		return "", fmt.Errorf("%w: %s", ErrDuplicateID, id)
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if expectedErr != nil {
		return "", expectedErr
	}
	return "", ErrNotFound
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func normalizeTurn(turn *Turn) {
	turn.Context.Tools = nonNilStrings(turn.Context.Tools)
	if turn.Messages == nil {
		turn.Messages = []Message{}
	}
}

func normalizeCompact(compact *Compact) {
	compact.Context.Tools = nonNilStrings(compact.Context.Tools)
}

func normalizeRetained(retained *Retained) {
	retained.Context.Tools = nonNilStrings(retained.Context.Tools)
	if retained.Messages == nil {
		retained.Messages = []Message{}
	}
}

func (w *Writer) AppendTurn(turn Turn) error {
	normalizeTurn(&turn)
	return w.append("turn", turn, func() {
		w.turns++
		w.lastTurnSeq = w.lastSeq
	})
}

func (w *Writer) AppendCompact(compact Compact) error {
	normalizeCompact(&compact)
	return w.append("compact", compact, nil)
}

func (w *Writer) AppendRetained(retained Retained) error {
	normalizeRetained(&retained)
	return w.append("retained", retained, nil)
}

func (w *Writer) fail(err error) error {
	if w != nil && !w.diverged {
		w.diverged = true
		w.lastErr = err
	}
	return err
}

func (w *Writer) append(kind string, payload any, after func()) error {
	if w == nil {
		return ErrClosed
	}
	if w.diverged {
		if w.lastErr != nil {
			return fmt.Errorf("%w: %v", ErrDiverged, w.lastErr)
		}
		return ErrDiverged
	}
	if w.closed {
		return w.fail(ErrClosed)
	}
	data, err := encodeJSON(payload)
	if err != nil {
		return w.fail(err)
	}
	at := w.now().UTC().Format(time.RFC3339Nano)
	seq := w.lastSeq + 1
	prev := w.lastHash
	checksum := recordChecksum(seq, prev, kind, at, data)
	envelope := Record{
		Seq:      seq,
		Prev:     prev,
		Type:     kind,
		Time:     at,
		Checksum: checksum,
		Data:     data,
	}
	lineBytes, err := encodeJSON(envelope)
	if err != nil {
		return w.fail(err)
	}
	if len(lineBytes) > MaxRecordBytes {
		return w.fail(fmt.Errorf("%w: %d bytes", ErrRecordTooLarge, len(lineBytes)))
	}
	line := append(lineBytes, '\n')
	n, err := w.file.Write(line)
	if err == nil && n != len(line) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = w.file.Sync()
	}
	if err != nil {
		return w.fail(err)
	}
	w.lastSeq = seq
	w.lastHash = checksum
	if after != nil {
		after()
	}
	return nil
}

// Close libère le fichier et le verrou. L'appel est idempotent.
func (w *Writer) Close() error {
	if w == nil {
		return nil
	}
	w.closed = true
	var errs []error
	if w.file != nil {
		if err := w.file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			errs = append(errs, err)
		}
		w.file = nil
	}
	if w.lock != nil {
		if err := w.lock.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			errs = append(errs, err)
		}
		w.lock = nil
	}
	return errors.Join(errs...)
}

// WriteProject écrit atomiquement le rattachement local, hors du journal portable.
func WriteProject(dir, id, project string) error {
	if !validID(id) {
		return ErrInvalidID
	}
	if strings.TrimSpace(project) == "" {
		return errors.New("project path unavailable")
	}
	if dir == "" {
		return errors.New("session directory unavailable")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	data, err := encodeJSON(struct {
		Project string `json:"project"`
	}{project})
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".project-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return errors.Join(err, os.Remove(tmpPath))
	}
	target := filepath.Join(dir, id+".project")
	if err := os.Rename(tmpPath, target); err != nil {
		return errors.Join(err, os.Remove(tmpPath))
	}
	return nil
}
