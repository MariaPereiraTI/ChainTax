package prices

import (
	"chaintax/api/internal/events"
	"chaintax/api/internal/solana"
)

// Valuation says what a price is the price of when it is not the asset's own.
// Devnet has no market, so a devnet price is the mainnet price of the same
// asset. The zero value is a price of the asset itself (a network with a market).
type Valuation struct {
	// Network is where the price was observed, empty when it is the asset's own.
	Network string
	// Mint is the mainnet mint the price is of, set only when it differs from
	// the mint of the asset (the USDC of devnet is valued as the USDC of
	// mainnet). Native SOL and wrapped SOL, which share one mint, leave it empty.
	Mint string
}

// ValuationOf is the valuation of the price of an asset on a network. A nil
// mint is native SOL.
func ValuationOf(network string, mint *string) Valuation {
	if solana.HasMarket(network) {
		return Valuation{}
	}
	valuation := Valuation{Network: solana.NetworkMainnet}
	if mint != nil && *mint == events.DevnetUSDCMint {
		valuation.Mint = events.USDCMint
	}
	return valuation
}
