package solana

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// demoWallet is docs/demo-wallet.json. testdata/devnet_demo holds the devnet
// RPC answers for it, recorded byte for byte on 2026-12-11 with the parameters
// the reader sends: two receipts of 5 SOL from the faucet.
const (
	demoWallet     = "3jpeiA5Lws9cmnUeTh9DnuHomBk8KGdAtqL1sdQ6oBb3"
	demoFixtureDir = "testdata/devnet_demo"
)

// demoSignatures are the recorded signatures, newest first, with their file.
var demoSignatures = []struct {
	signature string
	slot      uint64
	file      string
}{
	{"4XBFtkrNAV7XLcJuq7HQspHbUq3n1x8bvP7GcQDoN1YXmxKfHqeheSFeAf54LNWzEZZzrAjSPurCdNNY24VwGaE1", 532074261, "transaction_0.json"},
	{"3WiH9LgnAtPdi647vn36RMwe3oHWMsuxDgedaKrkiieHWYtTKcLbEcpTU9SaUy4SFUfiaF2HajjoDdVxST4MJuNi", 532074223, "transaction_1.json"},
}

func readDemoFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(demoFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// recordedResult is the result field of a recorded answer, as the client
// returns it.
func recordedResult(t *testing.T, name string) []byte {
	t.Helper()
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(readDemoFixture(t, name), &envelope); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return envelope.Result
}

// demoNode answers every call with the recorded bytes.
func demoNode(t *testing.T) http.HandlerFunc {
	files := map[string]string{}
	for _, entry := range demoSignatures {
		files[entry.signature] = entry.file
	}
	return func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		var name string
		switch request.Method {
		case "getSignaturesForAddress":
			name = "signatures.json"
		case "getTransaction":
			name = files[decodeParams[string](t, request, 0)]
		case "getTokenAccountsByOwner":
			name = "token_accounts_token.json"
			if decodeParams[map[string]string](t, request, 1)["programId"] == Token2022ProgramID {
				name = "token_accounts_token2022.json"
			}
		}
		if name == "" {
			t.Errorf("unexpected call %s", request.Method)
			http.Error(w, "unexpected call", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(readDemoFixture(t, name)); err != nil {
			t.Errorf("write %s: %v", name, err)
		}
	}
}

func TestDemoWalletRecordedHistory(t *testing.T) {
	reader := newRawTestReader(t, demoNode(t), 5*time.Second, DefaultWorkers)
	address, err := ParseAddress(demoWallet)
	if err != nil {
		t.Fatal(err)
	}

	result, err := reader.Query(context.Background(), address, QueryOptions{Limit: MaxTransactionsPerQuery})
	if err != nil {
		t.Fatal(err)
	}
	if result.Next != nil || result.Coverage.Truncated || result.Coverage.FetchedCount != len(demoSignatures) ||
		result.Coverage.UnavailableCount != 0 || result.Coverage.FailedDecodeCount != 0 {
		t.Fatalf("coverage = %+v, next = %+v", result.Coverage, result.Next)
	}
	if len(result.Transactions) != len(demoSignatures) {
		t.Fatalf("transactions = %d, want %d", len(result.Transactions), len(demoSignatures))
	}
	for i, want := range demoSignatures {
		got := result.Transactions[i]
		if got.Signature != want.signature || got.Slot != want.slot || got.Transaction == nil || got.BlockTime == nil {
			t.Fatalf("transaction %d = %+v", i, got)
		}
		if got.RawSHA256 != SHA256Hex(recordedResult(t, want.file)) {
			t.Fatalf("transaction %d: raw hash is not the hash of the recorded result", i)
		}
	}
}

func TestDemoWalletImportedTwiceHasNoDuplicates(t *testing.T) {
	reader := newRawTestReader(t, demoNode(t), 5*time.Second, DefaultWorkers)
	address, err := ParseAddress(demoWallet)
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]string{}
	for range 2 {
		result, err := reader.Query(context.Background(), address, QueryOptions{Limit: MaxTransactionsPerQuery})
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range result.Transactions {
			if hash, ok := seen[record.Signature]; ok && hash != record.RawSHA256 {
				t.Fatalf("%s: raw hash changed between imports", record.Signature)
			}
			seen[record.Signature] = record.RawSHA256
		}
	}
	if len(seen) != len(demoSignatures) {
		t.Fatalf("signatures = %d, want %d", len(seen), len(demoSignatures))
	}
}
