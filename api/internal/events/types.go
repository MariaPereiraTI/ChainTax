// Package events derives net-flow events for one wallet from Solana
// transactions. It never guesses: ambiguous transactions are left unclassified
// and every asset flow stays accountable.
package events

import (
	"math/big"
	"time"
)

// Event types.
const (
	TypeSwapOut    = "swap_out"
	TypeSwapIn     = "swap_in"
	TypePaymentOut = "payment_out"
	TypeInflow     = "inflow"
	TypeFee        = "fee"
)

// Unclassified reasons.
const (
	ReasonFailedTransaction = "failed_transaction"
	ReasonMultiAssetPattern = "multi_asset_pattern"
	ReasonMissingOwner      = "missing_owner"
	ReasonMissingData       = "missing_data"
)

// Asset kinds.
const (
	KindNative = "native"
	KindToken  = "token"
)

// Native SOL values.
const (
	NativeSymbol   = "SOL"
	NativeDecimals = 9
)

// Known Solana token mints.
const (
	WrappedSOLMint = "So11111111111111111111111111111111111111112"
	USDCMint       = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	USDTMint       = "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
)

var knownSymbols = map[string]string{
	WrappedSOLMint: "wSOL",
	USDCMint:       "USDC",
	USDTMint:       "USDT",
}

// Asset identifies the currency of a flow.
type Asset struct {
	Kind     string `json:"kind"`
	Mint     string `json:"mint,omitempty"`
	Symbol   string `json:"symbol,omitempty"`
	Decimals int    `json:"decimals"`
}

// Key returns a stable key used for grouping and event ids.
func (a Asset) Key() string {
	if a.Kind == KindNative {
		return NativeSymbol
	}
	return a.Mint
}

// Flow is a signed amount in the asset's smallest unit.
type Flow struct {
	Asset  Asset
	Amount *big.Int
}

// Event is one classified movement of an asset for the wallet.
type Event struct {
	ID        string     `json:"id"`
	Signature string     `json:"signature"`
	BlockTime *time.Time `json:"block_time,omitempty"`
	Type      string     `json:"type"`
	Asset     Asset      `json:"asset"`
	Amount    string     `json:"amount"`
	Flow      Flow       `json:"-"`
}

// Unclassified records a transaction that could not be classified safely.
// Flows are kept for the conservation check but are not part of the public
// contract.
type Unclassified struct {
	Signature string `json:"signature"`
	Reason    string `json:"reason"`
	Flows     []Flow `json:"-"`
}

// Result is the outcome of deriving events for one transaction.
type Result struct {
	Signature    string
	BlockTime    *time.Time
	Events       []Event
	Unclassified []Unclassified
	Quarantined  []Event
	TotalFlows   []Flow
}

func nativeAsset() Asset {
	return Asset{Kind: KindNative, Symbol: NativeSymbol, Decimals: NativeDecimals}
}

func tokenAsset(mint string, decimals int) Asset {
	return Asset{
		Kind:     KindToken,
		Mint:     mint,
		Symbol:   knownSymbols[mint],
		Decimals: decimals,
	}
}
