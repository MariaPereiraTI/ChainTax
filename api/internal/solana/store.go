package solana

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// ErrNotFound reports a missing raw entry.
var ErrNotFound = errors.New("raw store: not found")

// RawStore keeps the exact RPC bytes so responses can be audited later.
type RawStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
}

// FileStore stores raw responses in a directory, one file per key.
type FileStore struct {
	dir string
	mu  sync.Mutex
}

// NewFileStore creates dir when needed and returns a store rooted there.
func NewFileStore(dir string) (*FileStore, error) {
	if dir == "" {
		return nil, errors.New("raw store: empty directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create raw store: %w", err)
	}
	return &FileStore{dir: dir}, nil
}

// OpenFileStore opens a store that already exists, without creating anything.
// Tools that only read, such as the replay, use it so a mistyped directory is
// an error and not a new empty store.
func OpenFileStore(dir string) (*FileStore, error) {
	if dir == "" {
		return nil, errors.New("raw store: empty directory")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("open raw store: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("open raw store: not a directory")
	}
	return &FileStore{dir: dir}, nil
}

// Put writes data atomically; an existing key is left untouched because keys
// are content hashes.
func (s *FileStore) Put(ctx context.Context, key string, data []byte) error {
	if err := validateStoreKey(key); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	path := filepath.Join(s.dir, key+".json")
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat raw %s: %w", key, err)
	}

	tmp, err := os.CreateTemp(s.dir, ".raw-*")
	if err != nil {
		return fmt.Errorf("create raw temp: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write raw %s: %w", key, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync raw %s: %w", key, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close raw %s: %w", key, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		// Another process may have stored the same content hash first.
		if _, statErr := os.Stat(path); statErr == nil {
			return nil
		}
		return fmt.Errorf("rename raw %s: %w", key, err)
	}
	return nil
}

// Get returns the stored bytes.
func (s *FileStore) Get(ctx context.Context, key string) ([]byte, error) {
	if err := validateStoreKey(key); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(s.dir, key+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	if err != nil {
		return nil, fmt.Errorf("read raw %s: %w", key, err)
	}
	return data, nil
}

// SHA256Hex returns the lowercase hex digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validateStoreKey(key string) error {
	if key == "" || len(key) > 128 {
		return errors.New("raw store: invalid key length")
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		valid := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
		if !valid {
			return fmt.Errorf("raw store: invalid key character at %d", i)
		}
	}
	return nil
}
