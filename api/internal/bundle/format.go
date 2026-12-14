// Package bundle verifies a Circuit Breaker evidence bundle on its own (flow A,
// technical document §11.2, RF-18). A bundle that verifies, online, and whose
// transfer is in the wallet's history raises the price to proven; one that does
// not stays reference with the reason and is never hidden.
//
// The format is the one `cbctl export` writes (docs/EXPORT.md of the Circuit
// Breaker): this package reads it and imports nothing from that project. What
// the format is and what it proves are in docs/circuit-breaker.md.
package bundle

import "encoding/json"

// FormatVersion is the bundle format this verifier reads.
const FormatVersion = "cb-evidence/1"

// SchemaVersion is the schema_version of the records inside a bundle.
const SchemaVersion = 1

// AnchorPrefix starts the Memo text of an anchor: scb1:<hash>:<id>.
const AnchorPrefix = "scb1"

// MemoProgramID is the SPL Memo program the anchor is written with.
const MemoProgramID = "MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr"

// QuoteEndpoint is the Coingecko call a price is read from.
const QuoteEndpoint = "/simple/token_price/solana"

// Record id prefixes of the Circuit Breaker.
const (
	anchorIDPrefix    = "anc_"
	executionIDPrefix = "exe_"
)

// Execution statuses.
const (
	// TransferConfirmed: the transfer landed.
	TransferConfirmed = "CONFIRMED"
	// TransferFailed: the transfer was sent and failed on the network.
	TransferFailed = "FAILED"
)

// File is what `cbctl export` writes: one or more operations.
type File struct {
	Format     string `json:"format"`
	ExportedAt string `json:"exported_at"`
	// GatewayPubkey is the key the exporter says signed the anchors. It is a
	// claim: the reader brings the key it trusts.
	GatewayPubkey string      `json:"gateway_pubkey"`
	Operations    []Operation `json:"operations"`
	// Skipped lists the decisions the exporter left out, with its reason.
	Skipped []Skipped `json:"skipped"`
}

// Skipped is a decision that is not an operation of the file.
type Skipped struct {
	DecisionID string `json:"decision_id"`
	Reason     string `json:"reason"`
}

// Operation is one approved decision that became a transfer. The records are
// kept as the bytes the Circuit Breaker stored, so they can be re-hashed.
type Operation struct {
	DecisionID     string          `json:"decision_id"`
	Decision       json.RawMessage `json:"decision"`
	DecisionAnchor json.RawMessage `json:"decision_anchor"`
	Execution      json.RawMessage `json:"execution"`
	// ExecutionAnchor is null while the execution is not anchored.
	ExecutionAnchor json.RawMessage `json:"execution_anchor"`
	QuoteCall       Call            `json:"quote_call"`
}

// Call is the raw Coingecko call the price came from.
type Call struct {
	ID        string            `json:"id"`
	Endpoint  string            `json:"endpoint"`
	Params    map[string]string `json:"params"`
	FetchedAt string            `json:"fetched_at"`
	Status    int               `json:"status"`
	// Body is the exact response body (base64 in the file).
	Body       []byte `json:"body"`
	BodySHA256 string `json:"body_sha256"`
}

// record is the envelope of every Circuit Breaker record. Its hash is the
// SHA-256 of the canonical form of every field except hash.
type record struct {
	SchemaVersion int             `json:"schema_version"`
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	CreatedAt     string          `json:"created_at"`
	PrevHash      string          `json:"prev_hash"`
	Body          json.RawMessage `json:"body"`
	Hash          string          `json:"hash"`

	// raw is the record as it appeared in the file, for hashing.
	raw json.RawMessage
}

// decisionBody is what the verifier reads from a decision.
type decisionBody struct {
	Verdict string `json:"verdict"`
	Asset   struct {
		MainnetMint string `json:"mainnet_mint"`
		Symbol      string `json:"symbol"`
	} `json:"asset"`
	Valuation struct {
		PriceUSD    string `json:"price_usd"`
		QuoteCallID string `json:"quote_call_id"`
	} `json:"valuation"`
}

// anchorBody is what the verifier reads from an anchor.
type anchorBody struct {
	AnchoredID   string `json:"anchored_id"`
	AnchoredHash string `json:"anchored_hash"`
	Memo         string `json:"memo"`
	Signature    string `json:"signature"`
	Slot         uint64 `json:"slot"`
	Signer       string `json:"signer"`
	Cluster      string `json:"cluster"`
}

// executionBody is what the verifier reads from an execution.
type executionBody struct {
	DecisionID   string `json:"decision_id"`
	DecisionHash string `json:"decision_hash"`
	Signature    string `json:"signature"`
	Status       string `json:"status"`
}

// coinGeckoPrice is the body of /simple/token_price/solana:
// {"<mint>":{"usd":<number>,"last_updated_at":<number>}}.
type coinGeckoPrice map[string]map[string]json.Number
