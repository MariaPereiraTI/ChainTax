// Package ledger keeps ChainTax records in an append-only chain. Every record
// uses one envelope, is hashed with SHA-256 over its RFC 8785 form and points
// to the previous record's hash, so editing, removing or reordering a record
// is detected by Verify.
//
// The chain cannot notice that its newest records were dropped: the shorter
// chain is still valid. Compare Head with a value kept elsewhere (an anchor)
// to catch that.
package ledger

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"chaintax/api/internal/jcs"
)

const (
	// SchemaVersion names the envelope format of section 8.2 of the technical
	// document. An incompatible change gets a new version.
	SchemaVersion = "chaintax/1"
	// CreatedAtLayout is RFC 3339 in UTC with second precision, as in the API.
	CreatedAtLayout = "2006-01-02T15:04:05Z"
	// hashHexLength is a SHA-256 digest in lowercase hexadecimal.
	hashHexLength = 2 * sha256.Size
	// MaxFieldLength bounds the type and id of a record.
	MaxFieldLength = 128
)

// GenesisHash is the prev_hash of the first record of a chain.
var GenesisHash = strings.Repeat("0", hashHexLength)

var (
	// ErrInvalidRecord reports an envelope that breaks the format.
	ErrInvalidRecord = errors.New("ledger: invalid record")
	// ErrHashMismatch reports a record whose content no longer matches its
	// record_hash: a field was edited.
	ErrHashMismatch = errors.New("ledger: record hash does not match its content")
	// ErrBrokenChain reports a prev_hash that is not the previous record's
	// hash: a record was removed, inserted or moved.
	ErrBrokenChain = errors.New("ledger: prev_hash does not match the previous record")
	// ErrDuplicateID reports a second record with an id already in the chain.
	ErrDuplicateID = errors.New("ledger: duplicate record id")
)

var (
	hashPattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fieldPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]*$`)
)

// Record is the sealed envelope. Payload holds the canonical JSON object the
// record carries; amounts inside it are decimal strings, never numbers.
type Record struct {
	SchemaVersion string          `json:"schema_version"`
	Type          string          `json:"type"`
	ID            string          `json:"id"`
	PrevHash      string          `json:"prev_hash"`
	CreatedAt     string          `json:"created_at"`
	Payload       json.RawMessage `json:"payload"`
	RecordHash    string          `json:"record_hash"`
}

// Draft is a record before it is sealed. CreatedAt comes from the caller, so
// sealing never reads the clock and stays deterministic.
type Draft struct {
	Type      string
	ID        string
	CreatedAt time.Time
	Payload   any
}

// unsealed is the envelope without record_hash: what the hash covers.
type unsealed struct {
	SchemaVersion string          `json:"schema_version"`
	Type          string          `json:"type"`
	ID            string          `json:"id"`
	PrevHash      string          `json:"prev_hash"`
	CreatedAt     string          `json:"created_at"`
	Payload       json.RawMessage `json:"payload"`
}

// Seal builds the record that follows prevHash.
func Seal(prevHash string, draft Draft) (Record, error) {
	payload, err := jcs.Marshal(draft.Payload)
	if err != nil {
		return Record{}, fmt.Errorf("seal record %s: %w", draft.ID, err)
	}
	record := Record{
		SchemaVersion: SchemaVersion,
		Type:          draft.Type,
		ID:            draft.ID,
		PrevHash:      prevHash,
		CreatedAt:     draft.CreatedAt.UTC().Format(CreatedAtLayout),
		Payload:       payload,
	}
	if err := record.validate(); err != nil {
		return Record{}, fmt.Errorf("seal record %s: %w", draft.ID, err)
	}
	hash, err := record.ComputeHash()
	if err != nil {
		return Record{}, fmt.Errorf("seal record %s: %w", draft.ID, err)
	}
	record.RecordHash = hash
	return record, nil
}

// ComputeHash returns the SHA-256 of the RFC 8785 form of the envelope
// without record_hash.
func (r Record) ComputeHash() (string, error) {
	canonical, err := jcs.Marshal(unsealed{
		SchemaVersion: r.SchemaVersion,
		Type:          r.Type,
		ID:            r.ID,
		PrevHash:      r.PrevHash,
		CreatedAt:     r.CreatedAt,
		Payload:       r.Payload,
	})
	if err != nil {
		return "", fmt.Errorf("hash record %s: %w", r.ID, err)
	}
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:]), nil
}

// validate checks the envelope fields that do not depend on the chain.
func (r Record) validate() error {
	switch {
	case r.SchemaVersion != SchemaVersion:
		return fmt.Errorf("%w: schema_version %q", ErrInvalidRecord, r.SchemaVersion)
	case !validField(r.Type):
		return fmt.Errorf("%w: type %q", ErrInvalidRecord, r.Type)
	case !validField(r.ID):
		return fmt.Errorf("%w: id %q", ErrInvalidRecord, r.ID)
	case !hashPattern.MatchString(r.PrevHash):
		return fmt.Errorf("%w: prev_hash is not 64 lowercase hex characters", ErrInvalidRecord)
	case !validCreatedAt(r.CreatedAt):
		return fmt.Errorf("%w: created_at %q", ErrInvalidRecord, r.CreatedAt)
	case !isObject(r.Payload):
		return fmt.Errorf("%w: payload is not a JSON object", ErrInvalidRecord)
	}
	return nil
}

func validField(value string) bool {
	return len(value) <= MaxFieldLength && fieldPattern.MatchString(value)
}

func validCreatedAt(value string) bool {
	parsed, err := time.Parse(CreatedAtLayout, value)
	return err == nil && parsed.Format(CreatedAtLayout) == value
}

func isObject(payload json.RawMessage) bool {
	trimmed := bytes.TrimSpace(payload)
	return len(trimmed) > 0 && trimmed[0] == '{'
}
