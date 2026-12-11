package ledger

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

// VerifyError locates the first record that failed verification.
type VerifyError struct {
	Index int
	ID    string
	Err   error
}

// Error implements error.
func (e *VerifyError) Error() string {
	return fmt.Sprintf("record %d (%s): %v", e.Index, e.ID, e.Err)
}

// Unwrap exposes the cause for errors.Is.
func (e *VerifyError) Unwrap() error { return e.Err }

// Verify checks a whole chain from its first record: the envelope of each
// record, its hash, its link to the previous one and the uniqueness of ids.
// It returns the first failure as a *VerifyError.
func Verify(records []Record) error {
	expectedPrev := GenesisHash
	seen := make(map[string]struct{}, len(records))
	for index, record := range records {
		if err := verifyRecord(record, expectedPrev, seen); err != nil {
			return &VerifyError{Index: index, ID: record.ID, Err: err}
		}
		seen[record.ID] = struct{}{}
		expectedPrev = record.RecordHash
	}
	return nil
}

func verifyRecord(record Record, expectedPrev string, seen map[string]struct{}) error {
	if err := record.validate(); err != nil {
		return err
	}
	if _, duplicate := seen[record.ID]; duplicate {
		return ErrDuplicateID
	}
	hash, err := record.ComputeHash()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRecord, err)
	}
	if hash != record.RecordHash {
		return ErrHashMismatch
	}
	if record.PrevHash != expectedPrev {
		return ErrBrokenChain
	}
	return nil
}

// Store persists records in order. Append must never rewrite an earlier
// record.
type Store interface {
	Load(ctx context.Context) ([]Record, error)
	Append(ctx context.Context, record Record) error
}

// Ledger appends sealed records to a Store. It is safe for concurrent use.
type Ledger struct {
	mu    sync.Mutex
	store Store
	head  string
	ids   map[string]struct{}
	count int
}

// Open loads the store and verifies the whole chain before accepting a new
// record, so a tampered store fails closed.
func Open(ctx context.Context, store Store) (*Ledger, error) {
	if store == nil {
		return nil, errors.New("open ledger: store is required")
	}
	records, err := store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("open ledger: %w", err)
	}
	if err := Verify(records); err != nil {
		return nil, fmt.Errorf("open ledger: %w", err)
	}

	ledger := &Ledger{store: store, head: GenesisHash, ids: make(map[string]struct{}, len(records))}
	for _, record := range records {
		ledger.ids[record.ID] = struct{}{}
	}
	if len(records) > 0 {
		ledger.head = records[len(records)-1].RecordHash
	}
	ledger.count = len(records)
	return ledger, nil
}

// Append seals draft after the current head and stores it.
func (l *Ledger) Append(ctx context.Context, draft Draft) (Record, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, duplicate := l.ids[draft.ID]; duplicate {
		return Record{}, fmt.Errorf("append record %s: %w", draft.ID, ErrDuplicateID)
	}
	record, err := Seal(l.head, draft)
	if err != nil {
		return Record{}, fmt.Errorf("append record: %w", err)
	}
	if err := l.store.Append(ctx, record); err != nil {
		return Record{}, fmt.Errorf("append record %s: %w", record.ID, err)
	}
	l.ids[record.ID] = struct{}{}
	l.head = record.RecordHash
	l.count++
	return record, nil
}

// Head is the record_hash of the newest record, or GenesisHash when the chain
// is empty. Keeping it elsewhere detects a chain cut short.
func (l *Ledger) Head() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.head
}

// Len is the number of records in the chain.
func (l *Ledger) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.count
}

// MemoryStore keeps records in memory. It copies on the way in and out, so a
// caller cannot edit a stored record.
type MemoryStore struct {
	mu      sync.Mutex
	records []Record
}

// Load returns a copy of the stored records.
func (s *MemoryStore) Load(context.Context) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := make([]Record, len(s.records))
	for i, record := range s.records {
		records[i] = cloneRecord(record)
	}
	return records, nil
}

// Append stores a copy of record.
func (s *MemoryStore) Append(_ context.Context, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, cloneRecord(record))
	return nil
}

func cloneRecord(record Record) Record {
	record.Payload = slices.Clone(record.Payload)
	return record
}
