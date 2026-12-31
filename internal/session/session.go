// Package session conserve les conversations enregistrées dans des journaux
// JSONL versionnés, sans mélanger l'identité portable et le rattachement local.
package session

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"
)

const (
	Format         = "maki-session"
	Version        = 1
	MaxRecordBytes = 4 << 20
)

var (
	ErrInvalidID          = errors.New("invalid session ID")
	ErrNotFound           = errors.New("session not found")
	ErrDuplicateID        = errors.New("duplicate session ID")
	ErrLocked             = errors.New("session already open")
	ErrClosed             = errors.New("session writer closed")
	ErrDiverged           = errors.New("session recording diverged")
	ErrUnsupportedVersion = errors.New("unsupported session format version")
	ErrTruncated          = errors.New("truncated session journal")
	ErrCorrupt            = errors.New("corrupt session journal")
	ErrRecordTooLarge     = errors.New("session record too large")
)

var sessionIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Header ouvre chaque journal et fixe le format et la version.
type Header struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	ID      string `json:"id"`
	Created string `json:"created"`
}

// Record est l'enveloppe commune d'une ligne du journal.
type Record struct {
	Seq      uint64          `json:"seq"`
	Prev     string          `json:"prev"`
	Type     string          `json:"type"`
	Time     string          `json:"time"`
	Checksum string          `json:"checksum"`
	Data     json.RawMessage `json:"data"`
}

// Journal regroupe l'en-tête et les enregistrements validés d'une session.
type Journal struct {
	Header     Header
	HeaderHash string
	Records    []Record
}

type Instruction struct {
	Text   string `json:"text"`
	Status string `json:"status"`
}

type Instructions struct {
	Global Instruction `json:"global"`
	Local  Instruction `json:"local"`
}

type Usage struct {
	Input      *int `json:"input,omitempty"`
	Output     *int `json:"output,omitempty"`
	Cached     *int `json:"cached,omitempty"`
	CacheWrite *int `json:"cache_write,omitempty"`
	Uncached   *int `json:"uncached,omitempty"`
}

type ToolUsage struct {
	Name  string `json:"name"`
	Calls int    `json:"calls"`
	Usage Usage  `json:"usage"`
}

type Estimate struct {
	Occupied *int `json:"occupied,omitempty"`
	Window   *int `json:"window,omitempty"`
}

type Call struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Exchange struct {
	Call   Call   `json:"call"`
	Output string `json:"output"`
}

type Batch struct {
	Exchanges []Exchange `json:"exchanges"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Batch   *Batch `json:"batch,omitempty"`
}

type Context struct {
	Provider     string       `json:"provider"`
	Model        string       `json:"model"`
	Profile      string       `json:"profile"`
	Reasoning    string       `json:"reasoning"`
	Instructions Instructions `json:"instructions"`
	Tools        []string     `json:"tools"`
}

type Turn struct {
	Context          Context     `json:"context"`
	Messages         []Message   `json:"messages"`
	UsageBeforeTools []ToolUsage `json:"usage_before_tools,omitempty"`
	Usage            Usage       `json:"usage"`
	Estimate         *Estimate   `json:"estimate,omitempty"`
	HasToolData      bool        `json:"has_tool_data"`
	HasSummary       bool        `json:"has_summary"`
}

type Compact struct {
	Context     Context `json:"context"`
	Summary     string  `json:"summary"`
	Replaced    int     `json:"replaced"`
	HasToolData bool    `json:"has_tool_data"`
	HasSummary  bool    `json:"has_summary"`
}

type Retained struct {
	Context          Context     `json:"context"`
	Messages         []Message   `json:"messages"`
	UsageBeforeTools []ToolUsage `json:"usage_before_tools,omitempty"`
	Usage            Usage       `json:"usage"`
	Estimate         *Estimate   `json:"estimate,omitempty"`
	HasToolData      bool        `json:"has_tool_data"`
	HasSummary       bool        `json:"has_summary"`
}

func validID(id string) bool {
	return sessionIDPattern.MatchString(id)
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32], nil
}

func encodeJSON(value any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

func decodeStrict(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("trailing JSON")
		}
		return err
	}
	return nil
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func recordChecksum(seq uint64, prev, kind, at string, data []byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d\n%s\n%s\n%s\n", seq, prev, kind, at)
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func parseTime(value string) error {
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		return errors.New("invalid timestamp")
	}
	return nil
}

func validateContext(ctx Context) error {
	for _, msg := range ctx.Tools {
		if msg == "" {
			return errors.New("empty tool name")
		}
	}
	return nil
}

func validateMessages(messages []Message) error {
	for _, message := range messages {
		if message.Batch == nil {
			if message.Role != "user" && message.Role != "assistant" {
				return errors.New("invalid message role")
			}
			continue
		}
		if message.Content != "" || len(message.Batch.Exchanges) == 0 {
			return errors.New("invalid tool batch")
		}
		for _, exchange := range message.Batch.Exchanges {
			if exchange.Call.Name == "" {
				return errors.New("empty tool name in batch")
			}
		}
	}
	return nil
}

func decodePayload(kind string, data []byte) error {
	switch kind {
	case "turn":
		var turn Turn
		if err := decodeStrict(data, &turn); err != nil {
			return err
		}
		if err := validateContext(turn.Context); err != nil {
			return err
		}
		return validateMessages(turn.Messages)
	case "compact":
		var compact Compact
		if err := decodeStrict(data, &compact); err != nil {
			return err
		}
		if err := validateContext(compact.Context); err != nil {
			return err
		}
		if compact.Summary == "" || compact.Replaced < 0 {
			return errors.New("invalid compaction record")
		}
		return nil
	case "retained":
		var retained Retained
		if err := decodeStrict(data, &retained); err != nil {
			return err
		}
		if err := validateContext(retained.Context); err != nil {
			return err
		}
		return validateMessages(retained.Messages)
	default:
		return errors.New("unknown record type")
	}
}

// DecodeTurn décode strictement le contenu d'un enregistrement turn.
func DecodeTurn(record Record) (Turn, error) {
	if record.Type != "turn" {
		return Turn{}, fmt.Errorf("%w: not a turn record", ErrCorrupt)
	}
	var turn Turn
	if err := decodeStrict(record.Data, &turn); err != nil {
		return Turn{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if err := validateContext(turn.Context); err != nil {
		return Turn{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if err := validateMessages(turn.Messages); err != nil {
		return Turn{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	return turn, nil
}

// DecodeCompact décode strictement le contenu d'un enregistrement compact.
func DecodeCompact(record Record) (Compact, error) {
	if record.Type != "compact" {
		return Compact{}, fmt.Errorf("%w: not a compact record", ErrCorrupt)
	}
	var compact Compact
	if err := decodeStrict(record.Data, &compact); err != nil {
		return Compact{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if err := validateContext(compact.Context); err != nil {
		return Compact{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if compact.Summary == "" || compact.Replaced < 0 {
		return Compact{}, fmt.Errorf("%w: invalid compaction record", ErrCorrupt)
	}
	return compact, nil
}

// DecodeRetained décode strictement le contenu d'un enregistrement retained.
func DecodeRetained(record Record) (Retained, error) {
	if record.Type != "retained" {
		return Retained{}, fmt.Errorf("%w: not a retained record", ErrCorrupt)
	}
	var retained Retained
	if err := decodeStrict(record.Data, &retained); err != nil {
		return Retained{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if err := validateContext(retained.Context); err != nil {
		return Retained{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if err := validateMessages(retained.Messages); err != nil {
		return Retained{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	return retained, nil
}
