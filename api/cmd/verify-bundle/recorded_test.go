package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chaintax/api/internal/bundle"
	"chaintax/api/internal/solana"
)

// The recorded run of #044: a Circuit Breaker transfer to the demo wallet, the
// bundle `cbctl export` wrote for it, the anchor transaction it was checked
// against, and the demo wallet's page that holds the transfer. All of it is
// real Devnet data. The anchor transaction is replayed through a fake fetcher,
// so the proof is reproducible without the network.
const (
	recordedBundle = "../../testdata/devnet-demo-cb/bundle.json"
	recordedAnchor = "../../testdata/devnet-demo-cb/anchor-transaction.json"
	recordedResult = "../../testdata/devnet-demo-cb/online-result.json"
	recordedPage   = "../../testdata/devnet-demo/pages/page-001.json"

	recordedWallet   = "3iFKAQv2iiFH9u16qxqs9gaQmJz1pHBeMSc94GbyfVKe"
	recordedTransfer = "5RANzouWfFi88aPfr2dGcsj2T5PKfbtvXEgTNoWhwEwJNFMWHQhKpPuUsoR1pzgnZEihvzGSmFKRUsYQD7QC6kMT"
)

type recordedFetcher struct{ record solana.TransactionRecord }

func (f recordedFetcher) FetchTransaction(context.Context, string) (solana.TransactionRecord, error) {
	return f.record, nil
}

func loadRecordedFetcher(t *testing.T) recordedFetcher {
	t.Helper()
	raw, err := os.ReadFile(recordedAnchor)
	if err != nil {
		t.Fatal(err)
	}
	var parsed solana.TransactionResult
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	return recordedFetcher{solana.TransactionRecord{Signature: parsed.Transaction.Signatures[0], Slot: parsed.Slot, Transaction: &parsed}}
}

func runRecorded(t *testing.T, page string, extra ...string) (int, pagedReport) {
	t.Helper()
	fetcher := loadRecordedFetcher(t)
	args := append(append([]string{"-gateway", realGateway, "-page", page}, extra...), recordedBundle)
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr, func() (bundle.Fetcher, error) { return fetcher, nil })
	var report pagedReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("not a report (exit %d): %s %s", code, stdout.String(), stderr.String())
	}
	return code, report
}

func TestTheRecordedTransferIsProvenFromRealDevnetData(t *testing.T) {
	code, report := runRecorded(t, recordedPage, "-online")
	if code != exitVerified {
		t.Fatalf("exit %d: %+v", code, report.Results)
	}
	result := report.Results[0]
	if result.Status != bundle.StatusVerified || !result.Online || result.TransferStatus != bundle.TransferConfirmed ||
		result.Cluster != "devnet" || result.TransferSignature != recordedTransfer {
		t.Fatalf("result = %+v", result)
	}
	if report.Wallet != recordedWallet || report.Network != "devnet" || len(report.Proof) != 1 || report.Proof[0].ProofLevel != bundle.ProofProven {
		t.Fatalf("proof = %+v for %s on %s", report.Proof, report.Wallet, report.Network)
	}
}

func TestTheSameRecordedBundleIsNotProvenOfflineOrFromAnotherHistory(t *testing.T) {
	if _, report := runRecorded(t, recordedPage); report.Proof[0].ProofLevel != bundle.ProofReference {
		t.Fatalf("offline: %q", report.Proof[0].ProofLevel)
	}
	// The same page without the transfer: the wallet never received it.
	page, err := os.ReadFile(recordedPage)
	if err != nil {
		t.Fatal(err)
	}
	other := strings.ReplaceAll(string(page), recordedTransfer, strings.Repeat("1", 87))
	path := filepath.Join(t.TempDir(), "page.json")
	if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, report := runRecorded(t, path, "-online"); report.Proof[0].ProofLevel != bundle.ProofReference {
		t.Fatalf("a history without the transfer: %q", report.Proof[0].ProofLevel)
	}
	// Another gateway key than the one the bundle names: nothing verifies.
	fetcher := loadRecordedFetcher(t)
	var stdout, stderr bytes.Buffer
	run(context.Background(), []string{"-online", "-gateway", otherKey, "-page", recordedPage, recordedBundle}, &stdout, &stderr,
		func() (bundle.Fetcher, error) { return fetcher, nil })
	var report pagedReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Proof[0].ProofLevel != bundle.ProofReference {
		t.Fatalf("an untrusted gateway: %q", report.Proof[0].ProofLevel)
	}
}

// The result saved on the day is a record of that run, not a proof: it is only
// checked to agree with what the data above gives today.
func TestTheSavedOnlineResultAgreesWithTheRecordedData(t *testing.T) {
	raw, err := os.ReadFile(recordedResult)
	if err != nil {
		t.Fatal(err)
	}
	var saved pagedReport
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Wallet != recordedWallet || len(saved.Proof) != 1 || saved.Proof[0].TransferSignature != recordedTransfer || saved.Proof[0].ProofLevel != bundle.ProofProven {
		t.Fatalf("saved result: %+v", saved.Proof)
	}
	_, now := runRecorded(t, recordedPage, "-online")
	if now.Proof[0] != saved.Proof[0] {
		t.Fatalf("saved %+v, now %+v", saved.Proof[0], now.Proof[0])
	}
}
