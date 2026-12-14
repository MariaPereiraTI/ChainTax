package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chaintax/api/internal/ledger"
)

func writeLedger(t *testing.T, ids ...string) (string, []ledger.Record) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	store, err := ledger.NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	book, err := ledger.Open(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	var records []ledger.Record
	for _, id := range ids {
		record, err := book.Append(context.Background(), ledger.Draft{
			Type:      "answer",
			ID:        id,
			CreatedAt: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC),
			Payload:   map[string]string{"value": "own_wallet"},
		})
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	return path, records
}

func runVerify(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVerifiedLedgerPrintsTheHead(t *testing.T) {
	path, records := writeLedger(t, "ans_0001", "ans_0002")
	code, stdout, _ := runVerify(t, path)
	if code != exitVerified {
		t.Fatalf("exit = %d, stdout %s", code, stdout)
	}
	if want := "verified: 2 records, head " + records[1].RecordHash + "\n"; stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestEmptyLedgerVerifies(t *testing.T) {
	path, _ := writeLedger(t)
	if code, stdout, _ := runVerify(t, path); code != exitVerified || !strings.Contains(stdout, ledger.GenesisHash) {
		t.Fatalf("exit = %d, stdout %s", code, stdout)
	}
}

func TestTamperedLedgerIsAMismatch(t *testing.T) {
	path, _ := writeLedger(t, "ans_0001", "ans_0002")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(content), "own_wallet", "sold", 1)
	if err := os.WriteFile(path, []byte(edited), ledger.FileMode); err != nil {
		t.Fatal(err)
	}

	code, stdout, _ := runVerify(t, path)
	if code != exitMismatch {
		t.Fatalf("exit = %d, want %d", code, exitMismatch)
	}
	if !strings.HasPrefix(stdout, "mismatch: record 1 (ans_0001)") {
		t.Fatalf("stdout = %q", stdout)
	}
	if strings.Contains(stdout, "sold") {
		t.Fatal("the payload was printed")
	}
}

func TestUnreadableLedgerCannotBeVerified(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.jsonl")
	if code, _, _ := runVerify(t, missing); code != exitUnverified {
		t.Fatalf("missing file: exit = %d, want %d", code, exitUnverified)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("verifying created the file")
	}

	truncated, _ := writeLedger(t, "ans_0001")
	content, err := os.ReadFile(truncated)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(truncated, bytes.TrimSuffix(content, []byte("\n")), ledger.FileMode); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runVerify(t, truncated); code != exitUnverified || !strings.Contains(stderr, "incomplete") {
		t.Fatalf("truncated file: exit = %d, stderr %s", code, stderr)
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"a", "b"}} {
		if code, _, stderr := runVerify(t, args...); code != exitUnverified || !strings.Contains(stderr, "usage") {
			t.Fatalf("args %v: exit = %d, stderr %s", args, code, stderr)
		}
	}
}
