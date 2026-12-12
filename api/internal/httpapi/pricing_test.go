package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/events"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

type pricerFunc func(ctx context.Context, mint *string, at *time.Time) prices.Claim

func (f pricerFunc) Price(ctx context.Context, mint *string, at *time.Time) prices.Claim {
	return f(ctx, mint, at)
}

func withPricer(pricer Pricer) func(*Config) {
	return func(c *Config) { c.Prices = pricer }
}

func solQuote(t *testing.T) prices.Claim {
	t.Helper()
	parse := func(literal string) decimal.Decimal {
		value, err := decimal.Parse(literal)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	open := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	return prices.Claim{Quote: &prices.Quote{
		Point:     parse("60.2"),
		Lo:        parse("59.69"),
		Hi:        parse("60.53"),
		Endpoint:  "/coins/solana/ohlc/range",
		Params:    map[string]string{"vs_currency": "usd", "interval": "hourly", "from": "1796911200", "to": "1796914800"},
		OpenTime:  open,
		CloseTime: open.Add(time.Hour),
		Distance:  1325 * time.Second,
		QueriedAt: open.Add(24 * time.Hour),
		RawSHA256: "raw-price-hash",
	}}
}

// priceObjects returns the raw price claim of the first event and of the fee.
func priceObjects(t *testing.T, body []byte) (event, fee map[string]any) {
	t.Helper()
	var payload struct {
		Transactions []struct {
			Events []struct {
				Price map[string]any `json:"price"`
			} `json:"events"`
			Fee struct {
				Price map[string]any `json:"price"`
			} `json:"fee"`
		} `json:"transactions"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Transactions[0].Events[0].Price, payload.Transactions[0].Fee.Price
}

func expectedClaim(t *testing.T, value string) map[string]any {
	t.Helper()
	document := `{
		"proof_level": "reference",
		"point_usd": "60.2", "lo_usd": "59.69", "hi_usd": "60.53",
		"value_usd": ` + value + `,
		"reason": null,
		"source": {"provider": "coingecko", "endpoint": "/coins/solana/ohlc/range",
			"params": {"vs_currency": "usd", "interval": "hourly", "from": "1796911200", "to": "1796914800"}},
		"candle": {"open_time": "2026-12-10T14:00:00Z", "close_time": "2026-12-10T15:00:00Z"},
		"distance_seconds": 1325,
		"granularity": "1h",
		"queried_at": "2026-12-11T14:00:00Z",
		"raw_hash": "raw-price-hash"
	}`
	var claim map[string]any
	if err := json.Unmarshal([]byte(document), &claim); err != nil {
		t.Fatal(err)
	}
	return claim
}

func TestEventsAndFeeCarryTheContractClaim(t *testing.T) {
	claim := solQuote(t)
	var mu sync.Mutex
	var asked []time.Time
	pricer := pricerFunc(func(_ context.Context, mint *string, at *time.Time) prices.Claim {
		if mint != nil {
			t.Errorf("native SOL must be asked with a nil mint, got %q", *mint)
		}
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, *at)
		return claim
	})
	// The claim of the contract is a mainnet one; devnet adds the valuation fields.
	handler := newTestServer(t, &fakeReader{result: paymentQuery(t, testOwner)}, onNetwork(solana.NetworkMainnet), withPricer(pricer))

	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	event, fee := priceObjects(t, recorder.Body.Bytes())

	// 0.100000000 SOL paid and 0.000005000 SOL of fee.
	if want := expectedClaim(t, `{"point": "6.020000", "lo": "5.969000", "hi": "6.053000"}`); !reflect.DeepEqual(event, want) {
		t.Fatalf("event price = %v, want %v", event, want)
	}
	if want := expectedClaim(t, `{"point": "0.000301", "lo": "0.000298", "hi": "0.000303"}`); !reflect.DeepEqual(fee, want) {
		t.Fatalf("fee price = %v, want %v", fee, want)
	}
	blockTime := time.Unix(1765300000, 0).UTC()
	if len(asked) != 2 || !asked[0].Equal(blockTime) || !asked[1].Equal(blockTime) {
		t.Fatalf("asked = %v", asked)
	}
}

// tokenQuery is a payment of 10 units of a token.
func tokenQuery(t *testing.T, owner, mint string) solana.QueryResult {
	t.Helper()
	result := paymentQuery(t, owner)
	balance := func(amount string) []solana.TokenBalance {
		return []solana.TokenBalance{{
			AccountIndex:  1,
			Mint:          mint,
			Owner:         &owner,
			UiTokenAmount: solana.TokenAmount{Amount: amount, Decimals: 6},
		}}
	}
	meta := result.Transactions[0].Transaction.Meta
	// Only the fee leaves in SOL, so the token is the single event.
	meta.PostBalances = []uint64{999995000, 2039280}
	meta.PreTokenBalances = balance("10000000")
	meta.PostTokenBalances = balance("0")
	return result
}

func TestTokenIsAskedByItsMint(t *testing.T) {
	var mu sync.Mutex
	asked := map[string]int{}
	pricer := pricerFunc(func(_ context.Context, mint *string, _ *time.Time) prices.Claim {
		key := "SOL"
		if mint != nil {
			key = *mint
		}
		mu.Lock()
		defer mu.Unlock()
		asked[key]++
		if mint == nil {
			return prices.Claim{Reason: prices.ReasonSourceUnavailable}
		}
		return solQuote(t)
	})
	handler := newTestServer(t, &fakeReader{result: tokenQuery(t, testOwner, events.USDCMint)}, withPricer(pricer))

	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	// One source failure must not take the rest of the response with it.
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	event, fee := priceObjects(t, recorder.Body.Bytes())
	if event["proof_level"] != "reference" || !reflect.DeepEqual(event["value_usd"],
		map[string]any{"point": "602.000000", "lo": "596.900000", "hi": "605.300000"}) {
		t.Fatalf("event price = %v", event)
	}
	if fee["proof_level"] != "no_price" || fee["reason"] != "source_unavailable" {
		t.Fatalf("fee price = %v", fee)
	}
	if asked[events.USDCMint] != 1 || asked["SOL"] != 1 {
		t.Fatalf("asked = %v", asked)
	}
}

func TestNoPriceHasEveryFieldAsNull(t *testing.T) {
	pricer := pricerFunc(func(context.Context, *string, *time.Time) prices.Claim {
		return prices.Claim{Reason: prices.ReasonUnsupportedAsset}
	})
	handler := newTestServer(t, &fakeReader{result: paymentQuery(t, testOwner)}, withPricer(pricer))

	event, _ := priceObjects(t, get(t, handler, "/v1/wallets/"+testOwner+"/events").Body.Bytes())

	want := map[string]any{"proof_level": "no_price", "reason": "unsupported_asset"}
	for _, name := range []string{"point_usd", "lo_usd", "hi_usd", "value_usd", "source", "candle",
		"distance_seconds", "granularity", "queried_at", "raw_hash"} {
		want[name] = nil
	}
	if !reflect.DeepEqual(event, want) {
		t.Fatalf("price = %v, want %v", event, want)
	}
}

func TestPricingHasItsOwnDeadline(t *testing.T) {
	pricer := pricerFunc(func(ctx context.Context, _ *string, _ *time.Time) prices.Claim {
		<-ctx.Done()
		return prices.Claim{Reason: prices.ReasonSourceUnavailable}
	})
	handler := newTestServer(t, &fakeReader{result: paymentQuery(t, testOwner)}, withPricer(pricer),
		func(c *Config) { c.PricingTimeout = 50 * time.Millisecond })
	start := time.Now()

	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusOK || time.Since(start) > 2*time.Second {
		t.Fatalf("status = %d after %s", recorder.Code, time.Since(start))
	}
	if event, _ := priceObjects(t, recorder.Body.Bytes()); event["reason"] != "source_unavailable" {
		t.Fatalf("price = %v", event)
	}
}

func TestPricesOfOnePageAreAskedTogether(t *testing.T) {
	var arrived sync.WaitGroup
	arrived.Add(2) // one event and the fee
	both := make(chan struct{})
	go func() { arrived.Wait(); close(both) }()
	claim := solQuote(t)
	pricer := pricerFunc(func(ctx context.Context, _ *string, _ *time.Time) prices.Claim {
		arrived.Done()
		select {
		case <-both:
			return claim
		case <-ctx.Done():
			return prices.Claim{Reason: prices.ReasonSourceUnavailable}
		}
	})
	handler := newTestServer(t, &fakeReader{result: paymentQuery(t, testOwner)}, withPricer(pricer),
		func(c *Config) { c.PricingTimeout = time.Second })

	event, fee := priceObjects(t, get(t, handler, "/v1/wallets/"+testOwner+"/events").Body.Bytes())

	if event["proof_level"] != "reference" || fee["proof_level"] != "reference" {
		t.Fatalf("event = %v, fee = %v", event, fee)
	}
}

// testMint is a well formed mint that CoinGecko does not list.
const testMint = "HrXVHg2C2ckdaKtVL9N1Ls8BjTi5v9gkV4XhXErcETCH"

func TestPriceFromPoolsCarriesItsBasisAndEveryPoolConsulted(t *testing.T) {
	parse := func(literal string) *decimal.Decimal {
		value, err := decimal.Parse(literal)
		if err != nil {
			t.Fatal(err)
		}
		return &value
	}
	open := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	queried := open.Add(24 * time.Hour)
	candleParams := func() map[string]string {
		return map[string]string{"aggregate": "1", "limit": "1", "currency": "usd", "token": "base", "before_timestamp": "1796911200"}
	}
	quote := solQuote(t).Quote
	quote.Endpoint = "/onchain/networks/solana/tokens/" + testMint + "/pools"
	quote.Params = map[string]string{"page": "1"}
	quote.Basis = prices.BasisPools
	quote.Pools = []prices.PoolEvidence{
		{Address: "PoolOne", Reserve: *parse("42000.5"), Volume: parse("900"), Point: parse("60.2"), Lo: parse("59.69"), Hi: parse("60.53"),
			Used: true, Endpoint: "/onchain/networks/solana/pools/PoolOne/ohlcv/hour", Params: candleParams(), QueriedAt: queried, RawSHA256: "hash-one"},
		{Address: "PoolTwo", Reserve: *parse("7000"), Volume: parse("20"), Point: parse("61"), Lo: parse("60"), Hi: parse("62"),
			Dropped: prices.DroppedLowVolume, Endpoint: "/onchain/networks/solana/pools/PoolTwo/ohlcv/hour", Params: candleParams(), QueriedAt: queried, RawSHA256: "hash-two"},
		{Address: "PoolThree", Reserve: *parse("6000"),
			Dropped: prices.DroppedNoCandle, Endpoint: "/onchain/networks/solana/pools/PoolThree/ohlcv/hour", Params: candleParams(), QueriedAt: queried, RawSHA256: "hash-three"},
	}
	pricer := pricerFunc(func(context.Context, *string, *time.Time) prices.Claim { return prices.Claim{Quote: quote} })
	handler := newTestServer(t, &fakeReader{result: tokenQuery(t, testOwner, testMint)}, withPricer(pricer))

	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	event, _ := priceObjects(t, recorder.Body.Bytes())

	if event["basis"] != "pools" || event["proof_level"] != "reference" || event["raw_hash"] != "raw-price-hash" {
		t.Fatalf("claim = %v", event)
	}
	source, _ := event["source"].(map[string]any)
	if source["endpoint"] != "/onchain/networks/solana/tokens/"+testMint+"/pools" {
		t.Fatalf("source = %v", source)
	}
	pools, _ := event["pools"].([]any)
	if len(pools) != 3 {
		t.Fatalf("pools = %v", event["pools"])
	}
	first, _ := pools[0].(map[string]any)
	want := map[string]any{
		"address": "PoolOne", "reserve_usd": "42000.5", "volume_usd": "900", "point_usd": "60.2", "lo_usd": "59.69", "hi_usd": "60.53",
		"used": true, "dropped": nil, "raw_hash": "hash-one", "queried_at": "2026-12-11T14:00:00Z",
		"source": map[string]any{"provider": "coingecko", "endpoint": "/onchain/networks/solana/pools/PoolOne/ohlcv/hour", "params": map[string]any{
			"aggregate": "1", "limit": "1", "currency": "usd", "token": "base", "before_timestamp": "1796911200"}},
	}
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("first pool = %v\nwant       %v", first, want)
	}
	second, _ := pools[1].(map[string]any)
	if second["used"] != false || second["dropped"] != "low_volume" {
		t.Fatalf("second pool = %v", second)
	}
	third, _ := pools[2].(map[string]any)
	if third["dropped"] != "no_candle" || third["volume_usd"] != nil || third["point_usd"] != nil || third["lo_usd"] != nil || third["hi_usd"] != nil {
		t.Fatalf("a pool without a candle must carry no numbers: %v", third)
	}
}

func TestAnAggregatedPriceHasNoBasisAndNoPools(t *testing.T) {
	pricer := pricerFunc(func(context.Context, *string, *time.Time) prices.Claim { return solQuote(t) })
	handler := newTestServer(t, &fakeReader{result: paymentQuery(t, testOwner)}, withPricer(pricer))

	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	event, fee := priceObjects(t, recorder.Body.Bytes())

	for name, claim := range map[string]map[string]any{"event": event, "fee": fee} {
		for _, field := range []string{"basis", "pools"} {
			if _, present := claim[field]; present {
				t.Fatalf("%s carries %q, which only a price from pools has", name, field)
			}
		}
	}
}
