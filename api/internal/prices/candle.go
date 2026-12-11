package prices

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"time"

	"chaintax/api/internal/decimal"
)

// candlePeriod is the length of one hourly candle.
const candlePeriod = time.Hour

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
		// Without it CoinGecko rounds the candle, which narrows the range
		// and leaves cheap tokens with three digits.
		"precision": "full",
		"from":      strconv.FormatInt(k.openTime().Unix(), 10),
		"to":        strconv.FormatInt(k.close, 10),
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
	// Open, high, low, close: the range is rounded outward.
	modes := [ohlcRowLength - 1]rounding{roundHalfEven, roundUp, roundDown, roundHalfEven}
	var values [ohlcRowLength - 1]decimal.Decimal
	for i, literal := range prices {
		value, err := plainPrice(literal.String(), modes[i])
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

const (
	// priceDecimals is the most fraction digits a price keeps, which leaves
	// room for the 12 of a token amount within decimal.MaxScale.
	priceDecimals = 24
	// maxExponent bounds the notation of a price; real ones are far smaller.
	maxExponent = 40
)

// numberPattern is a non-negative JSON number: digits, fraction and exponent.
var numberPattern = regexp.MustCompile(`^([0-9]+)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]{1,3}))?$`)

// plainPrice turns a JSON number, which may use an exponent, into an exact
// decimal. Only a price with more than priceDecimals places is rounded.
func plainPrice(literal string, mode rounding) (decimal.Decimal, error) {
	parts := numberPattern.FindStringSubmatch(literal)
	if parts == nil || len(literal) > decimal.MaxLiteralLength {
		return decimal.Decimal{}, fmt.Errorf("invalid price %q", literal)
	}
	exponent := 0
	if parts[3] != "" {
		exponent, _ = strconv.Atoi(parts[3])
	}
	if exponent > maxExponent || exponent < -maxExponent {
		return decimal.Decimal{}, fmt.Errorf("price exponent out of range in %q", literal)
	}

	units, ok := new(big.Int).SetString(parts[1]+parts[2], 10)
	if !ok {
		return decimal.Decimal{}, fmt.Errorf("invalid price %q", literal)
	}
	scale := len(parts[2]) - exponent
	switch {
	case scale < 0:
		units.Mul(units, pow10(-scale))
		scale = 0
	case scale > priceDecimals:
		units = divide(units, pow10(scale-priceDecimals), mode)
		scale = priceDecimals
	}
	return decimal.FromUnits(units, scale)
}

func pow10(exponent int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exponent)), nil)
}
