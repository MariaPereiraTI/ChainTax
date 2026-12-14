package ledger

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"

	"chaintax/api/internal/jcs"
)

const (
	// FileMode keeps the ledger readable by its owner only.
	FileMode fs.FileMode = 0o600
	// MaxRecordBytes bounds one line of the ledger file.
	MaxRecordBytes = 1 << 20
	// groupOtherPermissions are the bits a ledger file must not have.
	groupOtherPermissions fs.FileMode = 0o077
)

var (
	// ErrInsecureFile reports a ledger file readable or writable by others.
	ErrInsecureFile = errors.New("ledger: file permissions are wider than 0600")
	// ErrTruncatedFile reports a last line without its newline, left by a
	// write that did not finish.
	ErrTruncatedFile = errors.New("ledger: last record is incomplete")
)

// FileStore keeps one canonical record per line in a file opened for
// appending only.
type FileStore struct {
	path string
}

// NewFileStore uses path, creating it with mode 0600 when missing. An
// existing file with wider permissions is refused.
func NewFileStore(path string) (*FileStore, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, FileMode)
	if err != nil {
		return nil, fmt.Errorf("open ledger file: %w", err)
	}
	info, statErr := file.Stat()
	if closeErr := file.Close(); closeErr != nil {
		return nil, fmt.Errorf("close ledger file: %w", closeErr)
	}
	if statErr != nil {
		return nil, fmt.Errorf("stat ledger file: %w", statErr)
	}
	if err := checkPermissions(info.Mode()); err != nil {
		return nil, err
	}
	return &FileStore{path: path}, nil
}

// checkPermissions enforces 0600 where the file system has Unix permission
// bits. Windows reports a fixed mode that says nothing about access.
func checkPermissions(mode fs.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if mode.Perm()&groupOtherPermissions != 0 {
		return fmt.Errorf("%w: %v", ErrInsecureFile, mode.Perm())
	}
	return nil
}

// Load reads every record in file order. It decodes strictly and fails on
// an incomplete last line instead of dropping it.
func (s *FileStore) Load(ctx context.Context) ([]Record, error) {
	return ReadFile(ctx, s.path)
}

// ReadFile reads a ledger file without creating or changing it, for
// verification.
func ReadFile(ctx context.Context, path string) (records []Record, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open ledger file: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			records, err = nil, fmt.Errorf("close ledger file: %w", closeErr)
		}
	}()

	reader := bufio.NewReaderSize(file, MaxRecordBytes)
	for lineNumber := 1; ; lineNumber++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, io.EOF) {
			if len(line) > 0 {
				return nil, fmt.Errorf("%w: line %d", ErrTruncatedFile, lineNumber)
			}
			return records, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read ledger line %d: %w", lineNumber, err)
		}
		record, err := decodeLine(bytes.TrimSuffix(line, []byte("\n")))
		if err != nil {
			return nil, fmt.Errorf("read ledger line %d: %w", lineNumber, err)
		}
		records = append(records, record)
	}
}

func decodeLine(line []byte) (Record, error) {
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	var record Record
	if err := decoder.Decode(&record); err != nil {
		return Record{}, fmt.Errorf("%w: %v", ErrInvalidRecord, err)
	}
	if decoder.More() {
		return Record{}, fmt.Errorf("%w: data after the record", ErrInvalidRecord)
	}
	return record, nil
}

// Append writes record as one canonical line and syncs it to disk.
func (s *FileStore) Append(ctx context.Context, record Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	line, err := jcs.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode record %s: %w", record.ID, err)
	}
	if len(line) >= MaxRecordBytes {
		return fmt.Errorf("encode record %s: %w: %d bytes", record.ID, ErrInvalidRecord, len(line))
	}

	file, err := os.OpenFile(s.path, os.O_APPEND|os.O_WRONLY, FileMode)
	if err != nil {
		return fmt.Errorf("open ledger file: %w", err)
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		return errors.Join(fmt.Errorf("write record %s: %w", record.ID, err), file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(fmt.Errorf("sync record %s: %w", record.ID, err), file.Close())
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close ledger file: %w", err)
	}
	return nil
}
