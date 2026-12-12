package bundle

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/ledger"
	"chaintax/api/internal/solana"
)

// MaxBundleBytes bounds a bundle file.
const MaxBundleBytes = 1 << 20

// Statuses of a verification, as cbctl verify reports them: verified (exit
// 0), does_not_verify (exit 1) and unverifiable (exit 2).
const (
	StatusVerified      = "verified"
	StatusDoesNotVerify = "does_not_verify"
	StatusUnverifiable  = "unverifiable"
)

// Reasons a bundle does not verify or cannot be verified.
const (
	ReasonUnsupportedFormat = "unsupported_format"
	ReasonHashMismatch      = "hash_mismatch"
	ReasonBrokenChain       = "broken_chain"
	ReasonAnchorMismatch    = "anchor_mismatch"
	ReasonRawMismatch       = "raw_mismatch"
	ReasonPriceMismatch     = "price_mismatch"
	ReasonBadSignature      = "bad_signature"
	// ReasonUntrustedSigner means the bundle was signed by a key other than the
	// gateway key the caller trusts.
	ReasonUntrustedSigner = "untrusted_signer"
	// ReasonNoTrustedGateway means no valid gateway key was given, so who
	// signed the bundle cannot be checked.
	ReasonNoTrustedGateway  = "no_trusted_gateway"
	ReasonAnchorNotOnChain  = "anchor_not_on_chain"
	ReasonAnchorUnreachable = "anchor_unreachable"
)

// Proof levels of the transfer's price (technical document §9.2).
const (
	ProofProven    = "proven"
	ProofReference = "reference"
)

// ErrMalformed reports a bundle file that is not one strict JSON object.
var ErrMalformed = errors.New("bundle: malformed")

// Result is the outcome of verifying one bundle. A bundle that does not
// verify keeps its fields, so the report can still show it.
type Result struct {
	Status string `json:"status"`
	// Reason is the first failed check; empty when the bundle verifies.
	Reason string `json:"reason,omitempty"`
	// Online is true when the anchor was also found on chain.
	Online     bool   `json:"online"`
	DecisionID string `json:"decision_id"`
	Asset      string `json:"asset"`
	PriceUSD   string `json:"price_usd"`
	// TransferSignature is empty when the bundle has no execution record.
	TransferSignature string `json:"transfer_signature"`
}

// Fetcher reads one transaction; *solana.Reader satisfies it.
type Fetcher interface {
	FetchTransaction(ctx context.Context, signature string) (solana.TransactionRecord, error)
}

// Parse decodes a bundle strictly: one object, no unknown fields.
func Parse(raw []byte) (Bundle, error) {
	if len(raw) > MaxBundleBytes {
		return Bundle{}, fmt.Errorf("%w: larger than %d bytes", ErrMalformed, MaxBundleBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var parsed Bundle
	if err := decoder.Decode(&parsed); err != nil {
		return Bundle{}, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	if decoder.More() {
		return Bundle{}, fmt.Errorf("%w: data after the bundle", ErrMalformed)
	}
	return parsed, nil
}

// Verify checks a bundle offline: record hashes, their chain, the anchor
// memo, the raw quote and its price, and the signatures of the gateway.
//
// trustedGateway is the public key of the gateway the caller trusts, taken from
// outside the bundle. A bundle carries its own gateway_pubkey, so without this
// anyone could sign a consistent bundle with a key of their own and have it
// verify. A bundle signed by another key does not verify; with no valid trusted
// key, nothing verifies: the result is unverifiable.
func Verify(b Bundle, trustedGateway string) Result {
	result := Result{DecisionID: b.Decision.ID}
	if b.Format != FormatVersion {
		return fail(result, StatusUnverifiable, ReasonUnsupportedFormat)
	}
	var decision DecisionPayload
	var anchor AnchorPayload
	if json.Unmarshal(b.Decision.Payload, &decision) != nil || json.Unmarshal(b.Anchor.Payload, &anchor) != nil {
		return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
	}
	result.Asset, result.PriceUSD = decision.Asset, decision.PriceUSD

	records := []ledger.Record{b.Decision, b.Anchor}
	if b.Execution != nil {
		var execution ExecutionPayload
		if json.Unmarshal(b.Execution.Payload, &execution) != nil || execution.DecisionID != b.Decision.ID {
			return fail(result, StatusDoesNotVerify, ReasonBrokenChain)
		}
		if _, err := solana.ParseSignature(execution.TxSignature); err != nil {
			return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
		}
		result.TransferSignature = execution.TxSignature
		records = append(records, *b.Execution)
	}

	for _, check := range []func() string{
		func() string { return checkHashes(records) },
		func() string { return checkChain(records) },
		func() string { return checkAnchor(b.Decision, anchor) },
		func() string { return checkQuote(b.QuoteRaw, decision) },
	} {
		if reason := check(); reason != "" {
			return fail(result, StatusDoesNotVerify, reason)
		}
	}
	trusted, err := solana.ParseAddress(strings.TrimSpace(trustedGateway))
	if err != nil {
		return fail(result, StatusUnverifiable, ReasonNoTrustedGateway)
	}
	if reason := checkSignatures(trusted, b.GatewayPubkey, b.Signatures, records); reason != "" {
		return fail(result, StatusDoesNotVerify, reason)
	}
	result.Status = StatusVerified
	return result
}

// VerifyOnline verifies offline and then looks the anchor up on chain: the
// memo must be in a successful transaction the trusted gateway signed. It
// narrows the offline gap, a record and anchor forged together by whoever holds
// the gateway key, to what the chain shows.
func VerifyOnline(ctx context.Context, b Bundle, fetcher Fetcher, trustedGateway string) Result {
	result := Verify(b, trustedGateway)
	if result.Status != StatusVerified {
		return result
	}
	var anchor AnchorPayload
	if err := json.Unmarshal(b.Anchor.Payload, &anchor); err != nil {
		return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
	}
	if _, err := solana.ParseSignature(anchor.TxSignature); err != nil {
		return fail(result, StatusDoesNotVerify, ReasonAnchorNotOnChain)
	}
	record, err := fetcher.FetchTransaction(ctx, anchor.TxSignature)
	if err != nil {
		return fail(result, StatusUnverifiable, ReasonAnchorUnreachable)
	}
	if !anchoredBy(record, anchor.Memo, strings.TrimSpace(trustedGateway)) {
		return fail(result, StatusDoesNotVerify, ReasonAnchorNotOnChain)
	}
	result.Online = true
	return result
}

// ProofLevel is proven only for a verified bundle whose transfer is in the
// wallet's history. Everything else stays reference; the bundle is still
// reported, never dropped.
func ProofLevel(result Result, history map[string]bool) string {
	if result.Status == StatusVerified && result.TransferSignature != "" && history[result.TransferSignature] {
		return ProofProven
	}
	return ProofReference
}

func fail(result Result, status, reason string) Result {
	result.Status, result.Reason, result.Online = status, reason, false
	return result
}

func checkHashes(records []ledger.Record) string {
	for _, record := range records {
		hash, err := record.ComputeHash()
		if err != nil || hash != record.RecordHash {
			return ReasonHashMismatch
		}
	}
	return ""
}

// checkChain requires each record after the decision to point at the one
// before it. Assumption A6.
func checkChain(records []ledger.Record) string {
	for i := 1; i < len(records); i++ {
		if records[i].PrevHash != records[i-1].RecordHash {
			return ReasonBrokenChain
		}
	}
	return ""
}

func checkAnchor(decision ledger.Record, anchor AnchorPayload) string {
	if anchor.Memo != AnchorPrefix+":"+decision.RecordHash+":"+decision.ID {
		return ReasonAnchorMismatch
	}
	return ""
}

// checkQuote requires the raw body to hash to what the decision recorded and
// to carry the price the decision used. A decision may not quote a price its
// own raw response does not show.
func checkQuote(quoteRaw string, decision DecisionPayload) string {
	raw, err := base64.StdEncoding.DecodeString(quoteRaw)
	if err != nil {
		return ReasonRawMismatch
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != decision.QuoteRawSHA256 {
		return ReasonRawMismatch
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var body coinGeckoPrice
	if err := decoder.Decode(&body); err != nil {
		return ReasonPriceMismatch
	}
	quoted, err := decimal.Parse(body[decision.Coin]["usd"].String())
	if err != nil {
		return ReasonPriceMismatch
	}
	used, err := decimal.Parse(decision.PriceUSD)
	if err != nil || !used.Equal(quoted) {
		return ReasonPriceMismatch
	}
	return ""
}

// checkSignatures requires the bundle to name the trusted gateway and every
// record to carry that gateway's signature over its hash.
func checkSignatures(key solana.Address, claimed string, signatures map[string]string, records []ledger.Record) string {
	named, err := solana.ParseAddress(claimed)
	if err != nil {
		return ReasonBadSignature
	}
	if named != key {
		return ReasonUntrustedSigner
	}
	for _, record := range records {
		signature, err := base64.StdEncoding.DecodeString(signatures[record.ID])
		if err != nil || len(signature) != ed25519.SignatureSize {
			return ReasonBadSignature
		}
		if !ed25519.Verify(key[:], []byte(record.RecordHash), signature) {
			return ReasonBadSignature
		}
	}
	return ""
}

// anchoredBy reports a successful transaction, signed by the gateway, with a
// Memo instruction whose text is memo.
func anchoredBy(record solana.TransactionRecord, memo, gateway string) bool {
	tx := record.Transaction
	if tx == nil || tx.Meta == nil || hasError(tx.Meta.Err) {
		return false
	}
	signed := false
	for _, key := range tx.Transaction.Message.AccountKeys {
		if key.Signer && key.Pubkey == gateway {
			signed = true
		}
	}
	if !signed {
		return false
	}
	for _, instruction := range tx.Transaction.Message.Instructions {
		var text string
		if instruction.ProgramID == MemoProgramID && json.Unmarshal(instruction.Parsed, &text) == nil && text == memo {
			return true
		}
	}
	return false
}

func hasError(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}
