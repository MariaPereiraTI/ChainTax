package ledger

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"chaintax/api/internal/jcs"
)

func newFileLedger(t *testing.T) (*Ledger, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	store, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := Open(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	return ledger, path
}

func reopen(t *testing.T, path string) (*Ledger, error) {
	t.Helper()
	store, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return Open(context.Background(), store)
}

func appendAnswers(t *testing.T, ledger *Ledger, ids ...string) []Record {
	t.Helper()
	var records []Record
	for _, id := range ids {
		record, err := ledger.Append(context.Background(), answerDraft(id))
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	return records
}

func TestFileStoreWritesOneCanonicalLinePerRecord(t *testing.T) {
	ledger, path := newFileLedger(t)
	records := appendAnswers(t, ledger, "ans_0001", "ans_0002")

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	for _, record := range records {
		line, err := jcs.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		want.Write(line)
		want.WriteByte('\n')
	}
	if !bytes.Equal(content, want.Bytes()) {
		t.Fatalf("file =\n%s\nwant\n%s", content, want.Bytes())
	}
}

func TestFileStoreReopensAndContinuesTheChain(t *testing.T) {
	ledger, path := newFileLedger(t)
	first := appendAnswers(t, ledger, "ans_0001")[0]

	reopened, err := reopen(t, path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Head() != first.RecordHash {
		t.Fatalf("head = %s, want %s", reopened.Head(), first.RecordHash)
	}
	second := appendAnswers(t, reopened, "ans_0002")[0]
	if second.PrevHash != first.RecordHash {
		t.Fatal("reopened file did not continue the chain")
	}
}

func TestFileStoreFailsClosedOnTampering(t *testing.T) {
	cases := map[string]struct {
		edit func(content string) string
		want error
	}{
		"edited value": {
			edit: func(c string) string { return strings.Replace(c, `"value":"own_wallet"`, `"value":"sold"`, 1) },
			want: ErrHashMismatch,
		},
		"removed line": {
			edit: func(c string) string {
				lines := strings.SplitAfter(c, "\n")
				return lines[0] + strings.Join(lines[2:], "")
			},
			want: ErrBrokenChain,
		},
		"incomplete last line": {
			edit: func(c string) string { return strings.TrimSuffix(c, "\n") },
			want: ErrTruncatedFile,
		},
		"garbage line": {
			edit: func(c string) string { return c + "not json\n" },
			want: ErrInvalidRecord,
		},
		"unknown field": {
			edit: func(c string) string { return strings.Replace(c, `{"created_at"`, `{"extra":1,"created_at"`, 1) },
			want: ErrInvalidRecord,
		},
		"empty line": {
			edit: func(c string) string { return c + "\n" },
			want: ErrInvalidRecord,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ledger, path := newFileLedger(t)
			appendAnswers(t, ledger, "ans_0001", "ans_0002", "ans_0003")
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.edit(string(content))), FileMode); err != nil {
				t.Fatal(err)
			}
			if _, err := reopen(t, path); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestFileStoreRefusesOversizedRecords(t *testing.T) {
	ledger, path := newFileLedger(t)
	draft := answerDraft("big")
	draft.Payload = map[string]string{"blob": strings.Repeat("x", MaxRecordBytes)}
	if _, err := ledger.Append(context.Background(), draft); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("error = %v, want ErrInvalidRecord", err)
	}
	if ledger.Len() != 0 {
		t.Fatal("a refused record changed the ledger")
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 0 {
		t.Fatalf("file changed: %v %v", info, err)
	}
}

func TestFileStoreHonorsCancellation(t *testing.T) {
	ledger, _ := newFileLedger(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ledger.Append(ctx, answerDraft("ans_0001")); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestFileStoreCreatesTheFileWithMode0600(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permission bits")
	}
	_, path := newFileLedger(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != FileMode {
		t.Fatalf("mode = %v, want %v", info.Mode().Perm(), FileMode)
	}
}

func TestFileStoreRefusesWiderPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permission bits")
	}
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(path); !errors.Is(err, ErrInsecureFile) {
		t.Fatalf("error = %v, want ErrInsecureFile", err)
	}
}

func TestCheckPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permission bits")
	}
	for mode, wantErr := range map[os.FileMode]bool{0o600: false, 0o400: false, 0o640: true, 0o604: true, 0o666: true} {
		if err := checkPermissions(mode); (err != nil) != wantErr {
			t.Fatalf("mode %v: error = %v", mode, err)
		}
	}
}
