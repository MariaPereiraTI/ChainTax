// Package bundle verifies a Circuit Breaker evidence bundle on its own (flow A,
// technical document §11.2, RF-18). A bundle that verifies raises the price of
// the matching transfer to proven; one that does not stays reference with the
// reason and is never hidden.
//
// The bundle format is not fixed yet on the Circuit Breaker side (cbctl
// export is proposed). Everything this package assumes about it is in this
// file, so the real format replaces one place. See docs/circuit-breaker.md.
package bundle

import (
	"encoding/json"

	"chaintax/api/internal/ledger"
)

// FormatVersion is the bundle format this verifier reads. Assumption A1.
const FormatVersion = "scb-evidence/1"

// AnchorPrefix starts the Memo text of an anchor: scb1:<hash>:<id>
// (technical document glossary).
const AnchorPrefix = "scb1"

// MemoProgramID is the SPL Memo program the anchor is written with.
const MemoProgramID = "MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr"

// Bundle is one exported operation (technical document §11.4: decision,
// anchor, quote_raw, execution, gateway_pubkey).
type Bundle struct {
	Format string `json:"format"`
	// GatewayPubkey is the base58 ed25519 key of the gateway. Assumption A2.
	GatewayPubkey string        `json:"gateway_pubkey"`
	Decision      ledger.Record `json:"decision"`
	Anchor        ledger.Record `json:"anchor"`
	// Execution is nil when the transfer was not executed; the bundle then
	// matches nothing (§11.4).
	Execution *ledger.Record `json:"execution"`
	// QuoteRaw is the exact CoinGecko response body, base64. Assumption A3.
	QuoteRaw string `json:"quote_raw"`
	// Signatures maps a record id to the gateway's base64 ed25519 signature
	// of that record's record_hash text. Assumption A4.
	Signatures map[string]string `json:"signatures"`
}

// DecisionPayload is what the verifier reads from the decision record.
// Assumption A5.
type DecisionPayload struct {
	// Asset is the token mint, or "SOL" for native SOL.
	Asset string `json:"asset"`
	// Coin is the CoinGecko id the quote was asked for.
	Coin string `json:"coin"`
	// PriceUSD is the unit price the decision used, a decimal string.
	PriceUSD string `json:"price_usd"`
	// QuoteRawSHA256 is the SHA-256 of the raw quote body, lowercase hex.
	QuoteRawSHA256 string `json:"quote_raw_sha256"`
}

// AnchorPayload is what the verifier reads from the anchor record.
// Assumption A6: the anchor record follows the decision in a chain.
type AnchorPayload struct {
	Memo        string `json:"memo"`
	TxSignature string `json:"tx_signature"`
	Network     string `json:"network"`
}

// ExecutionPayload is what the verifier reads from the execution record.
// Assumption A6: the execution record follows the anchor.
type ExecutionPayload struct {
	DecisionID  string `json:"decision_id"`
	TxSignature string `json:"tx_signature"`
}

// coinGeckoPrice is the body of /simple/price: {"<coin>":{"usd":<number>}}.
// Assumption A7.
type coinGeckoPrice map[string]map[string]json.Number
