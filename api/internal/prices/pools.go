package prices

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"chaintax/api/internal/decimal"
)

// Prices of tokens CoinGecko does not list come from liquidity pools. Anyone
// can create a pool and move its price, so a price from pools is never taken
// on one pool's word: it needs several liquid pools that agree on the hour, and
// the claim says it came from pools and lists every pool it looked at.
//
// The thresholds below are named parameters and their values still need
// calibration against more tokens.

const (
	// BasisPools marks a quote built from liquidity pools instead of the
	// aggregated CoinGecko candle.
	BasisPools = "pools"

	poolsEndpointPrefix  = "/onchain/networks/solana/tokens/"
	poolsEndpointSuffix  = "/pools"
	poolCandlePrefix     = "/onchain/networks/solana/pools/"
	poolCandleSuffix     = "/ohlcv/hour"
	poolListPage         = "1"
	poolCandleRowLength  = 6 // [open time, open, high, low, close, volume in USD]
	maxPoolsConsulted    = 4
	minAgreeingPools     = 2
	minPoolReserveText   = "5000"
	minPoolVolumeText    = "100"
	maxPoolDeviationText = "0.25"
)

// Why a consulted pool did not count towards the price.
const (
	DroppedNoCandle       = "no_candle"
	DroppedLowVolume      = "low_volume"
	DroppedFarFromMedian  = "far_from_median"
	DroppedNotEnoughPools = "not_enough_pools"
)

var (
	minPoolReserve   = constant(minPoolReserveText)
	minPoolVolume    = constant(minPoolVolumeText)
	maxPoolDeviation = constant(maxPoolDeviationText)
	half             = constant("0.5")
)

func constant(literal string) decimal.Decimal {
	value, err := decimal.Parse(literal)
	if err != nil {
		panic("prices: bad constant " + literal)
	}
	return value
}

// PoolEvidence describes one pool the price looked at. Candle fields are nil
// when the pool had no candle for the hour.
type PoolEvidence struct {
	Address string
	Reserve decimal.Decimal
	Volume  *decimal.Decimal
	Point   *decimal.Decimal
	Lo      *decimal.Decimal
	Hi      *decimal.Decimal
	// Used is true when the pool counted towards the price. Otherwise Dropped
	// says why.
	Used    bool
	Dropped string

	Endpoint  string
	Params    map[string]string
	QueriedAt time.Time
	RawSHA256 string
}

// pool is one entry of a token's pool list.
type pool struct {
	address string
	// side tells which token of the pool is the one asked about.
	side    string
	reserve decimal.Decimal
	created time.Time
}

// poolList is the answer to "which pools trade this token".
type poolList struct {
	pools     []pool
	queriedAt time.Time
	rawSHA256 string
}

// poolKey identifies the candle of one pool for one hour.
type poolKey struct {
	address string
	side    string
	close   int64
}

func (k poolKey) closeTime() time.Time { return time.Unix(k.close, 0).UTC() }
func (k poolKey) openTime() time.Time  { return k.closeTime().Add(-candlePeriod) }
func (k poolKey) endpoint() string     { return poolCandlePrefix + k.address + poolCandleSuffix }

// params asks for exactly this hour. before_timestamp includes the candle that
// opens at that instant, so the open time of the hour returns that hour.
func (k poolKey) params() map[string]string {
	return map[string]string{
		"aggregate":        "1",
		"limit":            "1",
		"currency":         "usd",
		"token":            k.side,
		"before_timestamp": strconv.FormatInt(k.openTime().Unix(), 10),
	}
}

// poolCandle is the hour of one pool. missing means the pool made no candle in
// that hour, which is an answer worth caching once the hour is old.
type poolCandle struct {
	candle
	volume  decimal.Decimal
	missing bool
}

func poolsEndpoint(mint string) string { return poolsEndpointPrefix + mint + poolsEndpointSuffix }

func poolsParams() map[string]string { return map[string]string{"page": poolListPage} }

// parsePools reads a token's pool list. Pools that do not trade the token, that
// repeat an address or that carry an address unfit for a path are skipped.
func parsePools(raw []byte, mint string) ([]pool, error) {
	var response struct {
		Data []struct {
			Attributes struct {
				Address string  `json:"address"`
				Created string  `json:"pool_created_at"`
				Reserve *string `json:"reserve_in_usd"`
			} `json:"attributes"`
			Relationships struct {
				Base  tokenRef `json:"base_token"`
				Quote tokenRef `json:"quote_token"`
			} `json:"relationships"`
		} `json:"data"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&response); err != nil {
		return nil, fmt.Errorf("decode pools: %w", err)
	}

	var pools []pool
	seen := map[string]bool{}
	for _, entry := range response.Data {
		a := entry.Attributes
		var side string
		switch mint {
		case entry.Relationships.Base.mint():
			side = "base"
		case entry.Relationships.Quote.mint():
			side = "quote"
		default:
			continue
		}
		if !mintPattern.MatchString(a.Address) || seen[a.Address] {
			continue
		}
		seen[a.Address] = true

		item := pool{address: a.Address, side: side}
		if a.Reserve != nil {
			if value, err := plainPrice(*a.Reserve, roundDown); err == nil {
				item.reserve = value
			}
		}
		if created, err := time.Parse(time.RFC3339, a.Created); err == nil {
			item.created = created.UTC()
		}
		pools = append(pools, item)
	}
	return pools, nil
}

// tokenRef is a relationship such as {"data":{"id":"solana_<mint>"}}.
type tokenRef struct {
	Data *struct {
		ID string `json:"id"`
	} `json:"data"`
}

func (t tokenRef) mint() string {
	if t.Data == nil {
		return ""
	}
	return strings.TrimPrefix(t.Data.ID, "solana_")
}

// parsePoolCandle picks the row of the requested hour. Prices are read from
// their JSON text, never through floating point.
func parsePoolCandle(raw []byte, key poolKey) (poolCandle, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var response struct {
		Data struct {
			Attributes struct {
				Rows [][]json.Number `json:"ohlcv_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := decoder.Decode(&response); err != nil {
		return poolCandle{}, fmt.Errorf("decode pool candles: %w", err)
	}

	stamp := strconv.FormatInt(key.openTime().Unix(), 10)
	for _, row := range response.Data.Attributes.Rows {
		if len(row) != poolCandleRowLength {
			return poolCandle{}, fmt.Errorf("pool candle row has %d fields, want %d", len(row), poolCandleRowLength)
		}
		if row[0].String() != stamp {
			continue
		}
		found, err := newCandle(candleKey{coin: key.address, close: key.close}, row[1:5])
		if err != nil {
			return poolCandle{}, err
		}
		volume, err := plainPrice(row[5].String(), roundDown)
		if err != nil {
			return poolCandle{}, fmt.Errorf("pool candle volume: %w", err)
		}
		return poolCandle{candle: found, volume: volume}, nil
	}
	return poolCandle{}, errNoCandle
}

// observation is a pool that has a candle for the hour.
type observation struct {
	pool    pool
	candle  poolCandle
	point   decimal.Decimal
	dropped string
}

// settle applies the fixed rules to the pools that have a candle and returns
// the pools that count, with why the others do not. The price needs
// minAgreeingPools of them; otherwise none counts.
//
// A pool is dropped when its hour volume is below the minimum, or when its
// point is farther from the median than maxPoolDeviation times the median. With
// two pools that disagree both are far from the median, so both go: nothing
// says which one is right.
func settle(observations []observation, at time.Time) (used []observation) {
	var traded []observation
	for i := range observations {
		o := &observations[i]
		o.point = o.candle.nearerEnd(at)
		if o.candle.volume.Cmp(minPoolVolume) < 0 {
			o.dropped = DroppedLowVolume
			continue
		}
		traded = append(traded, *o)
	}
	if len(traded) == 0 {
		return nil
	}

	reference := median(traded)
	for i := range observations {
		o := &observations[i]
		if o.dropped != "" {
			continue
		}
		distance := o.point.Sub(reference)
		if distance.Sign() < 0 {
			distance = distance.Neg()
		}
		// |point - median| > median x maxPoolDeviation.
		limit, err := reference.Mul(maxPoolDeviation)
		if err != nil || distance.Cmp(limit) > 0 {
			o.dropped = DroppedFarFromMedian
			continue
		}
		used = append(used, *o)
	}
	if len(used) < minAgreeingPools {
		for i := range observations {
			if observations[i].dropped == "" {
				observations[i].dropped = DroppedNotEnoughPools
			}
		}
		return nil
	}
	return used
}

// nearerEnd is the open or the close of the hour, whichever is nearer to the
// trade. A tie goes to the open.
func (c poolCandle) nearerEnd(at time.Time) decimal.Decimal {
	if c.key.closeTime().Sub(at) < at.Sub(c.key.openTime()) {
		return c.close
	}
	return c.open
}

// median returns the middle point, or the exact mean of the two in the middle.
func median(observations []observation) decimal.Decimal {
	points := make([]decimal.Decimal, len(observations))
	for i, o := range observations {
		points[i] = o.point
	}
	slices.SortFunc(points, func(a, b decimal.Decimal) int { return a.Cmp(b) })
	middle := len(points) / 2
	if len(points)%2 == 1 {
		return points[middle]
	}
	mean, err := points[middle-1].Add(points[middle]).Mul(half)
	if err != nil {
		return points[middle-1]
	}
	return mean
}

// priceFromPools claims the USD price of a token CoinGecko does not list.
func (s *Service) priceFromPools(ctx context.Context, mint string, at time.Time) Claim {
	hour := keyAt("", at)
	if s.now().Before(hour.closeTime()) {
		return noPrice(ReasonCandleNotClosed)
	}
	if s.client.apiKey.IsZero() {
		return noPrice(ReasonSourceUnavailable)
	}

	list, reason := s.pools.get(ctx, mint, func(ctx context.Context) (poolList, Reason) {
		return s.loadPoolList(ctx, mint)
	})
	if reason != "" {
		return noPrice(reason)
	}

	chosen := consult(list.pools, hour.openTime())
	if len(chosen) < minAgreeingPools {
		return noPrice(ReasonUnsupportedAsset)
	}

	type answer struct {
		candle poolCandle
		reason Reason
	}
	answers := make([]answer, len(chosen))
	var lookups sync.WaitGroup
	for i, item := range chosen {
		lookups.Go(func() {
			key := poolKey{address: item.address, side: item.side, close: hour.close}
			answers[i].candle, answers[i].reason = s.poolCandles.get(ctx, key, func(ctx context.Context) (poolCandle, Reason) {
				return s.loadPoolCandle(ctx, key)
			})
		})
	}
	lookups.Wait()

	var observations []observation
	evidence := make([]PoolEvidence, len(chosen))
	for i, item := range chosen {
		switch answers[i].reason {
		case "":
		case ReasonCandleNotClosed:
			return noPrice(ReasonCandleNotClosed)
		default:
			return noPrice(ReasonSourceUnavailable)
		}
		evidence[i] = PoolEvidence{
			Address:   item.address,
			Reserve:   item.reserve,
			Endpoint:  poolCandlePrefix + item.address + poolCandleSuffix,
			Params:    poolKey{address: item.address, side: item.side, close: hour.close}.params(),
			QueriedAt: answers[i].candle.queriedAt,
			RawSHA256: answers[i].candle.rawSHA256,
		}
		if answers[i].candle.missing {
			evidence[i].Dropped = DroppedNoCandle
			continue
		}
		observations = append(observations, observation{pool: item, candle: answers[i].candle})
	}

	used := settle(observations, at)
	attachOutcome(evidence, observations)
	if len(used) == 0 {
		return noPrice(ReasonUnsupportedAsset)
	}
	return Claim{Quote: poolQuote(mint, hour, at, list, used, evidence)}
}

// consult picks the pools worth asking about: the ones that already existed when
// the hour opened and hold at least the minimum reserve, deepest first.
func consult(pools []pool, open time.Time) []pool {
	var eligible []pool
	for _, item := range pools {
		if item.created.IsZero() || item.created.After(open) || item.reserve.Cmp(minPoolReserve) < 0 {
			continue
		}
		eligible = append(eligible, item)
	}
	slices.SortFunc(eligible, func(a, b pool) int {
		if byReserve := b.reserve.Cmp(a.reserve); byReserve != 0 {
			return byReserve
		}
		return strings.Compare(a.address, b.address)
	})
	if len(eligible) > maxPoolsConsulted {
		eligible = eligible[:maxPoolsConsulted]
	}
	return eligible
}

// attachOutcome copies each observation's numbers and verdict into its evidence.
func attachOutcome(evidence []PoolEvidence, observations []observation) {
	byAddress := map[string]observation{}
	for _, o := range observations {
		byAddress[o.pool.address] = o
	}
	for i := range evidence {
		o, ok := byAddress[evidence[i].Address]
		if !ok {
			continue
		}
		volume, point, lo, hi := o.candle.volume, o.point, o.candle.low, o.candle.high
		evidence[i].Volume, evidence[i].Point, evidence[i].Lo, evidence[i].Hi = &volume, &point, &lo, &hi
		evidence[i].Dropped = o.dropped
		evidence[i].Used = o.dropped == ""
	}
}

// poolQuote joins the pools that count: the median of their points inside the
// widest range they saw. The trade happened within the hour, so the lowest low
// and the highest high of the hour cover where it could have been.
func poolQuote(mint string, hour candleKey, at time.Time, list poolList, used []observation, evidence []PoolEvidence) *Quote {
	lo, hi := used[0].candle.low, used[0].candle.high
	queriedAt := list.queriedAt
	for _, o := range used {
		if o.candle.low.Cmp(lo) < 0 {
			lo = o.candle.low
		}
		if o.candle.high.Cmp(hi) > 0 {
			hi = o.candle.high
		}
	}
	for _, item := range evidence {
		if item.QueriedAt.After(queriedAt) {
			queriedAt = item.QueriedAt
		}
	}

	nearest := at.Sub(hour.openTime())
	if toClose := hour.closeTime().Sub(at); toClose < nearest {
		nearest = toClose
	}
	return &Quote{
		Point:     median(used),
		Lo:        lo,
		Hi:        hi,
		Endpoint:  poolsEndpoint(mint),
		Params:    poolsParams(),
		OpenTime:  hour.openTime(),
		CloseTime: hour.closeTime(),
		Distance:  nearest,
		QueriedAt: queriedAt,
		RawSHA256: list.rawSHA256,
		Basis:     BasisPools,
		Pools:     evidence,
	}
}

// loadPoolList asks which pools trade a token, stores the answer and reads it.
func (s *Service) loadPoolList(ctx context.Context, mint string) (poolList, Reason) {
	raw, err := s.client.get(ctx, poolsEndpoint(mint), poolsParams())
	if err != nil {
		return poolList{}, s.poolsUnavailable("pool list", mint, err)
	}
	queriedAt := s.now().UTC().Truncate(time.Second)
	hash, err := s.keep(ctx, raw)
	if err != nil {
		return poolList{}, s.poolsUnavailable("pool list", mint, err)
	}
	pools, err := parsePools(raw, mint)
	if err != nil {
		return poolList{}, s.poolsUnavailable("pool list", mint, err)
	}
	return poolList{pools: pools, queriedAt: queriedAt, rawSHA256: hash}, ""
}

// loadPoolCandle asks for one pool's hour, stores the answer and reads it.
func (s *Service) loadPoolCandle(ctx context.Context, key poolKey) (poolCandle, Reason) {
	raw, err := s.client.get(ctx, key.endpoint(), key.params())
	if err != nil {
		return poolCandle{}, s.poolsUnavailable("pool candle", key.address, err)
	}
	queriedAt := s.now().UTC().Truncate(time.Second)
	hash, err := s.keep(ctx, raw)
	if err != nil {
		return poolCandle{}, s.poolsUnavailable("pool candle", key.address, err)
	}

	found, err := parsePoolCandle(raw, key)
	switch {
	case errors.Is(err, errNoCandle):
		// A pool with no trade in the hour has no candle. Right after the
		// hour closes the source may still be catching up.
		if s.now().Sub(key.closeTime()) < publishGrace {
			return poolCandle{}, ReasonCandleNotClosed
		}
		return poolCandle{candle: candle{queriedAt: queriedAt, rawSHA256: hash}, missing: true}, ""
	case err != nil:
		return poolCandle{}, s.poolsUnavailable("pool candle", key.address, err)
	}
	found.queriedAt, found.rawSHA256 = queriedAt, hash
	return found, ""
}

func (s *Service) poolsUnavailable(what, subject string, err error) Reason {
	s.logger.Warn("pool price unavailable", "what", what, "subject", subject, "error", err)
	return ReasonSourceUnavailable
}
