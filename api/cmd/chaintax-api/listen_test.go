package main

import (
	"bytes"
	"log/slog"
	"testing"
)

func TestRunDoesNotSayItIsListeningWhenThePortCannotBeOpened(t *testing.T) {
	t.Setenv("CHAINTAX_SOLANA_RPC_URL", "http://127.0.0.1:1")
	t.Setenv("CHAINTAX_RAW_STORE_DIR", t.TempDir())
	t.Setenv("COINGECKO_API_KEY", "")
	t.Setenv("PORT", "not-a-port")
	logs := &bytes.Buffer{}

	err := run(slog.New(slog.NewJSONHandler(logs, nil)))

	if err == nil {
		t.Fatal("an invalid port must stop the server")
	}
	// A host reads this log to decide whether the service is up.
	if bytes.Contains(logs.Bytes(), []byte("listening")) {
		t.Fatalf("the log claims the server is listening: %s", logs.String())
	}
}
