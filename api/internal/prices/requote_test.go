package prices

import (
	"context"
	"net/http"
	"os"
	"reflect"
	"testing"
	"time"
)

// A quote rebuilt from the stored body must be the quote the service made from
// the same body, field by field, for every recorded candle.
func TestRequoteRebuildsTheQuoteTheServiceMade(t *testing.T) {
	cases := []struct {
		name    string
		handler func(*testing.T) http.HandlerFunc
		mint    *string
	}{
		{name: "sol", handler: func(t *testing.T) http.HandlerFunc { return serveFile(t, solFixture) }},
		{name: "usdc", handler: func(t *testing.T) http.HandlerFunc { return serveFile(t, usdcFixture) }, mint: &usdcMint},
		// The candle writes its prices with exponents, which the quote must read exactly.
		{name: "bonk", handler: func(t *testing.T) http.HandlerFunc {
			return (&routes{}).serve(t, serveFile(t, bonkLookup))
		}, mint: &bonkMint},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.handler(t))
			for _, offset := range []time.Duration{0, 22 * time.Minute, 31 * time.Minute, time.Hour - time.Second} {
				at := candleOpen.Add(offset)
				made := requireQuote(t, h.service.Price(context.Background(), tc.mint, &at))
				raw, err := h.store.Get(context.Background(), made.RawSHA256)
				if err != nil {
					t.Fatal(err)
				}

				got, err := Requote(raw, made.Endpoint, made.Params, at, made.QueriedAt)
				if err != nil {
					t.Fatalf("offset %s: %v", offset, err)
				}
				if !reflect.DeepEqual(got, made) {
					t.Fatalf("offset %s:\n got  %+v\n want %+v", offset, got, made)
				}
			}
		})
	}
}

func TestRequoteRefusesAClaimThatDoesNotMatchItsBody(t *testing.T) {
	raw, err := os.ReadFile(solFixture)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "/coins/solana/ohlc/range"
	params := func() map[string]string {
		return map[string]string{"vs_currency": "usd", "interval": "hourly", "precision": "full", "from": "1796911200", "to": "1796914800"}
	}
	edit := func(change func(map[string]string)) map[string]string {
		p := params()
		change(p)
		return p
	}
	at := tradeTime
	queried := queryTime

	if _, err := Requote(raw, endpoint, params(), at, queried); err != nil {
		t.Fatalf("the honest claim must rebuild: %v", err)
	}

	cases := []struct {
		name     string
		raw      []byte
		endpoint string
		params   map[string]string
		at       time.Time
	}{
		{name: "not a coin path", raw: raw, endpoint: "/coins/../list", params: params(), at: at},
		{name: "another endpoint", raw: raw, endpoint: "/coins/solana/market_chart", params: params(), at: at},
		{name: "a different hour than the trade", raw: raw, endpoint: endpoint, params: params(), at: at.Add(time.Hour)},
		{name: "a changed parameter", raw: raw, endpoint: endpoint, params: edit(func(p map[string]string) { p["precision"] = "2" }), at: at},
		{name: "an extra parameter", raw: raw, endpoint: endpoint, params: edit(func(p map[string]string) { p["x"] = "1" }), at: at},
		{name: "a missing parameter", raw: raw, endpoint: endpoint, params: edit(func(p map[string]string) { delete(p, "from") }), at: at},
		{name: "a close that is not a number", raw: raw, endpoint: endpoint, params: edit(func(p map[string]string) { p["to"] = "soon" }), at: at},
		{name: "a body with no candle for the hour", raw: []byte(`[[1796911200000,1,2,0.5,1]]`), endpoint: endpoint, params: params(), at: at},
		{name: "a body that is not candles", raw: []byte(`{"error":"x"}`), endpoint: endpoint, params: params(), at: at},
		{name: "an empty body", raw: nil, endpoint: endpoint, params: params(), at: at},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if quote, err := Requote(tc.raw, tc.endpoint, tc.params, tc.at, queried); err == nil {
				t.Fatalf("expected an error, got %+v", quote)
			}
		})
	}
}

// The hash of the quote is the hash of the bytes that were read, so a body that
// was swapped can never keep the old hash.
func TestRequoteHashesTheBodyItRead(t *testing.T) {
	raw, err := os.ReadFile(solFixture)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := Requote(raw, "/coins/solana/ohlc/range",
		map[string]string{"vs_currency": "usd", "interval": "hourly", "precision": "full", "from": "1796911200", "to": "1796914800"},
		tradeTime, queryTime)
	if err != nil {
		t.Fatal(err)
	}
	if quote.RawSHA256 != sha256Hex(raw) {
		t.Fatalf("hash = %s, want %s", quote.RawSHA256, sha256Hex(raw))
	}
}
