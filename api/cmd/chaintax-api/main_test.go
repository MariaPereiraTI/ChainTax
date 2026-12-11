package main

import (
	"bytes"
	"log/slog"
	"testing"
)

func TestPoolPricesAreOffUnlessAskedFor(t *testing.T) {
	cases := map[string]bool{
		"":      false,
		"1":     true,
		"true":  true,
		"TRUE":  true,
		"0":     false,
		"false": false,
		// A value that is not a boolean must not turn the feature on.
		"yes":     false,
		"enabled": false,
		" 1 ":     true,
	}
	for value, want := range cases {
		t.Run("value="+value, func(t *testing.T) {
			t.Setenv("CHAINTAX_POOL_PRICES", value)
			logs := &bytes.Buffer{}

			got := poolPricesFromEnv(slog.New(slog.NewTextHandler(logs, nil)))

			if got != want {
				t.Fatalf("poolPricesFromEnv(%q) = %v, want %v", value, got, want)
			}
		})
	}
}

func TestPoolPricesWarnOnAnInvalidValue(t *testing.T) {
	t.Setenv("CHAINTAX_POOL_PRICES", "maybe")
	logs := &bytes.Buffer{}

	poolPricesFromEnv(slog.New(slog.NewTextHandler(logs, nil)))

	if !bytes.Contains(logs.Bytes(), []byte("invalid CHAINTAX_POOL_PRICES")) {
		t.Fatalf("no warning in %q", logs.String())
	}
}
