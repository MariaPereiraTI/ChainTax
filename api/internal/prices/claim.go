// Package prices turns an asset and a trade time into a price claim backed by
// the CoinGecko hourly candle of that hour. It never guesses: when there is no
// candle it says why.
package prices

import (
	"time"

	"chaintax/api/internal/decimal"
)

// Proof levels from the v1 contract.
const (
	ProofReference = "reference"
	ProofNone      = "no_price"
)

// Granularity is the candle size of every quote.
const Granularity = "1h"

// Provider names the price source in a claim.
const Provider = "coingecko"

// Reason explains why a claim has no price. The values come from the v1
// contract.
type Reason string

// No-price reasons.
const (
	ReasonUnsupportedAsset  Reason = "unsupported_asset"
	ReasonCandleNotClosed   Reason = "candle_not_closed"
	ReasonMissingBlockTime  Reason = "missing_block_time"
	ReasonNoData            Reason = "no_data"
	ReasonSourceUnavailable Reason = "source_unavailable"
)

// Claim is the price evidence for one asset at one instant. Quote is nil when
// there is no price, and Reason is empty when there is one.
type Claim struct {
	Quote  *Quote
	Reason Reason
}

// ProofLevel reports how much the claim proves.
func (c Claim) ProofLevel() string {
	if c.Quote == nil {
		return ProofNone
	}
	return ProofReference
}

// Quote is a USD unit price with the range it moved in during the trade hour.
type Quote struct {
	// Point is the open or the close of the candle, whichever is nearer to
	// the trade.
	Point decimal.Decimal
	// Lo and Hi are the low and the high of the candle.
	Lo decimal.Decimal
	Hi decimal.Decimal

	Endpoint  string
	Params    map[string]string
	OpenTime  time.Time
	CloseTime time.Time
	// Distance separates the trade from the time of Point.
	Distance  time.Duration
	QueriedAt time.Time
	// RawSHA256 identifies the stored response body.
	RawSHA256 string

	// Basis is BasisPools when the price comes from liquidity pools and empty
	// for the aggregated candle. Pools then lists every pool consulted.
	Basis string
	Pools []PoolEvidence
}

func noPrice(reason Reason) Claim {
	return Claim{Reason: reason}
}
