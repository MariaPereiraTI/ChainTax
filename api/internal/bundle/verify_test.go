package bundle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"chaintax/api/internal/solana"
)

// realFixture is `cbctl export` run on samples/evidence.db of the Circuit
// Breaker: a real decision of 2026-12-09, its anchor and transfer on devnet,
// and the raw CoinGecko response.
const realFixture = "testdata/real_bundle.json"

const (
	// realGateway is the key that signed the anchors of that run.
	realGateway = "ad1sdX3pk2Nke8frtqNnjVofpJhqrW2iZcMMZyph6dw"
	// otherGateway is a valid key that did not.
	otherGateway = "EtL26XkcPoTDtACgA7BYABFXqumUY2eLtxFQSScZDMTM"

	realTransfer  = "3VbbHgZqBRf1Uo4PKcGtF9sNmfQiJ2LD8UGw9Pfk6hnRy7pNfxXuoiyZqVoCxRbpfV9gdB9mi2CxEUkeyw1HsdWV"
	realAnchorTx  = "wEp6owcyvnEmWhMJk2h2doo1SNE6kSZ3uVoqwTNcrkyjpLs7yAMGBK5PbQrnU82bbsCq2W4xEC3NG9Nkaf5g1hZ"
	realAnchorMem = "scb1:75f53bac4a6720a9d1298049ab06987eea65cd927f3e934f16e3401b09a008de:dec_agent-demo_agt-1796845928-1"
	realMint      = "So11111111111111111111111111111111111111112"
)

func loadReal(t *testing.T) File {
	t.Helper()
	raw, err := os.ReadFile(realFixture)
	if err != nil {
		t.Fatal(err)
	}
	file, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// first runs the verification of the only operation of a file.
func first(t *testing.T, file File, trusted string) Result {
	t.Helper()
	report := VerifyFile(file, trusted)
	if len(report.Results) != 1 {
		t.Fatalf("results = %+v", report.Results)
	}
	return report.Results[0]
}

// edited decodes a record, applies edit, and returns it as JSON. The hash is
// left as it was, so a record edited this way no longer matches it.
func edited(t *testing.T, raw json.RawMessage, edit func(map[string]any)) json.RawMessage {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var record map[string]any
	if err := decoder.Decode(&record); err != nil {
		t.Fatal(err)
	}
	edit(record)
	out, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// resealed is edited, followed by a new hash, as someone who can write the
// database would do it.
func resealed(t *testing.T, raw json.RawMessage, edit func(map[string]any)) json.RawMessage {
	t.Helper()
	changed := edited(t, raw, edit)
	hash, err := recordHash(changed)
	if err != nil {
		t.Fatal(err)
	}
	return edited(t, changed, func(record map[string]any) { record["hash"] = hash })
}

func bodyOf(record map[string]any) map[string]any { return record["body"].(map[string]any) }

func hashOfRecord(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var record struct {
		Hash string `json:"hash"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	return record.Hash
}

// withDecision edits the decision and then fixes everything that points at it
// (the anchor and the execution), so only the decision's own checks can fail.
func withDecision(t *testing.T, file File, edit func(body map[string]any)) File {
	t.Helper()
	op := file.Operations[0]
	op.Decision = resealed(t, op.Decision, func(record map[string]any) { edit(bodyOf(record)) })
	hash, id := hashOfRecord(t, op.Decision), op.DecisionID
	op.DecisionAnchor = resealed(t, op.DecisionAnchor, func(record map[string]any) {
		body := bodyOf(record)
		body["anchored_hash"], body["memo"] = hash, "scb1:"+hash+":"+id
	})
	op.Execution = resealed(t, op.Execution, func(record map[string]any) { bodyOf(record)["decision_hash"] = hash })
	op.ExecutionAnchor = nil
	file.Operations = []Operation{op}
	return file
}

func TestTheRealBundleVerifiesOffline(t *testing.T) {
	result := first(t, loadReal(t), realGateway)
	if result.Status != StatusVerified || result.Reason != "" || result.Online {
		t.Fatalf("result = %+v", result)
	}
	if result.DecisionID != "dec_agent-demo_agt-1796845928-1" || result.Asset != realMint || result.PriceUSD != "61.11" ||
		result.TransferSignature != realTransfer || result.TransferStatus != "CONFIRMED" || result.Cluster != "devnet" {
		t.Fatalf("result = %+v", result)
	}
}

func TestAnEditedRecordDoesNotMatchItsHash(t *testing.T) {
	cases := map[string]func(*Operation){
		"decision": func(op *Operation) {
			op.Decision = edited(t, op.Decision, func(r map[string]any) { bodyOf(r)["verdict"] = "BLOCK" })
		},
		"decision anchor": func(op *Operation) {
			op.DecisionAnchor = edited(t, op.DecisionAnchor, func(r map[string]any) { bodyOf(r)["slot"] = json.Number("1") })
		},
		"execution": func(op *Operation) {
			op.Execution = edited(t, op.Execution, func(r map[string]any) { bodyOf(r)["lamports"] = json.Number("1") })
		},
		"execution anchor": func(op *Operation) {
			op.ExecutionAnchor = edited(t, op.ExecutionAnchor, func(r map[string]any) { bodyOf(r)["slot"] = json.Number("1") })
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			file := loadReal(t)
			edit(&file.Operations[0])
			if result := first(t, file, realGateway); result.Status != StatusDoesNotVerify || result.Reason != ReasonHashMismatch {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

// Whoever can write the database can fix a hash. What binds the records to each
// other must still catch an edit.
func TestARehashedRecordBreaksTheBindings(t *testing.T) {
	cases := map[string]struct {
		edit   func(*Operation)
		reason string
	}{
		"decision edited and rehashed, anchor not": {func(op *Operation) {
			op.Decision = resealed(t, op.Decision, func(r map[string]any) { bodyOf(r)["daily_spent_usd"] = "1" })
		}, ReasonAnchorMismatch},
		"anchor names another hash": {func(op *Operation) {
			op.DecisionAnchor = resealed(t, op.DecisionAnchor, func(r map[string]any) { bodyOf(r)["anchored_hash"] = strings.Repeat("a", 64) })
		}, ReasonAnchorMismatch},
		"anchor names another id": {func(op *Operation) {
			op.DecisionAnchor = resealed(t, op.DecisionAnchor, func(r map[string]any) { bodyOf(r)["anchored_id"] = "dec_other" })
		}, ReasonAnchorMismatch},
		"anchor memo is another text": {func(op *Operation) {
			op.DecisionAnchor = resealed(t, op.DecisionAnchor, func(r map[string]any) { bodyOf(r)["memo"] = "scb1:" + strings.Repeat("a", 64) + ":x" })
		}, ReasonAnchorMismatch},
		"anchor of another record": {func(op *Operation) {
			op.DecisionAnchor = resealed(t, op.DecisionAnchor, func(r map[string]any) { r["id"] = "anc_dec_other" })
		}, ReasonAnchorMismatch},
		"execution of another hash": {func(op *Operation) {
			op.Execution = resealed(t, op.Execution, func(r map[string]any) { bodyOf(r)["decision_hash"] = strings.Repeat("a", 64) })
		}, ReasonBrokenChain},
		"execution of another decision": {func(op *Operation) {
			op.Execution = resealed(t, op.Execution, func(r map[string]any) { bodyOf(r)["decision_id"] = "dec_other" })
		}, ReasonBrokenChain},
		"execution of the wrong type": {func(op *Operation) {
			op.Execution = resealed(t, op.Execution, func(r map[string]any) { r["type"] = "decision" })
		}, ReasonBrokenChain},
		"execution under another id": {func(op *Operation) {
			op.Execution = resealed(t, op.Execution, func(r map[string]any) { r["id"] = "exe_dec_other" })
		}, ReasonBrokenChain},
		"execution anchor of another record": {func(op *Operation) {
			op.ExecutionAnchor = resealed(t, op.ExecutionAnchor, func(r map[string]any) { bodyOf(r)["anchored_hash"] = strings.Repeat("a", 64) })
		}, ReasonAnchorMismatch},
		"a record of the wrong type": {func(op *Operation) {
			op.DecisionAnchor = resealed(t, op.DecisionAnchor, func(r map[string]any) { r["type"] = "decision" })
		}, ReasonAnchorMismatch},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			file := loadReal(t)
			tc.edit(&file.Operations[0])
			if result := first(t, file, realGateway); result.Status != StatusDoesNotVerify || result.Reason != tc.reason {
				t.Fatalf("result = %+v, want %s", result, tc.reason)
			}
		})
	}
}

func TestTheDecisionMustBeAnApproval(t *testing.T) {
	file := withDecision(t, loadReal(t), func(body map[string]any) { body["verdict"] = "BLOCK" })
	if result := first(t, file, realGateway); result.Status != StatusDoesNotVerify || result.Reason != ReasonNotApproved {
		t.Fatalf("result = %+v", result)
	}
}

func TestThePriceMustComeOutOfTheRawQuote(t *testing.T) {
	cases := map[string]struct {
		decision func(body map[string]any)
		call     func(*Call)
		reason   string
	}{
		"a price the body does not show": {
			decision: func(body map[string]any) { body["valuation"].(map[string]any)["price_usd"] = "99.99" },
			reason:   ReasonPriceMismatch,
		},
		"the same number written differently": {
			decision: func(body map[string]any) { body["valuation"].(map[string]any)["price_usd"] = "61.110" },
			reason:   "",
		},
		"another call than the one the decision names": {
			decision: func(body map[string]any) { body["valuation"].(map[string]any)["quote_call_id"] = "cg_other" },
			reason:   ReasonRawMismatch,
		},
		"a body edited, hash kept": {
			call:   func(c *Call) { c.Body = bytes.Replace(c.Body, []byte("61.11"), []byte("99.99"), 1) },
			reason: ReasonRawMismatch,
		},
		"a body edited and its hash fixed": {
			call: func(c *Call) {
				c.Body = bytes.Replace(c.Body, []byte("61.11"), []byte("99.99"), 1)
				sum := sha256.Sum256(c.Body)
				c.BodySHA256 = hex.EncodeToString(sum[:])
			},
			reason: ReasonPriceMismatch,
		},
		"a body of another asset": {
			call: func(c *Call) {
				c.Body = bytes.Replace(c.Body, []byte(realMint), []byte(otherGateway), 1)
				sum := sha256.Sum256(c.Body)
				c.BodySHA256 = hex.EncodeToString(sum[:])
			},
			reason: ReasonPriceMismatch,
		},
		"a body that is not a quote": {
			call: func(c *Call) {
				c.Body = []byte(`[1,2]`)
				sum := sha256.Sum256(c.Body)
				c.BodySHA256 = hex.EncodeToString(sum[:])
			},
			reason: ReasonPriceMismatch,
		},
		"a call to another endpoint": {
			call:   func(c *Call) { c.Endpoint = "/coins/solana/ohlc" },
			reason: ReasonPriceMismatch,
		},
		"a failed call": {
			call:   func(c *Call) { c.Status = 500 },
			reason: ReasonPriceMismatch,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			file := loadReal(t)
			if tc.decision != nil {
				file = withDecision(t, file, tc.decision)
			}
			if tc.call != nil {
				tc.call(&file.Operations[0].QuoteCall)
			}
			result := first(t, file, realGateway)
			if tc.reason == "" {
				if result.Status != StatusVerified {
					t.Fatalf("result = %+v", result)
				}
				return
			}
			if result.Status != StatusDoesNotVerify || result.Reason != tc.reason {
				t.Fatalf("result = %+v, want %s", result, tc.reason)
			}
		})
	}
}

// The key that signed is a claim of the file. A bundle is only as good as the
// key the reader brings from outside.
func TestWhoSignedComesFromOutsideTheBundle(t *testing.T) {
	t.Run("another trusted key", func(t *testing.T) {
		result := first(t, loadReal(t), otherGateway)
		if result.Status != StatusDoesNotVerify || result.Reason != ReasonUntrustedSigner {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("the file claims another key", func(t *testing.T) {
		file := loadReal(t)
		file.GatewayPubkey = otherGateway
		if result := first(t, file, realGateway); result.Status != StatusDoesNotVerify || result.Reason != ReasonUntrustedSigner {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("an anchor signed by another key, record rehashed", func(t *testing.T) {
		file := loadReal(t)
		file.Operations[0].DecisionAnchor = resealed(t, file.Operations[0].DecisionAnchor, func(r map[string]any) { bodyOf(r)["signer"] = otherGateway })
		if result := first(t, file, realGateway); result.Status != StatusDoesNotVerify || result.Reason != ReasonUntrustedSigner {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("an execution anchor signed by another key", func(t *testing.T) {
		file := loadReal(t)
		file.Operations[0].ExecutionAnchor = resealed(t, file.Operations[0].ExecutionAnchor, func(r map[string]any) { bodyOf(r)["signer"] = otherGateway })
		if result := first(t, file, realGateway); result.Status != StatusDoesNotVerify || result.Reason != ReasonUntrustedSigner {
			t.Fatalf("result = %+v", result)
		}
	})
}

func TestNothingVerifiesWithoutATrustedKey(t *testing.T) {
	for name, trusted := range map[string]string{"none": "", "blanks": "  ", "not an address": "not base58 0OIl"} {
		t.Run(name, func(t *testing.T) {
			result := first(t, loadReal(t), trusted)
			if result.Status != StatusUnverifiable || result.Reason != ReasonNoTrustedGateway {
				t.Fatalf("result = %+v", result)
			}
			if level := ProofLevel(result, map[string]bool{realTransfer: true}); level != ProofReference {
				t.Fatalf("a bundle that could not be verified reached %q", level)
			}
		})
	}
}

// A bundle that is broken is reported as broken, whoever the reader trusts.
func TestAnEditedBundleIsReportedEvenWithoutATrustedKey(t *testing.T) {
	file := loadReal(t)
	file.Operations[0].Decision = edited(t, file.Operations[0].Decision, func(r map[string]any) { bodyOf(r)["verdict"] = "BLOCK" })
	if result := first(t, file, ""); result.Status != StatusDoesNotVerify || result.Reason != ReasonHashMismatch {
		t.Fatalf("result = %+v", result)
	}
}

func TestWhatItCannotRead(t *testing.T) {
	cases := map[string]struct {
		edit   func(*File)
		status string
		reason string
	}{
		"another format": {func(f *File) { f.Format = "cb-evidence/2" }, StatusUnverifiable, ReasonUnsupportedFormat},
		"another schema version": {func(f *File) {
			f.Operations[0].Decision = resealed(t, f.Operations[0].Decision, func(r map[string]any) { r["schema_version"] = json.Number("2") })
		}, StatusUnverifiable, ReasonUnsupportedFormat},
		"a decision that is not an object": {func(f *File) { f.Operations[0].Decision = json.RawMessage(`"x"`) }, StatusDoesNotVerify, ReasonUnsupportedFormat},
		"no execution":                     {func(f *File) { f.Operations[0].Execution = nil }, StatusDoesNotVerify, ReasonUnsupportedFormat},
		"a transfer that is not a signature": {func(f *File) {
			f.Operations[0].Execution = resealed(t, f.Operations[0].Execution, func(r map[string]any) { bodyOf(r)["signature"] = "nope" })
		}, StatusDoesNotVerify, ReasonUnsupportedFormat},
		"an unknown execution status": {func(f *File) {
			f.Operations[0].Execution = resealed(t, f.Operations[0].Execution, func(r map[string]any) { bodyOf(r)["status"] = "MAYBE" })
		}, StatusDoesNotVerify, ReasonUnsupportedFormat},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			file := loadReal(t)
			tc.edit(&file)
			// An unreadable operation cannot say who anchored it.
			if result := first(t, file, realGateway); result.Status != tc.status || result.Reason != tc.reason {
				t.Fatalf("result = %+v, want %s %s", result, tc.status, tc.reason)
			}
		})
	}
}

func TestAnExecutionWithoutItsOwnAnchorStillVerifies(t *testing.T) {
	file := loadReal(t)
	file.Operations[0].ExecutionAnchor = nil
	if result := first(t, file, realGateway); result.Status != StatusVerified {
		t.Fatalf("result = %+v", result)
	}
}

func TestASkippedDecisionIsReportedNotDropped(t *testing.T) {
	file := loadReal(t)
	file.Skipped = []Skipped{{DecisionID: "dec_blocked", Reason: "not_approved"}}
	report := VerifyFile(file, realGateway)
	if len(report.Skipped) != 1 || report.Skipped[0].DecisionID != "dec_blocked" {
		t.Fatalf("report = %+v", report)
	}
}

func TestTheReportNeverHasNullLists(t *testing.T) {
	encoded, err := json.Marshal(VerifyFile(File{Format: FormatVersion}, realGateway))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"results":[]`, `"skipped":[]`} {
		if !strings.Contains(string(encoded), field) {
			t.Fatalf("%s is missing from %s", field, encoded)
		}
	}
}

func TestEveryOperationOfAFileGetsItsOwnResult(t *testing.T) {
	file := loadReal(t)
	broken := file.Operations[0]
	broken.Decision = edited(t, broken.Decision, func(r map[string]any) { bodyOf(r)["verdict"] = "BLOCK" })
	file.Operations = []Operation{file.Operations[0], broken}
	report := VerifyFile(file, realGateway)
	if len(report.Results) != 2 || report.Results[0].Status != StatusVerified || report.Results[1].Status != StatusDoesNotVerify {
		t.Fatalf("report = %+v", report.Results)
	}
}

func TestParseIsStrict(t *testing.T) {
	raw, err := os.ReadFile(realFixture)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(raw); err != nil {
		t.Fatal(err)
	}
	for name, input := range map[string]string{
		"unknown field": `{"format":"cb-evidence/1","extra":1}`,
		"two objects":   string(raw) + `{}`,
		"not json":      `bundle`,
	} {
		if _, err := Parse([]byte(input)); !errors.Is(err, ErrMalformed) {
			t.Fatalf("%s: error = %v", name, err)
		}
	}
	if _, err := Parse(make([]byte, MaxBundleBytes+1)); !errors.Is(err, ErrMalformed) {
		t.Fatalf("oversized: error = %v", err)
	}
}

type fakeFetcher struct {
	record solana.TransactionRecord
	err    error
	asked  *string
}

func (f fakeFetcher) FetchTransaction(_ context.Context, signature string) (solana.TransactionRecord, error) {
	if f.asked != nil {
		*f.asked = signature
	}
	return f.record, f.err
}

// anchorTransaction is the Memo transaction as getTransaction returns it.
func anchorTransaction(t *testing.T, signer, memo string, slot uint64, failed bool) solana.TransactionRecord {
	t.Helper()
	parsed, err := json.Marshal(memo)
	if err != nil {
		t.Fatal(err)
	}
	meta := &solana.Meta{Err: json.RawMessage("null")}
	if failed {
		meta.Err = json.RawMessage(`{"InstructionError":[0,"Custom"]}`)
	}
	return solana.TransactionRecord{Signature: realAnchorTx, Slot: slot, Transaction: &solana.TransactionResult{
		Transaction: solana.Transaction{Message: solana.Message{
			AccountKeys:  []solana.AccountKey{{Pubkey: signer, Signer: true, Writable: true}},
			Instructions: []solana.Instruction{{ProgramID: MemoProgramID, Program: "spl-memo", Parsed: parsed}},
		}},
		Meta: meta,
	}}
}

func TestVerifyOnline(t *testing.T) {
	const slot = 531294328
	cases := map[string]struct {
		fetcher fakeFetcher
		status  string
		reason  string
	}{
		"anchor on chain":      {fakeFetcher{record: anchorTransaction(t, realGateway, realAnchorMem, slot, false)}, StatusVerified, ""},
		"another memo":         {fakeFetcher{record: anchorTransaction(t, realGateway, "scb1:other", slot, false)}, StatusDoesNotVerify, ReasonAnchorNotOnChain},
		"another signer":       {fakeFetcher{record: anchorTransaction(t, otherGateway, realAnchorMem, slot, false)}, StatusDoesNotVerify, ReasonAnchorNotOnChain},
		"a failed transaction": {fakeFetcher{record: anchorTransaction(t, realGateway, realAnchorMem, slot, true)}, StatusDoesNotVerify, ReasonAnchorNotOnChain},
		"another slot":         {fakeFetcher{record: anchorTransaction(t, realGateway, realAnchorMem, slot+1, false)}, StatusDoesNotVerify, ReasonAnchorNotOnChain},
		"the rpc is down":      {fakeFetcher{err: errors.New("unavailable")}, StatusUnverifiable, ReasonAnchorUnreachable},
		"the network lacks it": {fakeFetcher{record: solana.TransactionRecord{Unavailable: true}}, StatusUnverifiable, ReasonAnchorUnreachable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var asked string
			tc.fetcher.asked = &asked
			report := VerifyFileOnline(context.Background(), loadReal(t), tc.fetcher, realGateway)
			result := report.Results[0]
			if result.Status != tc.status || result.Reason != tc.reason || result.Online != (tc.status == StatusVerified) {
				t.Fatalf("result = %+v", result)
			}
			if asked != realAnchorTx {
				t.Fatalf("asked for %q, want the anchor transaction", asked)
			}
		})
	}
}

// Online verification never skips the offline checks, and never asks the
// network about a bundle that already failed.
func TestOnlineVerificationNeedsTheOfflineChecksToo(t *testing.T) {
	file := loadReal(t)
	var asked string
	fetcher := fakeFetcher{record: anchorTransaction(t, realGateway, realAnchorMem, 531294328, false), asked: &asked}

	if result := VerifyFileOnline(context.Background(), file, fetcher, otherGateway).Results[0]; result.Reason != ReasonUntrustedSigner || result.Online {
		t.Fatalf("result = %+v", result)
	}
	if asked != "" {
		t.Fatalf("the network was asked about a bundle that does not verify: %q", asked)
	}
	// The key the chain is asked about is the trusted one, not the file's.
	file.GatewayPubkey = otherGateway
	if result := VerifyFileOnline(context.Background(), file, fetcher, realGateway).Results[0]; result.Reason != ReasonUntrustedSigner {
		t.Fatalf("result = %+v", result)
	}
}

func TestProofLevel(t *testing.T) {
	history := map[string]bool{realTransfer: true}
	verified := first(t, loadReal(t), realGateway)
	online := verified
	online.Online = true

	if level := ProofLevel(online, history); level != ProofProven {
		t.Fatalf("online, confirmed, in the history: %q", level)
	}
	// Offline the records have no signature of their own: nothing says who wrote them.
	if level := ProofLevel(verified, history); level != ProofReference {
		t.Fatalf("offline reached %q", level)
	}
	if level := ProofLevel(online, map[string]bool{}); level != ProofReference {
		t.Fatalf("a transfer outside the history reached %q", level)
	}
	failed := online
	failed.TransferStatus = "FAILED"
	if level := ProofLevel(failed, history); level != ProofReference {
		t.Fatalf("a transfer that failed reached %q", level)
	}
	broken := online
	broken.Status = StatusDoesNotVerify
	if level := ProofLevel(broken, history); level != ProofReference {
		t.Fatalf("a bundle that does not verify reached %q", level)
	}
	none := online
	none.TransferSignature = ""
	if level := ProofLevel(none, map[string]bool{"": true}); level != ProofReference {
		t.Fatalf("a bundle with no transfer reached %q", level)
	}
}

func TestTheFixtureBodyIsTheOneTheHashIsOf(t *testing.T) {
	call := loadReal(t).Operations[0].QuoteCall
	sum := sha256.Sum256(call.Body)
	if hex.EncodeToString(sum[:]) != call.BodySHA256 {
		t.Fatal("the fixture's raw body does not match its hash")
	}
	if _, err := base64.StdEncoding.DecodeString(base64.StdEncoding.EncodeToString(call.Body)); err != nil {
		t.Fatal(err)
	}
}
