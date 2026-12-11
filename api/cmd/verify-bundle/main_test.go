package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chaintax/api/internal/bundle"
)

const fixture = "../../internal/bundle/testdata/synthetic_bundle.json"

func noFetcher() (bundle.Fetcher, error) { return nil, errors.New("no rpc in tests") }

func runVerify(t *testing.T, args ...string) (int, bundle.Result, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr, noFetcher)
	var result bundle.Result
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
			t.Fatalf("stdout is not a result: %s", stdout.String())
		}
	}
	return code, result, stderr.String()
}

func writeEdited(t *testing.T, edit func(string) string) string {
	t.Helper()
	content, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bundle.json")
	if err := os.WriteFile(path, []byte(edit(string(content))), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifiedBundle(t *testing.T) {
	code, result, _ := runVerify(t, fixture)
	if code != exitVerified || result.Status != bundle.StatusVerified || result.TransferSignature == "" {
		t.Fatalf("exit = %d, result = %+v", code, result)
	}
}

func TestTamperedBundleExitsOne(t *testing.T) {
	path := writeEdited(t, func(s string) string { return strings.Replace(s, `"price_usd": "142.37"`, `"price_usd": "150"`, 1) })
	code, result, _ := runVerify(t, path)
	if code != exitDoesNotVerify || result.Reason != bundle.ReasonHashMismatch || result.DecisionID == "" {
		t.Fatalf("exit = %d, result = %+v", code, result)
	}
}

func TestUnverifiableBundleExitsTwo(t *testing.T) {
	cases := map[string][]string{
		"usage":          nil,
		"missing file":   {filepath.Join(t.TempDir(), "missing.json")},
		"malformed":      {writeEdited(t, func(string) string { return "not json" })},
		"unknown format": {writeEdited(t, func(s string) string { return strings.Replace(s, "scb-evidence/1", "scb-evidence/2", 1) })},
		"online, no rpc": {"-online", fixture},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if code, _, _ := runVerify(t, args...); code != exitUnverifiable {
				t.Fatalf("exit = %d, want %d", code, exitUnverifiable)
			}
		})
	}
}
