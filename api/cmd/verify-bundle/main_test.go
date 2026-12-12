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

// fixtureGateway is the key the synthetic bundle says it was signed with, read
// from the file so the test and the fixture cannot drift apart.
func fixtureGateway(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		GatewayPubkey string `json:"gateway_pubkey"`
	}
	if err := json.Unmarshal(content, &parsed); err != nil || parsed.GatewayPubkey == "" {
		t.Fatalf("fixture has no gateway_pubkey: %v", err)
	}
	return parsed.GatewayPubkey
}

// otherKey is a valid Solana public key that is not the fixture's gateway.
const otherKey = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"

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
	code, result, _ := runVerify(t, "-gateway", fixtureGateway(t), fixture)
	if code != exitVerified || result.Status != bundle.StatusVerified || result.TransferSignature == "" {
		t.Fatalf("exit = %d, result = %+v", code, result)
	}
}

func TestTamperedBundleExitsOne(t *testing.T) {
	path := writeEdited(t, func(s string) string { return strings.Replace(s, `"price_usd": "142.37"`, `"price_usd": "150"`, 1) })
	code, result, _ := runVerify(t, "-gateway", fixtureGateway(t), path)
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

func TestTheTrustedKeyCanComeFromTheEnvironment(t *testing.T) {
	t.Setenv("CHAINTAX_GATEWAY_PUBKEY", fixtureGateway(t))
	if code, result, _ := runVerify(t, fixture); code != exitVerified || result.Status != bundle.StatusVerified {
		t.Fatalf("exit = %d, result = %+v", code, result)
	}
}

func TestTheFlagWinsOverTheEnvironment(t *testing.T) {
	t.Setenv("CHAINTAX_GATEWAY_PUBKEY", fixtureGateway(t))
	code, result, _ := runVerify(t, "-gateway", otherKey, fixture)
	if code != exitDoesNotVerify || result.Reason != bundle.ReasonUntrustedSigner {
		t.Fatalf("exit = %d, result = %+v", code, result)
	}
}

func TestABundleFromAnotherKeyExitsOne(t *testing.T) {
	code, result, _ := runVerify(t, "-gateway", otherKey, fixture)
	if code != exitDoesNotVerify || result.Reason != bundle.ReasonUntrustedSigner {
		t.Fatalf("exit = %d, result = %+v", code, result)
	}
}

func TestWithoutATrustedKeyNothingIsVerified(t *testing.T) {
	t.Setenv("CHAINTAX_GATEWAY_PUBKEY", "")
	code, result, _ := runVerify(t, fixture)
	if code != exitUnverifiable || result.Status == bundle.StatusVerified || result.Reason != bundle.ReasonNoTrustedGateway {
		t.Fatalf("exit = %d, result = %+v", code, result)
	}
}
