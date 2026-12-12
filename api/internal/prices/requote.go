package prices

import (
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"
)

// Requote rebuilds the quote of an aggregated candle from the response bytes
// that were stored when the price was claimed. It makes no request and reads no
// clock: the same bytes, request and trade time always give the same quote.
//
// It refuses a claim that does not describe the request the service would have
// made for that trade, so a claim cannot cite a body it never came from.
// queriedAt is taken from the claim, because when the source was asked is not
// in the body.
//
// What it cannot check: the body does not name its coin, so the coin in the
// endpoint is the claim's word. Prices, range, hour and hash are all checked
// against the bytes; which coin the bytes belong to is not.
func Requote(raw []byte, endpoint string, params map[string]string, at, queriedAt time.Time) (*Quote, error) {
	coin, ok := coinOfEndpoint(endpoint)
	if !ok {
		return nil, fmt.Errorf("requote: %q is not a candle endpoint", endpoint)
	}
	closing, err := strconv.ParseInt(params["to"], 10, 64)
	if err != nil {
		return nil, errors.New("requote: the request has no valid close time")
	}
	key := candleKey{coin: coin, close: closing}
	if key != keyAt(coin, at) {
		return nil, errors.New("requote: the request is for another hour than the trade")
	}
	if !maps.Equal(params, key.params()) {
		return nil, errors.New("requote: the request is not the one made for this candle")
	}

	found, err := parseCandle(raw, key)
	if err != nil {
		return nil, fmt.Errorf("requote: %w", err)
	}
	found.queriedAt, found.rawSHA256 = queriedAt, sha256Hex(raw)
	return found.quote(at), nil
}

// coinOfEndpoint returns the coin of "/coins/<id>/ohlc/range".
func coinOfEndpoint(endpoint string) (string, bool) {
	rest, ok := strings.CutPrefix(endpoint, "/coins/")
	if !ok {
		return "", false
	}
	coin, ok := strings.CutSuffix(rest, "/ohlc/range")
	if !ok || !isCoinID(coin) {
		return "", false
	}
	return coin, true
}

// KnownCoin is the coin that prices an asset without asking the source which
// coin it is. A network with no market (devnet, or one not named) has only the devnet table. On mainnet: native SOL, wrapped SOL, USDC and USDT. On devnet:
// native SOL, wrapped SOL and the USDC of devnet. A nil mint is native SOL.
func KnownCoin(network string, mint *string) (string, bool) {
	if mint == nil {
		return nativeCoinID, true
	}
	id, ok := coinsOf(network)[*mint]
	return id, ok
}

// CandleEndpoint is the request path of the aggregated candle of a coin.
func CandleEndpoint(coin string) string {
	return candleKey{coin: coin}.endpoint()
}
