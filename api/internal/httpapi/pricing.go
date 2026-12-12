package httpapi

import (
	"context"
	"sync"
	"time"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/events"
	"chaintax/api/internal/prices"
)

// DefaultPricingTimeout bounds the price lookups of one page. Added to the 20
// seconds the wallet read may take, it stays below the server write timeout.
const DefaultPricingTimeout = 8 * time.Second

// Pricer claims the USD price of one asset at one instant. A nil mint is native
// SOL. It does not fail: a missing price comes with its reason.
type Pricer interface {
	Price(ctx context.Context, mint *string, at *time.Time) prices.Claim
}

// attachPrices fills the price claim of every event and fee of a page. All
// lookups run together under one deadline, and one that fails leaves only its
// own claim without a price.
func (s *Server) attachPrices(ctx context.Context, transactions []transactionResponse) {
	ctx, cancel := context.WithTimeout(ctx, s.pricingTimeout)
	defer cancel()

	var lookups sync.WaitGroup
	attach := func(target *priceClaim, asset events.Asset, amount string, at *time.Time) {
		lookups.Go(func() { *target = s.claim(ctx, asset, amount, at) })
	}
	for i := range transactions {
		transaction := &transactions[i]
		for j := range transaction.Events {
			event := &transaction.Events[j]
			attach(&event.Price, event.Asset, event.Amount, transaction.BlockTime)
		}
		if transaction.Fee != nil {
			sol := events.Asset{Kind: events.KindNative}
			attach(&transaction.Fee.Price, sol, transaction.Fee.Amount, transaction.BlockTime)
		}
	}
	lookups.Wait()
}

// claim prices one amount of an asset.
func (s *Server) claim(ctx context.Context, asset events.Asset, amount string, at *time.Time) priceClaim {
	var mint *string
	if asset.Kind != events.KindNative {
		// A nil mint means SOL to the pricer, so a token must carry its own.
		if asset.Mint == nil {
			return unpriced(prices.ReasonUnsupportedAsset)
		}
		mint = asset.Mint
	}

	found := s.prices.Price(ctx, mint, at)
	if found.Quote == nil {
		return unpriced(found.Reason)
	}
	claim, err := referenceClaim(found.Quote, amount, prices.ValuationOf(s.network, mint))
	if err != nil {
		s.logger.Error("price value failed", "request_id", requestIDFrom(ctx), "error", err)
		return unpriced(prices.ReasonSourceUnavailable)
	}
	return claim
}

func unpriced(reason prices.Reason) priceClaim {
	text := string(reason)
	return priceClaim{ProofLevel: prices.ProofNone, Reason: &text}
}

// referenceClaim renders a quote and the value of the amount at that quote.
// valuation says what the price is of when it is not the asset's own.
func referenceClaim(quote *prices.Quote, amount string, valuation prices.Valuation) (priceClaim, error) {
	quantity, err := decimal.Parse(amount)
	if err != nil {
		return priceClaim{}, err
	}
	value, err := quote.Value(quantity)
	if err != nil {
		return priceClaim{}, err
	}

	point, lo, hi := quote.Point.String(), quote.Lo.String(), quote.Hi.String()
	distance := int64(quote.Distance / time.Second)
	granularity := prices.Granularity
	queriedAt := quote.QueriedAt
	rawHash := quote.RawSHA256
	claim := priceClaim{
		ProofLevel: prices.ProofReference,
		PointUSD:   &point,
		LoUSD:      &lo,
		HiUSD:      &hi,
		ValueUSD: &valueUSD{
			Point: value.Point.String(),
			Lo:    value.Lo.String(),
			Hi:    value.Hi.String(),
		},
		Source: &priceSource{
			Provider: prices.Provider,
			Endpoint: quote.Endpoint,
			Params:   quote.Params,
		},
		Candle:          &candle{OpenTime: quote.OpenTime, CloseTime: quote.CloseTime},
		DistanceSeconds: &distance,
		Granularity:     &granularity,
		QueriedAt:       &queriedAt,
		RawHash:         &rawHash,
	}
	if quote.Basis != "" {
		basis := quote.Basis
		claim.Basis = &basis
		claim.Pools = poolClaims(quote.Pools)
	}
	if valuation.Network != "" {
		claim.ValuationNetwork = &valuation.Network
	}
	if valuation.Mint != "" {
		claim.ValuationMint = &valuation.Mint
	}
	return claim, nil
}

// poolClaims renders the pools a quote looked at, in the order it kept them.
func poolClaims(pools []prices.PoolEvidence) []poolClaim {
	text := func(value *decimal.Decimal) *string {
		if value == nil {
			return nil
		}
		s := value.String()
		return &s
	}
	claims := make([]poolClaim, len(pools))
	for i, pool := range pools {
		queriedAt := pool.QueriedAt
		claims[i] = poolClaim{
			Address:    pool.Address,
			ReserveUSD: pool.Reserve.String(),
			VolumeUSD:  text(pool.Volume),
			PointUSD:   text(pool.Point),
			LoUSD:      text(pool.Lo),
			HiUSD:      text(pool.Hi),
			Used:       pool.Used,
			Source:     priceSource{Provider: prices.Provider, Endpoint: pool.Endpoint, Params: pool.Params},
			QueriedAt:  &queriedAt,
			RawHash:    pool.RawSHA256,
		}
		if pool.Dropped != "" {
			dropped := pool.Dropped
			claims[i].Dropped = &dropped
		}
	}
	return claims
}
