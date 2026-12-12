package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"chaintax/api/internal/bundle"
	"chaintax/api/internal/solana"
)

const (
	realTransfer  = "3VbbHgZqBRf1Uo4PKcGtF9sNmfQiJ2LD8UGw9Pfk6hnRy7pNfxXuoiyZqVoCxRbpfV9gdB9mi2CxEUkeyw1HsdWV"
	realAnchorTx  = "wEp6owcyvnEmWhMJk2h2doo1SNE6kSZ3uVoqwTNcrkyjpLs7yAMGBK5PbQrnU82bbsCq2W4xEC3NG9Nkaf5g1hZ"
	realAnchorMem = "scb1:75f53bac4a6720a9d1298049ab06987eea65cd927f3e934f16e3401b09a008de:dec_agent-demo_agt-1796845928-1"
	anchorSlot    = 531294328
	demoWallet    = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"
)

type anchorFetcher struct{ signer string }

func (f anchorFetcher) FetchTransaction(_ context.Context, signature string) (solana.TransactionRecord, error) {
	memo, _ := json.Marshal(realAnchorMem)
	return solana.TransactionRecord{Signature: signature, Slot: anchorSlot, Transaction: &solana.TransactionResult{
		Transaction: solana.Transaction{Message: solana.Message{
			AccountKeys:  []solana.AccountKey{{Pubkey: f.signer, Signer: true, Writable: true}},
			Instructions: []solana.Instruction{{ProgramID: bundle.MemoProgramID, Program: "spl-memo", Parsed: memo}},
		}},
		Meta: &solana.Meta{Err: json.RawMessage("null")},
	}}, nil
}

func writePage(t *testing.T, network string, transactions ...map[string]any) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"address": demoWallet, "network": network, "transactions": transactions})
	path := filepath.Join(t.TempDir(), "page.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func proofOf(t *testing.T, fetcher bundle.Fetcher, args ...string) (int, pagedReport, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr, func() (bundle.Fetcher, error) { return fetcher, nil })
	var report pagedReport
	if stdout.Len() > 0 {
		if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
			t.Fatalf("stdout is not a report: %s", stdout.String())
		}
	}
	return code, report, stderr.String()
}

func level(report pagedReport) string {
	if len(report.Proof) != 1 {
		return "no entry"
	}
	return report.Proof[0].ProofLevel
}

// Proven needs the three things together: the anchor on chain, a confirmed
// transfer, and that transfer in the wallet's own history.
func TestAnOperationIsProvenOnlyWithTheWholeChain(t *testing.T) {
	reached := map[string]any{"signature": realTransfer, "succeeded": true}
	good := anchorFetcher{signer: realGateway}
	args := func(page string, extra ...string) []string {
		return append(append([]string{"-gateway", realGateway, "-page", page}, extra...), fixture)
	}

	// All of it: online, confirmed, in the history, same network.
	code, report, stderr := proofOf(t, good, args(writePage(t, "devnet", reached), "-online")...)
	if code != exitVerified || level(report) != bundle.ProofProven || report.Wallet != demoWallet || report.Network != "devnet" {
		t.Fatalf("exit %d level %q: %s %+v", code, level(report), stderr, report)
	}
	if report.Proof[0].TransferSignature != realTransfer {
		t.Fatalf("the entry does not name the transfer: %+v", report.Proof[0])
	}

	cases := map[string]struct {
		fetcher bundle.Fetcher
		page    string
		extra   []string
	}{
		"offline, whatever the page says":    {good, writePage(t, "devnet", reached), nil},
		"the transfer is not in the history": {good, writePage(t, "devnet", map[string]any{"signature": "another", "succeeded": true}), []string{"-online"}},
		"the transfer failed in the history": {good, writePage(t, "devnet", map[string]any{"signature": realTransfer, "succeeded": false}), []string{"-online"}},
		"the page is of another network":     {good, writePage(t, "mainnet-beta", reached), []string{"-online"}},
		"the anchor is not on chain":         {anchorFetcher{signer: "EtL26XkcPoTDtACgA7BYABFXqumUY2eLtxFQSScZDMTM"}, writePage(t, "devnet", reached), []string{"-online"}},
		"an empty page":                      {good, writePage(t, "devnet"), []string{"-online"}},
	}
	for name, tc := range cases {
		_, report, _ := proofOf(t, tc.fetcher, args(tc.page, tc.extra...)...)
		if got := level(report); got != bundle.ProofReference {
			t.Errorf("%s: level %q, want %q", name, got, bundle.ProofReference)
		}
	}
}

func TestThePageIsOptionalAndLeavesTheOutputAlone(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"-gateway", realGateway, fixture}, &stdout, &stderr, noFetcher); code != exitVerified {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	var generic map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &generic); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"proof", "wallet", "network"} {
		if _, present := generic[field]; present {
			t.Errorf("%q appeared without -page", field)
		}
	}
}

func TestABadPageStopsEverything(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"hello":"world"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"not a page": bad, "missing": filepath.Join(t.TempDir(), "none.json")} {
		if code, _, stderr := proofOf(t, anchorFetcher{}, "-gateway", realGateway, "-page", path, fixture); code != exitUnverifiable || stderr == "" {
			t.Errorf("%s: exit %d, stderr %q", name, code, stderr)
		}
	}
}
