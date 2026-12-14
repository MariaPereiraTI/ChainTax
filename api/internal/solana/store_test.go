package solana

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileStorePutGet(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	data := []byte(`{"slot":1}`)
	key := SHA256Hex(data)

	if err := store.Put(ctx, key, data); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("Get = %s, want %s", got, data)
	}
}

func TestFileStoreMissingKey(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(context.Background(), strings.Repeat("a", 64)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestFileStoreRejectsInvalidKey(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "a/b", "../escape", strings.Repeat("a", 129)} {
		if err := store.Put(context.Background(), key, []byte("x")); err == nil {
			t.Fatalf("Put(%q) succeeded, want error", key)
		}
		if _, err := store.Get(context.Background(), key); err == nil {
			t.Fatalf("Get(%q) succeeded, want error", key)
		}
	}
}

func TestFileStoreHonorsContext(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := store.Put(ctx, "key", []byte("x")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Put error = %v, want context.Canceled", err)
	}
	if _, err := store.Get(ctx, "key"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Get error = %v, want context.Canceled", err)
	}
}

func TestFileStorePutIsIdempotent(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := SHA256Hex([]byte("first"))
	if err := store.Put(ctx, key, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, key, []byte("second")); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first" {
		t.Fatalf("Get = %q, want first", got)
	}
}

func TestNewFileStoreRejectsEmptyDir(t *testing.T) {
	if _, err := NewFileStore(""); err == nil {
		t.Fatal("expected error")
	}
}

func TestOpenFileStoreNeverCreatesTheDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "typo")
	if _, err := OpenFileStore(missing); err == nil {
		t.Fatal("a missing directory must be an error")
	}
	if _, err := os.Stat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("OpenFileStore created the directory: %v", err)
	}
	if _, err := OpenFileStore(""); err == nil {
		t.Fatal("an empty path must be an error")
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileStore(file); err == nil {
		t.Fatal("a file is not a store")
	}
}

func TestOpenFileStoreReadsWhatWasStored(t *testing.T) {
	dir := t.TempDir()
	writer, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"a":1}`)
	key := SHA256Hex(body)
	if err := writer.Put(context.Background(), key, body); err != nil {
		t.Fatal(err)
	}

	reader, err := OpenFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.Get(context.Background(), key)
	if err != nil || string(got) != string(body) {
		t.Fatalf("got %q, %v", got, err)
	}
}
