package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"chaintax/api/internal/events"
	"chaintax/api/internal/httpapi"
	"chaintax/api/internal/solana"
)

// recordedDir holds the real Devnet history of the demo wallet, once the owner
// has made it and capture-fixtures has recorded it.
const recordedDir = "../../testdata/devnet-demo"

// TestRecordedDevnetFixtures is the test against the real demo wallet. It
// skips, loudly, while the fixtures do not exist: until then nothing here has
// been verified against real Devnet activity, and it must not read as if it
// had been.
func TestRecordedDevnetFixtures(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(recordedDir, "manifest.json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("NOT VERIFIED: no real Devnet fixtures at api/testdata/devnet-demo yet; they exist only after the owner runs the demo-wallet transactions and capture-fixtures (docs/demo-wallet-runbook.md)")
	}
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Schema != manifestSchema || m.Network != solana.NetworkDevnet {
		t.Fatalf("manifest is %q on %q", m.Schema, m.Network)
	}
	for _, name := range allScenarios {
		if len(m.Scenarios[name]) == 0 {
			t.Errorf("the recorded history has no %s scenario", name)
		}
	}
	for _, file := range append(append([]manifestFile{}, m.Pages...), m.Raw...) {
		body, err := os.ReadFile(filepath.Join(recordedDir, file.File))
		if err != nil || sha(body) != file.SHA256 {
			t.Fatalf("%s does not match the manifest: %v", file.File, err)
		}
		if err := rejectSecrets(body); err != nil {
			t.Fatalf("%s: %v", file.File, err)
		}
	}
	store, err := solana.OpenFileStore(filepath.Join(recordedDir, "raw"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range m.Pages {
		body, _ := os.ReadFile(filepath.Join(recordedDir, file.File))
		if report := httpapi.ReplayPage(context.Background(), body, store, events.NewEngine()); report.Outcome() != httpapi.OutcomeMatches {
			t.Errorf("%s does not replay: %+v", file.File, report.Findings)
		}
	}
}
