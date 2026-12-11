package prices

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	bonkLookup   = "testdata/token_bonk.json"
	bonkCandle   = "testdata/bonk_ohlc_1796914800.json"
	unlistedBody = `{"data":{"type":"token","attributes":{"coingecko_coin_id":null,"price_usd":"0.0000002"}}}`
)

// routes serves a token lookup and the candle of the coin it names.
type routes struct {
	mu    sync.Mutex
	paths []string
}

func (r *routes) serve(t *testing.T, lookup http.HandlerFunc) http.HandlerFunc {
	t.Helper()
	candles := serveFile(t, bonkCandle)
	return func(w http.ResponseWriter, request *http.Request) {
		r.mu.Lock()
		r.paths = append(r.paths, request.URL.Path)
		r.mu.Unlock()
		if strings.HasPrefix(request.URL.Path, "/onchain/") {
			lookup(w, request)
			return
		}
		candles(w, request)
	}
}

func TestPriceUsesTheAggregatedCandleOfAListedToken(t *testing.T) {
	var seen routes
	h := newHarness(t, seen.serve(t, serveFile(t, bonkLookup)))

	quote := requireQuote(t, h.service.Price(context.Background(), &bonkMint, &tradeTime))

	want := []string{"/onchain/networks/solana/tokens/" + bonkMint, "/coins/bonk/ohlc/range"}
	if strings.Join(seen.paths, " ") != strings.Join(want, " ") {
		t.Fatalf("paths = %v, want %v", seen.paths, want)
	}
	// The response writes 1.8923011718064374e-06; the claim never uses exponents.
	if got := quote.Point.String(); got != "0.0000018923011718064374" {
		t.Fatalf("point = %s", got)
	}
	if quote.Lo.String() != "0.0000018844996297035171" || quote.Hi.String() != "0.0000019017155256592161" {
		t.Fatalf("lo = %s hi = %s", quote.Lo, quote.Hi)
	}
	if quote.Endpoint != "/coins/bonk/ohlc/range" {
		t.Fatalf("endpoint = %s", quote.Endpoint)
	}
}

func TestPriceLooksATokenUpOnce(t *testing.T) {
	var seen routes
	h := newHarness(t, seen.serve(t, serveFile(t, bonkLookup)))

	var done sync.WaitGroup
	for range 10 {
		done.Add(1)
		go func() {
			defer done.Done()
			h.service.Price(context.Background(), &bonkMint, &tradeTime)
		}()
	}
	done.Wait()
	requireQuote(t, h.service.Price(context.Background(), &bonkMint, &tradeTime))

	if got := h.calls.Load(); got != 2 {
		t.Fatalf("calls = %d, want one lookup and one candle", got)
	}
}

func TestPriceLeavesUnlistedTokensUnpriced(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"no coin id":    serveText(http.StatusOK, unlistedBody),
		"unknown token": serveText(http.StatusNotFound, `{"errors":[{"status":"404"}]}`),
	}
	for name, lookup := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, lookup)

			requireReason(t, h.service.Price(context.Background(), &otherMint, &tradeTime), ReasonUnsupportedAsset)
			requireReason(t, h.service.Price(context.Background(), &otherMint, &tradeTime), ReasonUnsupportedAsset)

			if got := h.calls.Load(); got != 1 {
				t.Fatalf("calls = %d, an unlisted token is asked once and never priced", got)
			}
		})
	}
}

func TestPriceWhenTheLookupFails(t *testing.T) {
	coinID := func(id string) http.HandlerFunc {
		return serveText(http.StatusOK, `{"data":{"attributes":{"coingecko_coin_id":"`+id+`"}}}`)
	}
	cases := map[string]http.HandlerFunc{
		"server error":      serveText(http.StatusInternalServerError, "oops"),
		"not JSON":          serveText(http.StatusOK, "<html>"),
		"id with a slash":   coinID("bonk/../../simple"),
		"id with dot dot":   coinID(".."),
		"id with one dot":   coinID("."),
		"id with a query":   coinID("bonk?x=1"),
		"response is empty": serveText(http.StatusOK, `{}`),
	}
	for name, lookup := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, lookup)

			requireReason(t, h.service.Price(context.Background(), &otherMint, &tradeTime), ReasonSourceUnavailable)
			requireReason(t, h.service.Price(context.Background(), &otherMint, &tradeTime), ReasonSourceUnavailable)

			if got := h.calls.Load(); got != 2 {
				t.Fatalf("calls = %d, a failed lookup is retried and goes no further", got)
			}
		})
	}
}

// CoinGecko really has ids that start with a hyphen, such as "-5".
func TestPriceAcceptsEveryShapeOfCoinID(t *testing.T) {
	for _, id := range []string{"-5", "wrapped.coin_v2"} {
		t.Run(id, func(t *testing.T) {
			var seen routes
			h := newHarness(t, seen.serve(t, serveText(http.StatusOK,
				`{"data":{"attributes":{"coingecko_coin_id":"`+id+`"}}}`)))

			requireQuote(t, h.service.Price(context.Background(), &otherMint, &tradeTime))

			if got, want := seen.paths[len(seen.paths)-1], "/coins/"+id+"/ohlc/range"; got != want {
				t.Fatalf("path = %q, want %q", got, want)
			}
		})
	}
}

func TestPriceStoresTheLookupResponse(t *testing.T) {
	var seen routes
	h := newHarness(t, seen.serve(t, serveFile(t, bonkLookup)))
	h.service.Price(context.Background(), &bonkMint, &tradeTime)

	body, err := os.ReadFile(bonkLookup)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Get(context.Background(), sha256Hex(body)); err != nil {
		t.Fatalf("lookup response was not stored: %v", err)
	}
}

func TestPriceSkipsTheLookupOfSupportedAssets(t *testing.T) {
	h := newHarness(t, serveFile(t, usdcFixture))

	requireQuote(t, h.service.Price(context.Background(), &usdcMint, &tradeTime))

	if got := h.calls.Load(); got != 1 {
		t.Fatalf("calls = %d, want only the candle", got)
	}
}

func TestPlainPrice(t *testing.T) {
	cases := []struct {
		literal string
		mode    rounding
		want    string
	}{
		{"60.2", roundHalfEven, "60.2"},
		{"1.5e-06", roundHalfEven, "0.0000015"},
		{"1.5E+2", roundHalfEven, "150"},
		{"2e3", roundHalfEven, "2000"},
		// More than 24 places are rounded, outward for the range.
		{"1.0000000000000000000000015", roundDown, "1.000000000000000000000001"},
		{"1.0000000000000000000000015", roundUp, "1.000000000000000000000002"},
		{"1.0000000000000000000000015", roundHalfEven, "1.000000000000000000000002"},
		{"1e-30", roundDown, "0.000000000000000000000000"},
		{"1e-30", roundUp, "0.000000000000000000000001"},
	}
	for _, tc := range cases {
		got, err := plainPrice(tc.literal, tc.mode)
		if err != nil || got.String() != tc.want {
			t.Fatalf("plainPrice(%q, %d) = %s, %v; want %s", tc.literal, tc.mode, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "e5", "1e", "1e999999", "1e-999999", "1.2.3e1", "-1e2", "0x10"} {
		if got, err := plainPrice(bad, roundHalfEven); err == nil {
			t.Fatalf("plainPrice(%q) = %s, want an error", bad, got)
		}
	}
}

func TestPriceOfAListedTokenAtAnOpenHourWaits(t *testing.T) {
	var seen routes
	h := newHarness(t, seen.serve(t, serveFile(t, bonkLookup)))
	open := queryTime.Add(10 * time.Minute)

	requireReason(t, h.service.Price(context.Background(), &bonkMint, &open), ReasonCandleNotClosed)
}
