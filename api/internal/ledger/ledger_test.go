package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"chaintax/api/internal/jcs"
)

var sealedAt = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

type answerPayload struct {
	QuestionID string `json:"question_id"`
	EventID    string `json:"event_id"`
	Value      string `json:"value"`
}

func answerDraft(id string) Draft {
	return Draft{
		Type:      "answer",
		ID:        id,
		CreatedAt: sealedAt,
		Payload:   answerPayload{QuestionID: "q_0007", EventID: "ev_0042", Value: "own_wallet"},
	}
}

// chain appends count answers to a fresh in-memory ledger.
func chain(t *testing.T, count int) []Record {
	t.Helper()
	ledger, err := Open(context.Background(), &MemoryStore{})
	if err != nil {
		t.Fatal(err)
	}
	records := make([]Record, 0, count)
	for i := range count {
		record, err := ledger.Append(context.Background(), answerDraft(fmt.Sprintf("ans_%04d", i+1)))
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	return records
}

func TestSealMatchesTheSpecifiedEnvelope(t *testing.T) {
	record, err := Seal(GenesisHash, answerDraft("ans_0001"))
	if err != nil {
		t.Fatal(err)
	}
	// Section 8.2 envelope without record_hash, keys sorted, no whitespace.
	canonical := `{"created_at":"2026-12-08T12:00:00Z","id":"ans_0001",` +
		`"payload":{"event_id":"ev_0042","question_id":"q_0007","value":"own_wallet"},` +
		`"prev_hash":"` + GenesisHash + `","schema_version":"chaintax/1","type":"answer"}`
	digest := sha256.Sum256([]byte(canonical))
	if want := hex.EncodeToString(digest[:]); record.RecordHash != want {
		t.Fatalf("record_hash = %s, want %s", record.RecordHash, want)
	}
	if record.PrevHash != GenesisHash || record.SchemaVersion != SchemaVersion || record.CreatedAt != "2026-12-08T12:00:00Z" {
		t.Fatalf("record = %+v", record)
	}
}

func TestSealConvertsCreatedAtToUTC(t *testing.T) {
	draft := answerDraft("ans_0001")
	draft.CreatedAt = time.Date(2026, 12, 8, 9, 0, 0, 999, time.FixedZone("BRT", -3*60*60))
	record, err := Seal(GenesisHash, draft)
	if err != nil {
		t.Fatal(err)
	}
	if record.CreatedAt != "2026-12-08T12:00:00Z" {
		t.Fatalf("created_at = %s", record.CreatedAt)
	}
}

func TestSealRejectsInvalidDrafts(t *testing.T) {
	cases := map[string]struct {
		prev  string
		draft Draft
		want  error
	}{
		"empty type":        {GenesisHash, Draft{ID: "a", CreatedAt: sealedAt, Payload: map[string]string{}}, ErrInvalidRecord},
		"bad id":            {GenesisHash, Draft{Type: "answer", ID: "has space", CreatedAt: sealedAt, Payload: map[string]string{}}, ErrInvalidRecord},
		"bad prev hash":     {"abc", answerDraft("a"), ErrInvalidRecord},
		"array payload":     {GenesisHash, Draft{Type: "answer", ID: "a", CreatedAt: sealedAt, Payload: []string{"x"}}, ErrInvalidRecord},
		"null payload":      {GenesisHash, Draft{Type: "answer", ID: "a", CreatedAt: sealedAt}, ErrInvalidRecord},
		"float in payload":  {GenesisHash, Draft{Type: "price", ID: "a", CreatedAt: sealedAt, Payload: map[string]float64{"usd": 1.5}}, jcs.ErrUnsupportedNumber},
		"year out of range": {GenesisHash, Draft{Type: "answer", ID: "a", CreatedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), Payload: map[string]string{}}, ErrInvalidRecord},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Seal(tc.prev, tc.draft)
			if err == nil {
				t.Fatal("expected an error")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAppendLinksEachRecordToThePreviousOne(t *testing.T) {
	records := chain(t, 3)
	if records[0].PrevHash != GenesisHash {
		t.Fatalf("first prev_hash = %s", records[0].PrevHash)
	}
	for i := 1; i < len(records); i++ {
		if records[i].PrevHash != records[i-1].RecordHash {
			t.Fatalf("record %d does not point to record %d", i, i-1)
		}
	}
	if err := Verify(records); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	cases := map[string]struct {
		tamper    func([]Record) []Record
		wantErr   error
		wantIndex int
	}{
		"edited payload field": {
			tamper: func(r []Record) []Record {
				r[1].Payload = json.RawMessage(`{"event_id":"ev_0042","question_id":"q_0007","value":"sold"}`)
				return r
			},
			wantErr: ErrHashMismatch, wantIndex: 1,
		},
		"edited envelope field": {
			tamper:  func(r []Record) []Record { r[2].CreatedAt = "2026-12-09T12:00:00Z"; return r },
			wantErr: ErrHashMismatch, wantIndex: 2,
		},
		"edited field with its hash recomputed": {
			tamper: func(r []Record) []Record {
				r[1].Payload = json.RawMessage(`{"value":"sold"}`)
				r[1].RecordHash = mustHash(t, r[1])
				return r
			},
			wantErr: ErrBrokenChain, wantIndex: 2,
		},
		"removed record": {
			tamper:  func(r []Record) []Record { return slices.Delete(r, 1, 2) },
			wantErr: ErrBrokenChain, wantIndex: 1,
		},
		"swapped records": {
			tamper:  func(r []Record) []Record { r[1], r[2] = r[2], r[1]; return r },
			wantErr: ErrBrokenChain, wantIndex: 1,
		},
		"first record removed": {
			tamper:  func(r []Record) []Record { return r[1:] },
			wantErr: ErrBrokenChain, wantIndex: 0,
		},
		"replayed record": {
			tamper:  func(r []Record) []Record { return append(r, r[0]) },
			wantErr: ErrDuplicateID, wantIndex: 4,
		},
		"wrong schema version": {
			tamper:  func(r []Record) []Record { r[0].SchemaVersion = "chaintax/2"; return r },
			wantErr: ErrInvalidRecord, wantIndex: 0,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			records := tc.tamper(chain(t, 4))
			err := Verify(records)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			var verifyErr *VerifyError
			if !errors.As(err, &verifyErr) || verifyErr.Index != tc.wantIndex {
				t.Fatalf("error = %v, want index %d", err, tc.wantIndex)
			}
		})
	}
}

func TestVerifyAcceptsEmptyChain(t *testing.T) {
	if err := Verify(nil); err != nil {
		t.Fatal(err)
	}
}

func TestAppendRefusesDuplicateIDs(t *testing.T) {
	ledger, err := Open(context.Background(), &MemoryStore{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Append(context.Background(), answerDraft("ans_0001")); err != nil {
		t.Fatal(err)
	}
	head := ledger.Head()
	if _, err := ledger.Append(context.Background(), answerDraft("ans_0001")); !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("error = %v, want ErrDuplicateID", err)
	}
	if ledger.Head() != head || ledger.Len() != 1 {
		t.Fatal("a refused record changed the ledger")
	}
}

func TestOpenResumesTheChain(t *testing.T) {
	store := &MemoryStore{}
	first, err := Open(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if first.Head() != GenesisHash {
		t.Fatalf("empty head = %s", first.Head())
	}
	record, err := first.Append(context.Background(), answerDraft("ans_0001"))
	if err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Head() != record.RecordHash || reopened.Len() != 1 {
		t.Fatalf("head = %s len = %d", reopened.Head(), reopened.Len())
	}
	next, err := reopened.Append(context.Background(), answerDraft("ans_0002"))
	if err != nil {
		t.Fatal(err)
	}
	if next.PrevHash != record.RecordHash {
		t.Fatal("reopened ledger did not continue the chain")
	}
	if _, err := reopened.Append(context.Background(), answerDraft("ans_0001")); !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("id from before reopening: error = %v, want ErrDuplicateID", err)
	}
}

func TestOpenFailsClosedOnATamperedStore(t *testing.T) {
	store := &MemoryStore{}
	ledger, err := Open(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ans_0001", "ans_0002"} {
		if _, err := ledger.Append(context.Background(), answerDraft(id)); err != nil {
			t.Fatal(err)
		}
	}
	store.records[0].Payload = json.RawMessage(`{"value":"sold"}`)

	if _, err := Open(context.Background(), store); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("error = %v, want ErrHashMismatch", err)
	}
}

func TestMemoryStoreCopiesRecords(t *testing.T) {
	store := &MemoryStore{}
	ledger, err := Open(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	record, err := ledger.Append(context.Background(), answerDraft("ans_0001"))
	if err != nil {
		t.Fatal(err)
	}
	record.Payload[2] = 'X'
	loaded, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	loaded[0].Payload[2] = 'Y'
	if err := Verify(store.records); err != nil {
		t.Fatalf("a caller edited the stored record: %v", err)
	}
}

func TestAppendIsSafeForConcurrentUse(t *testing.T) {
	ledger, err := Open(context.Background(), &MemoryStore{})
	if err != nil {
		t.Fatal(err)
	}
	const writers = 16
	var wait sync.WaitGroup
	for i := range writers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if _, err := ledger.Append(context.Background(), answerDraft(fmt.Sprintf("ans_%04d", i))); err != nil {
				t.Error(err)
			}
		}()
	}
	wait.Wait()
	records, err := ledger.store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != writers {
		t.Fatalf("records = %d, want %d", len(records), writers)
	}
	if err := Verify(records); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRequiresAStore(t *testing.T) {
	if _, err := Open(context.Background(), nil); err == nil {
		t.Fatal("expected an error")
	}
}

func mustHash(t *testing.T, record Record) string {
	t.Helper()
	hash, err := record.ComputeHash()
	if err != nil {
		t.Fatal(err)
	}
	return hash
}
