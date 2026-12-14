package solana

import (
	"encoding/json"
	"time"
)

const (
	// CommitmentConfirmed matches the node's confirmed commitment.
	CommitmentConfirmed = "confirmed"
	// MaxSignaturesPerPage is the RPC limit for getSignaturesForAddress.
	MaxSignaturesPerPage = 1000
)

// SignatureInfo is one entry of getSignaturesForAddress, newest first.
type SignatureInfo struct {
	Signature string          `json:"signature"`
	Slot      uint64          `json:"slot"`
	BlockTime *int64          `json:"blockTime"`
	Err       json.RawMessage `json:"err"`
	Memo      *string         `json:"memo"`
}

// TokenAmount mirrors uiTokenAmount without any float field.
type TokenAmount struct {
	Amount         string `json:"amount"`
	Decimals       int    `json:"decimals"`
	UiAmountString string `json:"uiAmountString"`
}

// TokenBalance is one entry of meta.preTokenBalances or postTokenBalances.
type TokenBalance struct {
	AccountIndex  int         `json:"accountIndex"`
	Mint          string      `json:"mint"`
	Owner         *string     `json:"owner"`
	ProgramID     string      `json:"programId"`
	UiTokenAmount TokenAmount `json:"uiTokenAmount"`
}

// AccountKey is one message account, including lookup-table accounts.
type AccountKey struct {
	Pubkey   string `json:"pubkey"`
	Signer   bool   `json:"signer"`
	Writable bool   `json:"writable"`
	Source   string `json:"source,omitempty"`
}

// Instruction is a jsonParsed instruction.
type Instruction struct {
	ProgramID   string          `json:"programId"`
	Program     string          `json:"program"`
	Parsed      json.RawMessage `json:"parsed,omitempty"`
	Accounts    []string        `json:"accounts,omitempty"`
	Data        string          `json:"data,omitempty"`
	StackHeight *int            `json:"stackHeight,omitempty"`
}

// Message is the parsed transaction message.
type Message struct {
	AccountKeys  []AccountKey  `json:"accountKeys"`
	Instructions []Instruction `json:"instructions"`
}

// Transaction is the parsed transaction payload.
type Transaction struct {
	Signatures []string `json:"signatures"`
	Message    Message  `json:"message"`
}

// Meta holds balances and status of a transaction.
type Meta struct {
	Err               json.RawMessage `json:"err"`
	Fee               uint64          `json:"fee"`
	PreBalances       []uint64        `json:"preBalances"`
	PostBalances      []uint64        `json:"postBalances"`
	PreTokenBalances  []TokenBalance  `json:"preTokenBalances"`
	PostTokenBalances []TokenBalance  `json:"postTokenBalances"`
}

// TransactionResult is one getTransaction result with jsonParsed encoding.
type TransactionResult struct {
	Slot        uint64      `json:"slot"`
	BlockTime   *int64      `json:"blockTime"`
	Transaction Transaction `json:"transaction"`
	Meta        *Meta       `json:"meta"`
	Version     any         `json:"version"`
}

// TransactionRecord is the outcome of fetching one signature.
type TransactionRecord struct {
	Signature   string
	Slot        uint64
	BlockTime   *time.Time
	RawSHA256   string
	Unavailable bool
	Transaction *TransactionResult
}

// Coverage reports what the query could actually see.
type Coverage struct {
	OldestBlockTime   *time.Time `json:"oldest_block_time"`
	NewestBlockTime   *time.Time `json:"newest_block_time"`
	FetchedCount      int        `json:"fetched_count"`
	UnavailableCount  int        `json:"unavailable_count"`
	FailedDecodeCount int        `json:"failed_decode_count"`
	Truncated         bool       `json:"truncated"`
	// SkippedTokenAccounts counts token accounts above
	// MaxTokenAccountsPerQuery whose history was not read.
	SkippedTokenAccounts int `json:"skipped_token_accounts"`
}

// QueryResult is an ordered wallet query. Next is nil on the last page.
type QueryResult struct {
	Address      Address
	Transactions []TransactionRecord
	Coverage     Coverage
	Next         *Cursor
}
