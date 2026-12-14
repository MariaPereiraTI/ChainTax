package bundle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/jcs"
	"chaintax/api/internal/solana"
)

// MaxBundleBytes bounds a bundle file.
const MaxBundleBytes = 8 << 20

// Statuses of a verification: verified (exit 0), does_not_verify (exit 1) and
// unverifiable (exit 2).
const (
	StatusVerified      = "verified"
	StatusDoesNotVerify = "does_not_verify"
	StatusUnverifiable  = "unverifiable"
)

// Reasons a bundle does not verify or cannot be verified.
const (
	ReasonUnsupportedFormat = "unsupported_format"
	ReasonHashMismatch      = "hash_mismatch"
	// ReasonBrokenChain: the execution is not bound to this decision.
	ReasonBrokenChain = "broken_chain"
	// ReasonAnchorMismatch: an anchor does not name the record it anchors.
	ReasonAnchorMismatch = "anchor_mismatch"
	// ReasonNotApproved: the decision is not an approval, so no transfer
	// can follow from it.
	ReasonNotApproved   = "not_approved"
	ReasonRawMismatch   = "raw_mismatch"
	ReasonPriceMismatch = "price_mismatch"
	// ReasonUntrustedSigner: the file or an anchor names a gateway key other
	// than the one the caller trusts.
	ReasonUntrustedSigner = "untrusted_signer"
	// ReasonNoTrustedGateway: no valid gateway key was given, so who anchored
	// the bundle cannot be checked.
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

// Result is the outcome of verifying one operation. An operation that does not
// verify keeps its fields, so the report can still show it.
type Result struct {
	Status string `json:"status"`
	// Reason is the first failed check; empty when the operation verifies.
	Reason string `json:"reason,omitempty"`
	// Online is true when the anchor was also found on chain.
	Online     bool   `json:"online"`
	DecisionID string `json:"decision_id"`
	// Asset is the mainnet mint the price is of; Symbol its ticker.
	Asset    string `json:"asset"`
	Symbol   string `json:"symbol"`
	PriceUSD string `json:"price_usd"`
	// TransferSignature is the signature of the transfer, empty when the
	// operation could not be read.
	TransferSignature string `json:"transfer_signature"`
	// TransferStatus is CONFIRMED or FAILED as the Circuit Breaker recorded it.
	TransferStatus string `json:"transfer_status"`
	// Cluster is where the anchor and the transfer were sent.
	Cluster string `json:"cluster"`
}

// Report is the outcome of verifying a whole file.
type Report struct {
	Format  string    `json:"format"`
	Results []Result  `json:"results"`
	Skipped []Skipped `json:"skipped"`
}

// Fetcher reads one transaction; *solana.Reader satisfies it.
type Fetcher interface {
	FetchTransaction(ctx context.Context, signature string) (solana.TransactionRecord, error)
}

// Parse decodes a bundle file strictly: one object, no unknown fields.
func Parse(raw []byte) (File, error) {
	if len(raw) > MaxBundleBytes {
		return File{}, fmt.Errorf("%w: larger than %d bytes", ErrMalformed, MaxBundleBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var parsed File
	if err := decoder.Decode(&parsed); err != nil {
		return File{}, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	if decoder.More() {
		return File{}, fmt.Errorf("%w: data after the bundle", ErrMalformed)
	}
	return parsed, nil
}

// VerifyFile checks every operation of a file offline: the hash of each
// record, what binds them to each other, the raw quote and its price, and who
// anchored them.
//
// trustedGateway is the public key of the gateway the caller trusts, taken
// from outside the file. A file names its own gateway_pubkey and each anchor
// names its signer, so without this anyone could write a consistent bundle
// with a key of their own and have it verify. With no valid trusted key
// nothing verifies: the result is unverifiable.
//
// Offline, the records carry no signature of their own: they only prove they
// agree with each other. The anchor must be found on chain (VerifyFileOnline)
// to tie the hash to the gateway key.
func VerifyFile(file File, trustedGateway string) Report {
	report := Report{Format: file.Format, Results: []Result{}, Skipped: nonNilSkipped(file.Skipped)}
	for _, op := range file.Operations {
		report.Results = append(report.Results, verifyOperation(file, op, trustedGateway))
	}
	return report
}

// VerifyFileOnline verifies offline and then looks each decision's anchor up on
// chain: the memo must be in a successful transaction the trusted gateway
// signed, in the slot the anchor records. It narrows the offline gap, a record
// and an anchor forged together by whoever can write the database, to what the
// chain shows. An operation that failed offline is not looked up.
func VerifyFileOnline(ctx context.Context, file File, fetcher Fetcher, trustedGateway string) Report {
	report := VerifyFile(file, trustedGateway)
	for i, op := range file.Operations {
		if report.Results[i].Status == StatusVerified {
			report.Results[i] = lookUpAnchor(ctx, report.Results[i], op, fetcher, trustedGateway)
		}
	}
	return report
}

func lookUpAnchor(ctx context.Context, result Result, op Operation, fetcher Fetcher, trustedGateway string) Result {
	var anchor anchorBody
	if _, err := readBody(op.DecisionAnchor, &anchor); err != nil {
		return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
	}
	if _, err := solana.ParseSignature(anchor.Signature); err != nil {
		return fail(result, StatusDoesNotVerify, ReasonAnchorNotOnChain)
	}
	transaction, err := fetcher.FetchTransaction(ctx, anchor.Signature)
	if err != nil || transaction.Unavailable {
		return fail(result, StatusUnverifiable, ReasonAnchorUnreachable)
	}
	if transaction.Slot != anchor.Slot || !anchoredBy(transaction, anchor.Memo, strings.TrimSpace(trustedGateway)) {
		return fail(result, StatusDoesNotVerify, ReasonAnchorNotOnChain)
	}
	result.Online = true
	return result
}

// ProofLevel is proven only for an operation that verified online, whose
// transfer was confirmed and is in the wallet's history. Offline the records
// say nothing about who wrote them, so nothing offline is proven. Everything
// else stays reference; the operation is still reported, never dropped.
func ProofLevel(result Result, history map[string]bool) string {
	if result.Status == StatusVerified && result.Online && result.TransferStatus == TransferConfirmed &&
		result.TransferSignature != "" && history[result.TransferSignature] {
		return ProofProven
	}
	return ProofReference
}

func fail(result Result, status, reason string) Result {
	result.Status, result.Reason, result.Online = status, reason, false
	return result
}

func nonNilSkipped(items []Skipped) []Skipped {
	if items == nil {
		return []Skipped{}
	}
	return items
}

// verifyOperation runs the offline checks in a fixed order, so the first
// failure is the reason.
func verifyOperation(file File, op Operation, trustedGateway string) Result {
	result := Result{DecisionID: op.DecisionID}
	if file.Format != FormatVersion {
		return fail(result, StatusUnverifiable, ReasonUnsupportedFormat)
	}

	decisionRecord, decision, err := readTyped[decisionBody](op.Decision)
	if err != nil {
		return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
	}
	anchorRecord, anchor, err := readTyped[anchorBody](op.DecisionAnchor)
	if err != nil {
		return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
	}
	executionRecord, execution, err := readTyped[executionBody](op.Execution)
	if err != nil {
		return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
	}
	records := []record{decisionRecord, anchorRecord, executionRecord}
	var executionAnchorRecord record
	var executionAnchor anchorBody
	hasExecutionAnchor := hasContent(op.ExecutionAnchor)
	if hasExecutionAnchor {
		if executionAnchorRecord, executionAnchor, err = readTyped[anchorBody](op.ExecutionAnchor); err != nil {
			return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
		}
		records = append(records, executionAnchorRecord)
	}
	for _, r := range records {
		if r.SchemaVersion != SchemaVersion {
			return fail(result, StatusUnverifiable, ReasonUnsupportedFormat)
		}
	}

	result.DecisionID = decisionRecord.ID
	result.Asset, result.Symbol, result.PriceUSD = decision.Asset.MainnetMint, decision.Asset.Symbol, decision.Valuation.PriceUSD
	result.TransferSignature, result.TransferStatus, result.Cluster = execution.Signature, execution.Status, anchor.Cluster
	if _, err := solana.ParseSignature(execution.Signature); err != nil ||
		(execution.Status != TransferConfirmed && execution.Status != TransferFailed) {
		return fail(result, StatusDoesNotVerify, ReasonUnsupportedFormat)
	}

	checks := []func() string{
		func() string { return checkHashes(records) },
		func() string { return checkBindings(decisionRecord, anchorRecord, anchor, executionRecord, execution) },
		func() string {
			if hasExecutionAnchor {
				return checkAnchor(executionRecord, executionAnchorRecord, executionAnchor)
			}
			return ""
		},
		func() string {
			if decision.Verdict != "APPROVE" {
				return ReasonNotApproved
			}
			return ""
		},
		func() string { return checkQuote(op.QuoteCall, decision) },
	}
	for _, check := range checks {
		if reason := check(); reason != "" {
			return fail(result, StatusDoesNotVerify, reason)
		}
	}

	trusted, err := solana.ParseAddress(strings.TrimSpace(trustedGateway))
	if err != nil {
		return fail(result, StatusUnverifiable, ReasonNoTrustedGateway)
	}
	signers := []string{file.GatewayPubkey, anchor.Signer}
	if hasExecutionAnchor {
		signers = append(signers, executionAnchor.Signer)
	}
	for _, signer := range signers {
		if signer != trusted.String() {
			return fail(result, StatusDoesNotVerify, ReasonUntrustedSigner)
		}
	}
	result.Status = StatusVerified
	return result
}

// readTyped decodes a record of the bundle and its body.
func readTyped[T any](raw json.RawMessage) (record, T, error) {
	var body T
	rec, err := readBody(raw, &body)
	return rec, body, err
}

// readBody decodes the envelope strictly and the body of it into target.
func readBody(raw json.RawMessage, target any) (record, error) {
	var rec record
	if !hasContent(raw) {
		return rec, errors.New("bundle: record is missing")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rec); err != nil || decoder.More() {
		return record{}, errors.New("bundle: record is not an object with the documented fields")
	}
	if err := json.Unmarshal(rec.Body, target); err != nil {
		return record{}, errors.New("bundle: record body is not readable")
	}
	rec.raw = raw
	return rec, nil
}

func hasContent(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// recordHash is the SHA-256 of the canonical form of a record without its hash.
func recordHash(raw []byte) (string, error) {
	canonical, err := jcs.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(canonical, &fields); err != nil {
		return "", err
	}
	delete(fields, "hash")
	without, err := json.Marshal(fields)
	if err != nil {
		return "", err
	}
	again, err := jcs.Canonicalize(without)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(again)
	return hex.EncodeToString(sum[:]), nil
}

func checkHashes(records []record) string {
	for _, r := range records {
		hash, err := recordHash(r.raw)
		if err != nil || !hashPattern.MatchString(r.Hash) || hash != r.Hash {
			return ReasonHashMismatch
		}
	}
	return ""
}

// checkBindings requires the anchor to name the decision and the execution to
// be bound to it. A reader who fixed a hash after editing a record still fails
// here, because the records point at each other by hash.
func checkBindings(decision, anchorRecord record, anchor anchorBody, execution record, body executionBody) string {
	if reason := checkAnchor(decision, anchorRecord, anchor); reason != "" {
		return reason
	}
	if execution.Type != "execution" || execution.ID != executionIDPrefix+decision.ID ||
		body.DecisionID != decision.ID || body.DecisionHash != decision.Hash {
		return ReasonBrokenChain
	}
	return ""
}

// checkAnchor requires an anchor record to anchor exactly rec: its id, its
// hash and the memo text that carries both.
func checkAnchor(rec, anchorRecord record, anchor anchorBody) string {
	if anchorRecord.Type != "anchor" || anchorRecord.ID != anchorIDPrefix+rec.ID ||
		anchor.AnchoredID != rec.ID || anchor.AnchoredHash != rec.Hash ||
		anchor.Memo != AnchorPrefix+":"+rec.Hash+":"+rec.ID {
		return ReasonAnchorMismatch
	}
	return ""
}

// checkQuote requires the raw call to be the one the decision names, to hash to
// what the bundle says, and to carry, for the asset's mainnet mint, the price
// the decision used. A decision may not quote a price its own raw response does
// not show.
func checkQuote(call Call, decision decisionBody) string {
	sum := sha256.Sum256(call.Body)
	if call.ID == "" || call.ID != decision.Valuation.QuoteCallID || hex.EncodeToString(sum[:]) != call.BodySHA256 {
		return ReasonRawMismatch
	}
	if call.Endpoint != QuoteEndpoint || call.Status != 200 {
		return ReasonPriceMismatch
	}

	decoder := json.NewDecoder(bytes.NewReader(call.Body))
	decoder.UseNumber()
	var body coinGeckoPrice
	if err := decoder.Decode(&body); err != nil {
		return ReasonPriceMismatch
	}
	number, ok := body[decision.Asset.MainnetMint]["usd"]
	if !ok {
		return ReasonPriceMismatch
	}
	quoted, err := decimal.Parse(number.String())
	if err != nil {
		return ReasonPriceMismatch
	}
	used, err := decimal.Parse(decision.Valuation.PriceUSD)
	if err != nil || !used.Equal(quoted) {
		return ReasonPriceMismatch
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
