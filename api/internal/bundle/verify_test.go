package bundle

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"chaintax/api/internal/ledger"
	"chaintax/api/internal/solana"
)

const (
	transferSignature = "5VERv8NMvzbJMEkV8xnrLkEaWRtSz9CosKDYjCJjBRnbJLgp8uirBgmQpjKhoR4tjF3ZpRzrFmBV6UjKdiSZkQUW"
	anchorSignature   = "5VERv8NMvzbJMEkV8xnrLkEaWRtSz9CosKDYjCJjBRnbJLgp8uirBgmQpjKhoR4tjF3ZpRzrFmBV6UjKdiSZkQUV"
	quoteBody         = `{"solana":{"usd":142.37}}`
)

var decidedAt = time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)

// gateway is a fixed test key, so every run builds the same bundle.
func gateway() ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("chaintax test gateway"))
	return ed25519.NewKeyFromSeed(seed[:])
}

func gatewayAddress(t *testing.T) string {
	t.Helper()
	var address solana.Address
	copy(address[:], gateway().Public().(ed25519.PublicKey))
	return address.String()
}

func seal(t *testing.T, prev string, recordType, id string, payload any) ledger.Record {
	t.Helper()
	record, err := ledger.Seal(prev, ledger.Draft{Type: recordType, ID: id, CreatedAt: decidedAt, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func sign(records ...ledger.Record) map[string]string {
	signatures := make(map[string]string, len(records))
	for _, record := range records {
		signatures[record.ID] = base64.StdEncoding.EncodeToString(ed25519.Sign(gateway(), []byte(record.RecordHash)))
	}
	return signatures
}

// validBundle builds a bundle in the assumed format that passes every check.
func validBundle(t *testing.T) Bundle {
	t.Helper()
	for _, signature := range []string{transferSignature, anchorSignature} {
		if _, err := solana.ParseSignature(signature); err != nil {
			t.Fatal(err)
		}
	}
	rawSum := sha256.Sum256([]byte(quoteBody))
	decision := seal(t, ledger.GenesisHash, "decision", "dec_0001", DecisionPayload{
		Asset: "SOL", Coin: "solana", PriceUSD: "142.37", QuoteRawSHA256: hex.EncodeToString(rawSum[:]),
	})
	anchor := seal(t, decision.RecordHash, "anchor", "anc_0001", AnchorPayload{
		Memo: AnchorPrefix + ":" + decision.RecordHash + ":" + decision.ID, TxSignature: anchorSignature, Network: "devnet",
	})
	execution := seal(t, anchor.RecordHash, "execution", "exe_0001", ExecutionPayload{
		DecisionID: decision.ID, TxSignature: transferSignature,
	})
	return Bundle{
		Format:        FormatVersion,
		GatewayPubkey: gatewayAddress(t),
		Decision:      decision,
		Anchor:        anchor,
		Execution:     &execution,
		QuoteRaw:      base64.StdEncoding.EncodeToString([]byte(quoteBody)),
		Signatures:    sign(decision, anchor, execution),
	}
}

func TestValidBundleVerifies(t *testing.T) {
	result := Verify(validBundle(t), gatewayAddress(t))
	if result.Status != StatusVerified || result.Reason != "" || result.Online {
		t.Fatalf("result = %+v", result)
	}
	if result.TransferSignature != transferSignature || result.PriceUSD != "142.37" || result.Asset != "SOL" || result.DecisionID != "dec_0001" {
		t.Fatalf("result = %+v", result)
	}
}

func TestTamperedBundleDoesNotVerify(t *testing.T) {
	cases := map[string]struct {
		tamper func(*Bundle)
		reason string
	}{
		"edited price": {func(b *Bundle) {
			b.Decision.Payload = json.RawMessage(`{"asset":"SOL","coin":"solana","price_usd":"150","quote_raw_sha256":"x"}`)
		}, ReasonHashMismatch},
		"edited price, hash recomputed": {func(b *Bundle) {
			b.Decision.Payload = json.RawMessage(`{"asset":"SOL","coin":"solana","price_usd":"150","quote_raw_sha256":"x"}`)
			b.Decision.RecordHash, _ = b.Decision.ComputeHash()
		}, ReasonBrokenChain},
		"edited raw quote": {func(b *Bundle) {
			b.QuoteRaw = base64.StdEncoding.EncodeToString([]byte(`{"solana":{"usd":150}}`))
		}, ReasonRawMismatch},
		"anchor for another decision": {func(b *Bundle) {
			*b = resealAnchor(t, *b, AnchorPrefix+":"+ledger.GenesisHash+":dec_0001")
		}, ReasonAnchorMismatch},
		"signed by another key": {func(b *Bundle) {
			other := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
			b.Signatures[b.Decision.ID] = base64.StdEncoding.EncodeToString(ed25519.Sign(other, []byte(b.Decision.RecordHash)))
		}, ReasonBadSignature},
		"missing signature": {func(b *Bundle) { delete(b.Signatures, b.Execution.ID) }, ReasonBadSignature},
		"execution of another decision": {func(b *Bundle) {
			b.Execution.Payload = json.RawMessage(`{"decision_id":"dec_9999","tx_signature":"` + transferSignature + `"}`)
		}, ReasonBrokenChain},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			b := validBundle(t)
			tc.tamper(&b)
			result := Verify(b, gatewayAddress(t))
			if result.Status != StatusDoesNotVerify || result.Reason != tc.reason {
				t.Fatalf("result = %+v, want reason %s", result, tc.reason)
			}
			// A bundle that does not verify is still reported in full.
			if result.DecisionID == "" {
				t.Fatalf("result lost the decision: %+v", result)
			}
		})
	}
}

// resealAnchor replaces the anchor memo and keeps hashes, chain and signatures
// consistent, so only the memo check can catch it.
func resealAnchor(t *testing.T, b Bundle, memo string) Bundle {
	t.Helper()
	b.Anchor = seal(t, b.Decision.RecordHash, "anchor", "anc_0001", AnchorPayload{Memo: memo, TxSignature: anchorSignature, Network: "devnet"})
	execution := seal(t, b.Anchor.RecordHash, "execution", "exe_0001", ExecutionPayload{DecisionID: b.Decision.ID, TxSignature: transferSignature})
	b.Execution = &execution
	b.Signatures = sign(b.Decision, b.Anchor, execution)
	return b
}

func TestPriceMustMatchTheRawQuote(t *testing.T) {
	b := validBundle(t)
	body := `{"solana":{"usd":150}}`
	sum := sha256.Sum256([]byte(body))
	b.QuoteRaw = base64.StdEncoding.EncodeToString([]byte(body))
	b.Decision = seal(t, ledger.GenesisHash, "decision", "dec_0001", DecisionPayload{
		Asset: "SOL", Coin: "solana", PriceUSD: "142.37", QuoteRawSHA256: hex.EncodeToString(sum[:]),
	})
	b = resealAnchor(t, b, AnchorPrefix+":"+b.Decision.RecordHash+":dec_0001")
	if result := Verify(b, gatewayAddress(t)); result.Reason != ReasonPriceMismatch {
		t.Fatalf("result = %+v", result)
	}
}

func TestBundleWithoutExecutionMatchesNothing(t *testing.T) {
	b := validBundle(t)
	b.Execution = nil
	result := Verify(b, gatewayAddress(t))
	if result.Status != StatusVerified || result.TransferSignature != "" {
		t.Fatalf("result = %+v", result)
	}
	if level := ProofLevel(result, map[string]bool{transferSignature: true}); level != ProofReference {
		t.Fatalf("proof = %s", level)
	}
}

func TestProofLevel(t *testing.T) {
	verified := Verify(validBundle(t), gatewayAddress(t))
	if level := ProofLevel(verified, map[string]bool{transferSignature: true}); level != ProofProven {
		t.Fatalf("matching transfer: %s", level)
	}
	if level := ProofLevel(verified, map[string]bool{}); level != ProofReference {
		t.Fatalf("transfer not in the history: %s", level)
	}
	b := validBundle(t)
	b.QuoteRaw = base64.StdEncoding.EncodeToString([]byte(`{}`))
	if level := ProofLevel(Verify(b, gatewayAddress(t)), map[string]bool{transferSignature: true}); level != ProofReference {
		t.Fatalf("tampered bundle: %s", level)
	}
}

func TestUnknownFormatIsUnverifiable(t *testing.T) {
	b := validBundle(t)
	b.Format = "scb-evidence/2"
	if result := Verify(b, gatewayAddress(t)); result.Status != StatusUnverifiable || result.Reason != ReasonUnsupportedFormat {
		t.Fatalf("result = %+v", result)
	}
}

func TestParseIsStrict(t *testing.T) {
	encoded, err := json.Marshal(validBundle(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(encoded); err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{
		"unknown field": `{"format":"scb-evidence/1","extra":1}`,
		"two objects":   string(encoded) + `{}`,
		"not json":      `bundle`,
	} {
		if _, err := Parse([]byte(raw)); !errors.Is(err, ErrMalformed) {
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
}

func (f fakeFetcher) FetchTransaction(context.Context, string) (solana.TransactionRecord, error) {
	return f.record, f.err
}

func anchorTransaction(t *testing.T, b Bundle, signer string, memo string, failed bool) solana.TransactionRecord {
	t.Helper()
	parsed, err := json.Marshal(memo)
	if err != nil {
		t.Fatal(err)
	}
	meta := &solana.Meta{Err: json.RawMessage("null")}
	if failed {
		meta.Err = json.RawMessage(`{"InstructionError":[0,"Custom"]}`)
	}
	return solana.TransactionRecord{Signature: anchorSignature, Transaction: &solana.TransactionResult{
		Transaction: solana.Transaction{Message: solana.Message{
			AccountKeys:  []solana.AccountKey{{Pubkey: signer, Signer: true, Writable: true}},
			Instructions: []solana.Instruction{{ProgramID: MemoProgramID, Program: "spl-memo", Parsed: parsed}},
		}},
		Meta: meta,
	}}
}

func TestVerifyOnline(t *testing.T) {
	b := validBundle(t)
	var anchor AnchorPayload
	if err := json.Unmarshal(b.Anchor.Payload, &anchor); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		fetcher Fetcher
		status  string
		reason  string
	}{
		"anchor on chain": {fakeFetcher{record: anchorTransaction(t, b, gatewayAddress(t), anchor.Memo, false)}, StatusVerified, ""},
		"other memo":      {fakeFetcher{record: anchorTransaction(t, b, gatewayAddress(t), "scb1:other", false)}, StatusDoesNotVerify, ReasonAnchorNotOnChain},
		"other signer":    {fakeFetcher{record: anchorTransaction(t, b, transferSignature[:44], anchor.Memo, false)}, StatusDoesNotVerify, ReasonAnchorNotOnChain},
		"failed anchor":   {fakeFetcher{record: anchorTransaction(t, b, gatewayAddress(t), anchor.Memo, true)}, StatusDoesNotVerify, ReasonAnchorNotOnChain},
		"rpc down":        {fakeFetcher{err: errors.New("unavailable")}, StatusUnverifiable, ReasonAnchorUnreachable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			result := VerifyOnline(context.Background(), b, tc.fetcher, gatewayAddress(t))
			if result.Status != tc.status || result.Reason != tc.reason || result.Online != (tc.status == StatusVerified) {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

// syntheticFixture is the assumed format written out, for the Circuit Breaker
// side to compare with the real export and for the command's tests.
const syntheticFixture = "testdata/synthetic_bundle.json"

func TestSyntheticFixtureIsCurrent(t *testing.T) {
	encoded, err := json.MarshalIndent(validBundle(t), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	encoded = append(encoded, '\n')
	if os.Getenv("CHAINTAX_UPDATE_FIXTURES") == "1" {
		if err := os.WriteFile(syntheticFixture, encoded, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := os.ReadFile(syntheticFixture)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(stored, []byte("\r\n"), []byte("\n")), encoded) {
		t.Fatal("testdata/synthetic_bundle.json is stale: rerun with CHAINTAX_UPDATE_FIXTURES=1")
	}
}

// resignedBy rebuilds the signatures of a bundle with another key, the way
// someone who never had the gateway's key would forge one.
func resignedBy(t *testing.T, b Bundle) (Bundle, string) {
	t.Helper()
	_, forger, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var address solana.Address
	copy(address[:], forger.Public().(ed25519.PublicKey))
	b.GatewayPubkey = address.String()
	signatures := map[string]string{}
	for _, record := range []ledger.Record{b.Decision, b.Anchor, *b.Execution} {
		signatures[record.ID] = base64.StdEncoding.EncodeToString(ed25519.Sign(forger, []byte(record.RecordHash)))
	}
	b.Signatures = signatures
	return b, address.String()
}

// Consistent with itself is not authentic: a bundle signed by any key other
// than the gateway's the caller trusts must not verify.
func TestABundleSignedByAnotherKeyDoesNotVerify(t *testing.T) {
	forged, forgerKey := resignedBy(t, validBundle(t))

	result := Verify(forged, gatewayAddress(t))
	if result.Status != StatusDoesNotVerify || result.Reason != ReasonUntrustedSigner {
		t.Fatalf("result = %+v", result)
	}
	// The forger can vouch for their own bundle only if the caller trusts them.
	if result := Verify(forged, forgerKey); result.Status != StatusVerified {
		t.Fatalf("a caller that trusts the forger's key gets what it asked for: %+v", result)
	}
}

func TestABundleCannotVerifyWithoutATrustedKey(t *testing.T) {
	for name, trusted := range map[string]string{"none": "", "blanks": "  ", "not an address": "not base58 0OIl"} {
		t.Run(name, func(t *testing.T) {
			result := Verify(validBundle(t), trusted)
			if result.Status != StatusUnverifiable || result.Reason != ReasonNoTrustedGateway {
				t.Fatalf("result = %+v", result)
			}
			if level := ProofLevel(result, map[string]bool{transferSignature: true}); level != ProofReference {
				t.Fatalf("a bundle that could not be verified reached %q", level)
			}
		})
	}
}

// Another failed check is still reported when no key was given: a bundle that
// is broken is broken, whoever signed it.
func TestAnEditedBundleIsReportedEvenWithoutATrustedKey(t *testing.T) {
	b := validBundle(t)
	b.Decision.RecordHash = "0000000000000000000000000000000000000000000000000000000000000000"
	if result := Verify(b, ""); result.Status != StatusDoesNotVerify || result.Reason != ReasonHashMismatch {
		t.Fatalf("result = %+v", result)
	}
}

func TestOnlineVerificationNeedsTheTrustedKeyToo(t *testing.T) {
	b := validBundle(t)
	var anchor AnchorPayload
	if err := json.Unmarshal(b.Anchor.Payload, &anchor); err != nil {
		t.Fatal(err)
	}
	forged, forgerKey := resignedBy(t, b)
	// The forger really did anchor a memo on chain, signed with their own key.
	fetcher := fakeFetcher{record: anchorTransaction(t, forged, forgerKey, anchor.Memo, false)}

	result := VerifyOnline(context.Background(), forged, fetcher, gatewayAddress(t))
	if result.Status != StatusDoesNotVerify || result.Reason != ReasonUntrustedSigner || result.Online {
		t.Fatalf("result = %+v", result)
	}
}
