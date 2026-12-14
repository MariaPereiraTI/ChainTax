// Package events derives the owner's net flows for one Solana transaction and
// classifies it the way the v1 contract describes. It never guesses: a shape it
// does not recognise is unclassified and stays out of the totals.
package events

import (
	"math/big"
	"time"
)

// Transaction kinds from the v1 contract.
const (
	KindSwap         = "swap"
	KindPayment      = "payment"
	KindReceipt      = "receipt"
	KindFee          = "fee"
	KindUnclassified = "unclassified"
)

// Reasons an event stays out of the USD totals. Every event with InTotals
// false carries one.
const (
	// ExcludedUnclassified marks the events of an unclassified transaction.
	ExcludedUnclassified = "unclassified"
	// ExcludedAccountRent marks SOL locked in, or refunded from, a token account
	// the owner opened or closed: a deposit, not a payment.
	ExcludedAccountRent = "account_rent"
	// ExcludedSOLWrap marks SOL turning into wrapped SOL or back: the same
	// value changing form, not a trade.
	ExcludedSOLWrap = "sol_wrap"
	// ExcludedLiquidity marks the shape of a liquidity deposit or withdrawal:
	// several assets one way and one token the other.
	ExcludedLiquidity = "liquidity"
)

// Directions of one event, from the owner's point of view.
const (
	DirectionIn  = "in"
	DirectionOut = "out"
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
	// DevnetUSDCMint is the USDC Circle's faucet mints on devnet. It is a
	// different token from USDCMint and has no market of its own.
	DevnetUSDCMint = "4zMMC9srt5Ri5X14GAgXhaHii3GnPAEERYPJgZJDncDU"
	USDTMint       = "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
)

var knownSymbols = map[string]string{
	WrappedSOLMint: "wSOL",
	USDCMint:       "USDC",
	DevnetUSDCMint: "USDC",
	USDTMint:       "USDT",
}

// Asset identifies the currency of a flow. Mint and Symbol are null in JSON
// when they do not apply.
type Asset struct {
	Kind     string  `json:"kind"`
	Mint     *string `json:"mint"`
	Symbol   *string `json:"symbol"`
	Decimals int     `json:"decimals"`
}

// Key returns a stable key used for grouping and conservation checks.
func (a Asset) Key() string {
	if a.Kind == KindNative {
		return NativeSymbol
	}
	if a.Mint == nil {
		return ""
	}
	return *a.Mint
}

// Flow is a signed amount in the asset's smallest unit.
type Flow struct {
	Asset  Asset
	Amount *big.Int
}

// Event is one movement of an asset for the wallet.
type Event struct {
	ID        string `json:"id"`
	Direction string `json:"direction"`
	Asset     Asset  `json:"asset"`
	Amount    string `json:"amount"`
	InTotals  bool   `json:"in_totals"`
	// ExcludedReason is empty when InTotals is true.
	ExcludedReason string `json:"excluded_reason,omitempty"`
	flow           Flow
}

// Fee is the network fee the owner paid, in SOL.
type Fee struct {
	Amount string
	amount *big.Int
}

// Transaction is one classified transaction about to leave the API.
type Transaction struct {
	Signature string
	Slot      uint64
	BlockTime *time.Time
	Succeeded bool
	Kind      string
	Events    []Event
	Fee       *Fee
	RawHash   string
}

func nativeAsset() Asset {
	symbol := NativeSymbol
	return Asset{Kind: KindNative, Symbol: &symbol, Decimals: NativeDecimals}
}

func tokenAsset(mint string, decimals int) Asset {
	asset := Asset{Kind: KindToken, Mint: &mint, Decimals: decimals}
	if symbol, ok := knownSymbols[mint]; ok {
		asset.Symbol = &symbol
	}
	return asset
}
