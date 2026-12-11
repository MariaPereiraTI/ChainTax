package prices

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/events"
)

// candlePeriod is the length of one hourly candle.
const candlePeriod = time.Hour

// coinIDs maps the supported token mints to CoinGecko coin ids. Wrapped SOL is
// SOL in a token account.
var coinIDs = map[string]string{
	events.WrappedSOLMint: "solana",
	events.USDCMint:       "usd-coin",
	events.USDTMint:       "tether",
}

const nativeCoinID = "solana"

// coinID resolves an asset mint; a nil mint is native SOL.
func coinID(mint *string) (string, bool) {
	if mint == nil {
		return nativeCoinID, true
	}
	id, ok := coinIDs[*mint]
	return id, ok
}

// candleKey identifies one candle. close is the Unix time the hour ends, which
// is how CoinGecko stamps it.
type candleKey struct {
	coin  string
	close int64
}

func keyAt(coin string, at time.Time) candleKey {
	return candleKey{coin: coin, close: at.UTC().Truncate(candlePeriod).Add(candlePeriod).Unix()}
}

func (k candleKey) closeTime() time.Time { return time.Unix(k.close, 0).UTC() }

func (k candleKey) openTime() time.Time { return k.closeTime().Add(-candlePeriod) }

func (k candleKey) endpoint() string { return "/coins/" + k.coin + "/ohlc/range" }

// params asks for exactly this hour, so the same candle always comes from the
// same request.
func (k candleKey) params() map[string]string {
	return map[string]string{
		"vs_currency": "usd",
		"interval":    "hourly",
		"from":        strconv.FormatInt(k.openTime().Unix(), 10),
		"to":          strconv.FormatInt(k.close, 10),
	}
}

// candle is one closed hour with the evidence of where it came from.
type candle struct {
	key                    candleKey
	open, high, low, close decimal.Decimal
	queriedAt              time.Time
	rawSHA256              string
}

// quote reads the candle for a trade made at the given time. A tie between the
// open and the close goes to the open.
func (c candle) quote(at time.Time) *Quote {
	point, distance := c.open, at.Sub(c.key.openTime())
	if toClose := c.key.closeTime().Sub(at); toClose < distance {
		point, distance = c.close, toClose
	}
	return &Quote{
		Point:     point,
		Lo:        c.low,
		Hi:        c.high,
		Endpoint:  c.key.endpoint(),
		Params:    c.key.params(),
		OpenTime:  c.key.openTime(),
		CloseTime: c.key.closeTime(),
		Distance:  distance,
		QueriedAt: c.queriedAt,
		RawSHA256: c.rawSHA256,
	}
}

// ohlcRowLength is [timestamp_ms, open, high, low, close].
const ohlcRowLength = 5

var errNoCandle = errors.New("no candle for the hour")

// parseCandle picks the row of the requested hour. Prices are read from their
// JSON text, never through floating point.
func parseCandle(raw []byte, key candleKey) (candle, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var rows [][]json.Number
	if err := decoder.Decode(&rows); err != nil {
		return candle{}, fmt.Errorf("decode candles: %w", err)
	}

	stamp := strconv.FormatInt(key.closeTime().UnixMilli(), 10)
	for _, row := range rows {
		if len(row) != ohlcRowLength {
			return candle{}, fmt.Errorf("candle row has %d fields, want %d", len(row), ohlcRowLength)
		}
		if row[0].String() != stamp {
			continue
		}
		return newCandle(key, row[1:])
	}
	return candle{}, errNoCandle
}

func newCandle(key candleKey, prices []json.Number) (candle, error) {
	var values [ohlcRowLength - 1]decimal.Decimal
	for i, literal := range prices {
		value, err := decimal.Parse(literal.String())
		if err != nil {
			return candle{}, fmt.Errorf("candle price: %w", err)
		}
		values[i] = value
	}
	result := candle{key: key, open: values[0], high: values[1], low: values[2], close: values[3]}
	if !result.consistent() {
		return candle{}, errors.New("candle prices are inconsistent")
	}
	return result, nil
}

// consistent requires 0 < low <= open, close <= high.
func (c candle) consistent() bool {
	within := func(price decimal.Decimal) bool {
		return price.Cmp(c.low) >= 0 && price.Cmp(c.high) <= 0
	}
	return c.low.Sign() > 0 && within(c.open) && within(c.close)
}
