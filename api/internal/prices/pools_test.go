package prices

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"chaintax/api/internal/decimal"
)

// The recorded data is the pool list of a token CoinGecko does not list and the
// candle of its three deepest pools for the hour 2026-12-11 17:00 UTC,
// recorded on 2026-12-11. The expected numbers come from a separate
// implementation in exact decimal arithmetic.
const (
	poolMint     = "HrXVHg2C2ckdaKtVL9N1Ls8BjTi5v9gkV4XhXErcETCH"
	poolOpen     = int64(1797008400)
	poolClose    = int64(1797012000)
	poolListFile = "testdata/mooncat_pools.json"
)

var (
	// Deepest first: reserves of about 42,336, 9,306 and 5,507 dollars.
	recordedPools = []string{
		"1EZ9JtLTgvYYSqkYsmT2ai5EWrd4Ua7Ea7ADy2nN3PH",
		"9UHocp4pUd4RyoBUgtyP2PYFbFM59F3EAR1yor23moqt",
		"AcRh3NSzDaSbEKbN5J47AaEN65UK5TCrchy1ioztKdMs",
	}

	poolHourOpen  = time.Unix(poolOpen, 0).UTC()
	poolHourClose = time.Unix(poolClose, 0).UTC()
	poolTrade     = poolHourOpen.Add(10 * time.Minute)
	poolQueryTime = poolHourClose.Add(24 * time.Hour)
)

// poolSource is a fake CoinGecko that serves a pool list and the candles of
// its pools, and remembers every request.
type poolSource struct {
	t *testing.T

	mu        sync.Mutex
	requests  []string
	list      []byte
	listCode  int
	candles   map[string][]byte
	candleHTT map[string]int
}

func newPoolSource(t *testing.T, list []byte) *poolSource {
	return &poolSource{t: t, list: list, listCode: http.StatusOK, candles: map[string][]byte{}, candleHTT: map[string]int{}}
}

func recordedSource(t *testing.T) *poolSource {
	t.Helper()
	list, err := os.ReadFile(poolListFile)
	if err != nil {
		t.Fatal(err)
	}
	source := newPoolSource(t, list)
	for _, address := range recordedPools {
		body, err := os.ReadFile(fmt.Sprintf("testdata/mooncat_pool_%s_%d.json", address[:6], poolClose))
		if err != nil {
			t.Fatal(err)
		}
		source.candles[address] = body
	}
	return source
}

func (p *poolSource) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.requests = append(p.requests, r.URL.Path+"?"+r.URL.RawQuery)
		list, listCode := p.list, p.listCode
		p.mu.Unlock()

		path := r.URL.Path
		switch {
		case strings.HasPrefix(path, "/onchain/networks/solana/tokens/") && strings.HasSuffix(path, "/pools"):
			w.WriteHeader(listCode)
			_, _ = w.Write(list)
		case strings.HasPrefix(path, "/onchain/networks/solana/tokens/"):
			_, _ = w.Write([]byte(unlistedBody))
		case strings.HasPrefix(path, poolCandlePrefix):
			address := strings.TrimSuffix(strings.TrimPrefix(path, poolCandlePrefix), poolCandleSuffix)
			p.mu.Lock()
			body, code := p.candles[address], p.candleHTT[address]
			p.mu.Unlock()
			if code != 0 {
				w.WriteHeader(code)
			}
			if body == nil {
				body = []byte(`{"data":{"attributes":{"ohlcv_list":[]}}}`)
			}
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}
}

// count returns how many requests started with the prefix.
func (p *poolSource) count(prefix string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, request := range p.requests {
		if strings.HasPrefix(request, prefix) {
			n++
		}
	}
	return n
}

func (p *poolSource) candleRequests() int { return p.count(poolCandlePrefix) }

func (p *poolSource) query(address string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, request := range p.requests {
		if strings.HasPrefix(request, poolCandlePrefix+address+poolCandleSuffix) {
			return request
		}
	}
	return ""
}

func poolHarness(t *testing.T, source *poolSource, customize ...func(*Config)) *harness {
	t.Helper()
	all := append([]func(*Config){func(c *Config) {
		c.PoolPrices = true
		c.Now = func() time.Time { return poolQueryTime }
	}}, customize...)
	return newHarness(t, source.handler(), all...)
}

func priceMint(h *harness, at time.Time) Claim {
	mint := poolMint
	return h.service.Price(context.Background(), &mint, &at)
}

// ---- builders for synthetic pools -------------------------------------------

type fakePool struct {
	reserve string // JSON text; empty means null
	created string // empty means 2026-12-11T01:00:00Z
	quote   bool   // the asked token is the quote token
	// candle: open, high, low, close, volume; empty open means no row
	open, high, low, close, volume string
}

func fakeAddress(i int) string { return strings.Repeat("A", 40) + string("ABCDEFGH"[i]) }

func (f fakePool) listEntry(i int) string {
	reserve := "null"
	if f.reserve != "" {
		reserve = `"` + f.reserve + `"`
	}
	created := f.created
	if created == "" {
		created = "2026-12-11T01:00:00Z"
	}
	asked, other := `"solana_`+poolMint+`"`, `"solana_So11111111111111111111111111111111111111112"`
	base, quote := asked, other
	if f.quote {
		base, quote = other, asked
	}
	return fmt.Sprintf(`{"id":"solana_%[1]s","type":"pool","attributes":{"address":"%[1]s","pool_created_at":"%[2]s","reserve_in_usd":%[3]s},"relationships":{"base_token":{"data":{"id":%[4]s}},"quote_token":{"data":{"id":%[5]s}}}}`,
		fakeAddress(i), created, reserve, base, quote)
}

func (f fakePool) candleBody() []byte {
	if f.open == "" {
		// A pool with no trade in the hour answers with the hour before.
		return []byte(fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,1,1,1,1,5]]}}}`, poolOpen-3600))
	}
	return []byte(fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,%s,%s,%s,%s,%s]]}}}`,
		poolOpen, f.open, f.high, f.low, f.close, f.volume))
}

// steady is a deep pool that traded 1,000 dollars at a flat price.
func steady(price string) fakePool {
	return fakePool{reserve: "10000", open: price, high: price, low: price, close: price, volume: "1000"}
}

func syntheticSource(t *testing.T, pools ...fakePool) *poolSource {
	t.Helper()
	entries := make([]string, len(pools))
	for i, item := range pools {
		entries[i] = item.listEntry(i)
	}
	source := newPoolSource(t, []byte(`{"data":[`+strings.Join(entries, ",")+`]}`))
	for i, item := range pools {
		source.candles[fakeAddress(i)] = item.candleBody()
	}
	return source
}

func requireDecimal(t *testing.T, name string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(constant(want)) {
		t.Fatalf("%s = %s, want %s", name, got, want)
	}
}

// ---- the recorded token -------------------------------------------------------

func TestPoolPriceOfARecordedTokenMatchesTheIndependentCalculation(t *testing.T) {
	source := recordedSource(t)
	h := poolHarness(t, source)

	quote := requireQuote(t, priceMint(h, poolTrade))

	// Ten minutes into the hour the nearer end is the open. The three pools
	// opened at 0.000340878..., 0.000327036... and 0.000339740...
	requireDecimal(t, "point", quote.Point, "0.00033974000284182394")
	requireDecimal(t, "lo", quote.Lo, "0.00023500663413517978")
	requireDecimal(t, "hi", quote.Hi, "0.00034087801774505095")
	if quote.Basis != BasisPools {
		t.Fatalf("basis = %q", quote.Basis)
	}
	if quote.Distance != 10*time.Minute || !quote.OpenTime.Equal(poolHourOpen) || !quote.CloseTime.Equal(poolHourClose) {
		t.Fatalf("distance %s, hour %s to %s", quote.Distance, quote.OpenTime, quote.CloseTime)
	}
	if quote.Endpoint != "/onchain/networks/solana/tokens/"+poolMint+"/pools" || quote.Params["page"] != "1" {
		t.Fatalf("source = %s %v", quote.Endpoint, quote.Params)
	}

	if len(quote.Pools) != len(recordedPools) {
		t.Fatalf("pools = %d, want %d", len(quote.Pools), len(recordedPools))
	}
	for i, evidence := range quote.Pools {
		if evidence.Address != recordedPools[i] || !evidence.Used || evidence.Dropped != "" {
			t.Fatalf("pool %d = %+v, want %s used", i, evidence, recordedPools[i])
		}
		if evidence.Point == nil || evidence.Lo == nil || evidence.Hi == nil || evidence.Volume == nil {
			t.Fatalf("pool %d has no numbers", i)
		}
		if evidence.Params["before_timestamp"] != "1797008400" || evidence.Params["token"] != "base" || evidence.Params["currency"] != "usd" {
			t.Fatalf("pool %d params = %v", i, evidence.Params)
		}
		body, err := os.ReadFile(fmt.Sprintf("testdata/mooncat_pool_%s_%d.json", evidence.Address[:6], poolClose))
		if err != nil {
			t.Fatal(err)
		}
		if evidence.RawSHA256 != sha256Hex(body) {
			t.Fatalf("pool %d raw hash does not match the recorded body", i)
		}
		if _, err := h.store.Get(context.Background(), evidence.RawSHA256); err != nil {
			t.Fatalf("pool %d raw body not stored: %v", i, err)
		}
	}
	list, _ := os.ReadFile(poolListFile)
	if quote.RawSHA256 != sha256Hex(list) {
		t.Fatal("the quote must point at the pool list it chose from")
	}
	if _, err := h.store.Get(context.Background(), quote.RawSHA256); err != nil {
		t.Fatalf("pool list not stored: %v", err)
	}
	if strings.Contains(h.logs.String(), testKey) {
		t.Fatal("the key reached the log")
	}
}

func TestPoolPricePointFollowsTheNearerEnd(t *testing.T) {
	h := poolHarness(t, recordedSource(t))

	quote := requireQuote(t, priceMint(h, poolHourClose.Add(-5*time.Minute)))

	// Five minutes before the close the nearer end is the close.
	requireDecimal(t, "point", quote.Point, "0.0002745670772172579")
	requireDecimal(t, "lo", quote.Lo, "0.00023500663413517978")
	requireDecimal(t, "hi", quote.Hi, "0.00034087801774505095")
	if quote.Distance != 5*time.Minute {
		t.Fatalf("distance = %s", quote.Distance)
	}
}

func TestPoolPriceIsOffUnlessTheServiceAsksForIt(t *testing.T) {
	source := recordedSource(t)
	h := newHarness(t, source.handler(), func(c *Config) { c.Now = func() time.Time { return poolQueryTime } })

	requireReason(t, priceMint(h, poolTrade), ReasonUnsupportedAsset)

	if got := source.count("/onchain/networks/solana/tokens/" + poolMint + "/pools"); got != 0 {
		t.Fatalf("pool list requests = %d, want none", got)
	}
	if source.candleRequests() != 0 {
		t.Fatal("no pool candle may be requested")
	}
}

func TestPoolPriceCachesTheListAndEachPoolHour(t *testing.T) {
	source := recordedSource(t)
	h := poolHarness(t, source)

	requireQuote(t, priceMint(h, poolTrade))
	requireQuote(t, priceMint(h, poolTrade.Add(time.Minute)))
	if got := source.count("/onchain/networks/solana/tokens/" + poolMint + "/pools"); got != 1 {
		t.Fatalf("pool list requests = %d, want 1", got)
	}
	if got := source.candleRequests(); got != len(recordedPools) {
		t.Fatalf("pool candle requests = %d, want %d", got, len(recordedPools))
	}

	// Another hour reuses the list and asks only for the new candles. The
	// source answers with a row of the wrong hour, so the pools have no candle.
	requireReason(t, priceMint(h, poolTrade.Add(-time.Hour)), ReasonUnsupportedAsset)
	if got := source.count("/onchain/networks/solana/tokens/" + poolMint + "/pools"); got != 1 {
		t.Fatalf("pool list requests = %d, want still 1", got)
	}
}

// ---- adversarial pools --------------------------------------------------------

func TestAManipulatedPoolDoesNotMoveThePrice(t *testing.T) {
	manipulated := fakePool{reserve: "90000", open: "10", high: "10.5", low: "9.8", close: "10", volume: "50000"}
	h := poolHarness(t, syntheticSource(t,
		manipulated,
		fakePool{reserve: "9000", open: "1", high: "1.02", low: "0.98", close: "1", volume: "800"},
		fakePool{reserve: "8000", open: "1.01", high: "1.03", low: "0.99", close: "1", volume: "700"},
		fakePool{reserve: "7000", open: "1", high: "1.01", low: "0.97", close: "1", volume: "600"},
	))

	quote := requireQuote(t, priceMint(h, poolTrade))

	requireDecimal(t, "point", quote.Point, "1")
	requireDecimal(t, "lo", quote.Lo, "0.97")
	// 10.5 would be the high if the manipulated pool counted.
	requireDecimal(t, "hi", quote.Hi, "1.03")
	if quote.Pools[0].Used || quote.Pools[0].Dropped != DroppedFarFromMedian {
		t.Fatalf("the manipulated pool = %+v", quote.Pools[0])
	}
	for _, evidence := range quote.Pools[1:] {
		if !evidence.Used {
			t.Fatalf("honest pool %s was dropped: %s", evidence.Address, evidence.Dropped)
		}
	}
}

func TestTwoPoolsThatDisagreeGiveNoPrice(t *testing.T) {
	h := poolHarness(t, syntheticSource(t, steady("1"), steady("3")))

	requireReason(t, priceMint(h, poolTrade), ReasonUnsupportedAsset)
}

func TestTwoPoolsThatAgreeGiveTheMeanOfTheirPoints(t *testing.T) {
	h := poolHarness(t, syntheticSource(t, steady("1.0"), steady("1.2")))

	quote := requireQuote(t, priceMint(h, poolTrade))

	requireDecimal(t, "point", quote.Point, "1.1")
	requireDecimal(t, "lo", quote.Lo, "1")
	requireDecimal(t, "hi", quote.Hi, "1.2")
}

func TestOnePoolIsNeverEnough(t *testing.T) {
	source := syntheticSource(t, steady("1"))
	h := poolHarness(t, source)

	requireReason(t, priceMint(h, poolTrade), ReasonUnsupportedAsset)

	if source.candleRequests() != 0 {
		t.Fatal("with fewer pools than needed there is nothing to ask")
	}
}

func TestAPoolWithAnAbsurdReserveStillHasToAgree(t *testing.T) {
	absurd := fakePool{reserve: "99999999999999999999999999999999", open: "50", high: "50", low: "50", close: "50", volume: "100000"}
	h := poolHarness(t, syntheticSource(t, absurd, steady("1"), steady("1.01"), steady("0.99")))

	quote := requireQuote(t, priceMint(h, poolTrade))

	requireDecimal(t, "point", quote.Point, "1")
	if quote.Pools[0].Used || quote.Pools[0].Dropped != DroppedFarFromMedian {
		t.Fatalf("the pool with the absurd reserve = %+v", quote.Pools[0])
	}
}

func TestPoolsWithoutRealLiquidityAreNotConsulted(t *testing.T) {
	cases := map[string]string{
		"null reserve":     "",
		"zero reserve":     "0",
		"below the floor":  "4999.99",
		"negative reserve": "-10000",
		"not a number":     "lots",
	}
	for name, reserve := range cases {
		t.Run(name, func(t *testing.T) {
			thin := steady("1")
			thin.reserve = reserve
			source := syntheticSource(t, steady("1"), thin)
			h := poolHarness(t, source)

			requireReason(t, priceMint(h, poolTrade), ReasonUnsupportedAsset)

			if source.candleRequests() != 0 {
				t.Fatalf("the thin pool must not count towards the minimum, candle requests = %d", source.candleRequests())
			}
		})
	}

	t.Run("exactly the floor counts", func(t *testing.T) {
		atFloor := steady("1")
		atFloor.reserve = "5000"
		h := poolHarness(t, syntheticSource(t, steady("1"), atFloor))

		requireQuote(t, priceMint(h, poolTrade))
	})
}

func TestAPoolBornAfterTheHourOpenedHasNoPriceForIt(t *testing.T) {
	cases := map[string]string{
		"created inside the hour": "2026-12-11T17:30:00Z",
		"created after the hour":  "2026-12-11T20:00:00Z",
		"no creation time":        "unknown",
	}
	for name, created := range cases {
		t.Run(name, func(t *testing.T) {
			late := steady("1")
			late.created = created
			source := syntheticSource(t, steady("1"), late)
			h := poolHarness(t, source)

			requireReason(t, priceMint(h, poolTrade), ReasonUnsupportedAsset)

			if source.candleRequests() != 0 {
				t.Fatal("a pool that did not exist cannot give a price")
			}
		})
	}

	t.Run("created exactly when the hour opens", func(t *testing.T) {
		onTime := steady("1")
		onTime.created = "2026-12-11T17:00:00Z"
		h := poolHarness(t, syntheticSource(t, steady("1"), onTime))

		requireQuote(t, priceMint(h, poolTrade))
	})
}

func TestAQuietPoolDoesNotCount(t *testing.T) {
	quiet := steady("1")
	quiet.volume = "99.999999"
	h := poolHarness(t, syntheticSource(t, steady("1"), steady("1"), quiet))

	quote := requireQuote(t, priceMint(h, poolTrade))

	if quote.Pools[2].Used || quote.Pools[2].Dropped != DroppedLowVolume {
		t.Fatalf("the quiet pool = %+v", quote.Pools[2])
	}

	t.Run("exactly the minimum counts", func(t *testing.T) {
		enough := steady("1")
		enough.volume = "100"
		h := poolHarness(t, syntheticSource(t, steady("1"), enough))

		requireQuote(t, priceMint(h, poolTrade))
	})
	t.Run("two quiet pools leave nothing", func(t *testing.T) {
		h := poolHarness(t, syntheticSource(t, steady("1"), quiet, quiet))

		requireReason(t, priceMint(h, poolTrade), ReasonUnsupportedAsset)
	})
}

func TestTheDeviationLimitIsAQuarterOfTheMedianAndInclusive(t *testing.T) {
	cases := []struct {
		name string
		far  string
		used bool
	}{
		{name: "on the limit", far: "1.25", used: true},
		{name: "just over", far: "1.2500001", used: false},
		{name: "below by the same", far: "0.75", used: true},
		{name: "below by more", far: "0.7499999", used: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The median of 1, 1 and far is 1, or far itself when it is the middle.
			h := poolHarness(t, syntheticSource(t, steady("1"), steady("1"), steady(tc.far)))

			quote := requireQuote(t, priceMint(h, poolTrade))

			if got := quote.Pools[2].Used; got != tc.used {
				t.Fatalf("pool at %s used = %v, want %v (%s)", tc.far, got, tc.used, quote.Pools[2].Dropped)
			}
		})
	}
}

func TestAPoolWithoutACandleForTheHourIsLeftOutAndRemembered(t *testing.T) {
	source := syntheticSource(t, steady("1"), steady("1"), fakePool{reserve: "10000"})
	h := poolHarness(t, source)

	quote := requireQuote(t, priceMint(h, poolTrade))

	missing := quote.Pools[2]
	if missing.Used || missing.Dropped != DroppedNoCandle || missing.Point != nil || missing.RawSHA256 == "" {
		t.Fatalf("pool without a candle = %+v", missing)
	}
	before := source.candleRequests()
	requireQuote(t, priceMint(h, poolTrade.Add(time.Minute)))
	if source.candleRequests() != before {
		t.Fatal("a pool with no trade in an old hour is a settled answer and must be cached")
	}
}

func TestAPoolOfTheQuoteSideIsAskedForTheTokenItself(t *testing.T) {
	flipped := steady("1")
	flipped.quote = true
	source := syntheticSource(t, steady("1"), flipped)
	h := poolHarness(t, source)

	requireQuote(t, priceMint(h, poolTrade))

	if got := source.query(fakeAddress(0)); !strings.Contains(got, "token=base") {
		t.Fatalf("base-side request = %s", got)
	}
	if got := source.query(fakeAddress(1)); !strings.Contains(got, "token=quote") {
		t.Fatalf("quote-side request = %s", got)
	}
}

func TestPoolsThatDoNotTradeTheTokenAreIgnored(t *testing.T) {
	stranger := `{"id":"solana_` + fakeAddress(3) + `","attributes":{"address":"` + fakeAddress(3) + `","pool_created_at":"2026-12-11T01:00:00Z","reserve_in_usd":"90000"},"relationships":{"base_token":{"data":{"id":"solana_So11111111111111111111111111111111111111112"}},"quote_token":{"data":{"id":"solana_EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"}}}}`
	source := syntheticSource(t, steady("1"), steady("1"))
	source.list = []byte(strings.Replace(string(source.list), `{"data":[`, `{"data":[`+stranger+`,`, 1))
	source.candles[fakeAddress(3)] = steady("500").candleBody()
	h := poolHarness(t, source)

	quote := requireQuote(t, priceMint(h, poolTrade))

	requireDecimal(t, "point", quote.Point, "1")
	if len(quote.Pools) != 2 {
		t.Fatalf("pools = %d, want only the two that trade the token", len(quote.Pools))
	}
}

func TestOnlyTheDeepestPoolsAreConsulted(t *testing.T) {
	var pools []fakePool
	for i := range 6 {
		item := steady("1")
		item.reserve = fmt.Sprint(10000 + i*1000)
		pools = append(pools, item)
	}
	source := syntheticSource(t, pools...)
	h := poolHarness(t, source)

	quote := requireQuote(t, priceMint(h, poolTrade))

	if source.candleRequests() != maxPoolsConsulted || len(quote.Pools) != maxPoolsConsulted {
		t.Fatalf("requests = %d, pools = %d, want %d", source.candleRequests(), len(quote.Pools), maxPoolsConsulted)
	}
	// The deepest pool is the last one built.
	if quote.Pools[0].Address != fakeAddress(5) {
		t.Fatalf("first pool = %s, want the deepest", quote.Pools[0].Address)
	}
}

func TestPoolOrderInTheListDoesNotChangeTheClaim(t *testing.T) {
	prices := []string{"1", "1.05", "0.97", "1.02", "30"}
	build := func(order []int) *Quote {
		var pools []fakePool
		for _, i := range order {
			item := steady(prices[i])
			item.reserve = fmt.Sprint(10000 + i*1000)
			pools = append(pools, item)
		}
		h := poolHarness(t, syntheticSource(t, pools...))
		return requireQuote(t, priceMint(h, poolTrade))
	}
	reference := build([]int{0, 1, 2, 3, 4})
	random := rand.New(rand.NewSource(11))
	for range 30 {
		order := random.Perm(len(prices))
		got := build(order)
		if !got.Point.Equal(reference.Point) || !got.Lo.Equal(reference.Lo) || !got.Hi.Equal(reference.Hi) || len(got.Pools) != len(reference.Pools) {
			t.Fatalf("order %v changed the claim: %s [%s, %s]", order, got.Point, got.Lo, got.Hi)
		}
	}
}

// ---- when the source fails ----------------------------------------------------

func TestPoolPriceNeedsAClosedHour(t *testing.T) {
	source := recordedSource(t)
	h := poolHarness(t, source, func(c *Config) { c.Now = func() time.Time { return poolHourClose.Add(-time.Minute) } })

	requireReason(t, priceMint(h, poolTrade), ReasonCandleNotClosed)

	if source.count("/onchain/networks/solana/tokens/"+poolMint+"/pools") != 0 || source.candleRequests() != 0 {
		t.Fatal("an open hour must not reach the source")
	}
}

func TestPoolPriceJustAfterTheCloseMayStillBePublishing(t *testing.T) {
	source := syntheticSource(t, fakePool{reserve: "10000"}, fakePool{reserve: "10000"})
	h := poolHarness(t, source, func(c *Config) { c.Now = func() time.Time { return poolHourClose.Add(time.Minute) } })

	requireReason(t, priceMint(h, poolTrade), ReasonCandleNotClosed)
	first := source.candleRequests()
	requireReason(t, priceMint(h, poolTrade), ReasonCandleNotClosed)

	if source.candleRequests() == first {
		t.Fatal("a candle that may still arrive must not be cached as missing")
	}
}

func TestPoolPriceWhenTheListFailsIsNotCached(t *testing.T) {
	source := recordedSource(t)
	source.listCode = http.StatusInternalServerError
	h := poolHarness(t, source)

	requireReason(t, priceMint(h, poolTrade), ReasonSourceUnavailable)
	source.listCode = http.StatusOK

	requireQuote(t, priceMint(h, poolTrade))
}

func TestPoolPriceWhenOnePoolFailsIsUnavailableNotPartial(t *testing.T) {
	source := recordedSource(t)
	source.candleHTT[recordedPools[1]] = http.StatusBadGateway
	h := poolHarness(t, source)

	// Two of three pools would still agree, but a price that depends on which
	// request happened to fail would change from one call to the next.
	requireReason(t, priceMint(h, poolTrade), ReasonSourceUnavailable)

	delete(source.candleHTT, recordedPools[1])
	requireQuote(t, priceMint(h, poolTrade))
}

func TestPoolPriceWithMalformedAnswersIsUnavailable(t *testing.T) {
	cases := map[string]func(*poolSource){
		"list is not json":   func(s *poolSource) { s.list = []byte("<html>") },
		"candle is not json": func(s *poolSource) { s.candles[recordedPools[0]] = []byte("nope") },
		"candle row is short": func(s *poolSource) {
			s.candles[recordedPools[0]] = []byte(fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,1,1,1]]}}}`, poolOpen))
		},
		"candle is inconsistent": func(s *poolSource) {
			s.candles[recordedPools[0]] = []byte(fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,1,0.5,2,1,500]]}}}`, poolOpen))
		},
		"price is negative": func(s *poolSource) {
			s.candles[recordedPools[0]] = []byte(fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,-1,1,-2,1,500]]}}}`, poolOpen))
		},
		"volume is not a number": func(s *poolSource) {
			s.candles[recordedPools[0]] = []byte(fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,1,1,1,1,"x"]]}}}`, poolOpen))
		},
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			source := recordedSource(t)
			spoil(source)
			h := poolHarness(t, source)

			requireReason(t, priceMint(h, poolTrade), ReasonSourceUnavailable)
			if strings.Contains(h.logs.String(), testKey) {
				t.Fatal("the key reached the log")
			}
		})
	}
}

// ---- the pure parts -----------------------------------------------------------

func TestParsePoolsKeepsOnlyUsablePoolsOfTheToken(t *testing.T) {
	entry := func(address, base, quote, created, reserve string) string {
		return fmt.Sprintf(`{"attributes":{"address":%q,"pool_created_at":%q,"reserve_in_usd":%s},"relationships":{"base_token":{"data":{"id":"solana_%s"}},"quote_token":{"data":{"id":"solana_%s"}}}}`, address, created, reserve, base, quote)
	}
	other := "So11111111111111111111111111111111111111112"
	raw := `{"data":[` + strings.Join([]string{
		entry(fakeAddress(0), poolMint, other, "2026-12-11T01:00:00Z", `"100.5"`),
		entry(fakeAddress(1), other, poolMint, "2026-12-11T02:00:00Z", `"2e3"`),
		entry(fakeAddress(0), poolMint, other, "2026-12-11T01:00:00Z", `"100.5"`),   // repeats
		entry(fakeAddress(2), other, other, "2026-12-11T01:00:00Z", `"100"`),        // not the token
		entry("../../coins/list", poolMint, other, "2026-12-11T01:00:00Z", `"100"`), // unfit as a path
		entry(fakeAddress(3), poolMint, other, "yesterday", `null`),
	}, ",") + `]}`

	pools, err := parsePools([]byte(raw), poolMint)
	if err != nil {
		t.Fatal(err)
	}

	if len(pools) != 3 {
		t.Fatalf("pools = %+v, want 3", pools)
	}
	if pools[0].side != "base" || pools[1].side != "quote" {
		t.Fatalf("sides = %s %s", pools[0].side, pools[1].side)
	}
	requireDecimal(t, "reserve 0", pools[0].reserve, "100.5")
	requireDecimal(t, "reserve 1", pools[1].reserve, "2000")
	if !pools[2].created.IsZero() || !pools[2].reserve.IsZero() {
		t.Fatalf("a pool with no usable time or reserve must carry neither: %+v", pools[2])
	}
	if _, err := parsePools([]byte("[]"), poolMint); err == nil {
		t.Fatal("a body of the wrong shape must be an error")
	}
}

func TestParsePoolCandleReadsExponentsWithoutFloats(t *testing.T) {
	key := poolKey{address: fakeAddress(0), side: "base", close: poolClose}
	raw := fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,2.5e-06,3e-06,2.0780212668855023e-06,2.7e-06,1.5e+03],[%d,9,9,9,9,9]]}}}`, poolOpen, poolOpen-3600)

	got, err := parsePoolCandle([]byte(raw), key)
	if err != nil {
		t.Fatal(err)
	}

	requireDecimal(t, "open", got.open, "0.0000025")
	requireDecimal(t, "high", got.high, "0.000003")
	requireDecimal(t, "low", got.low, "0.0000020780212668855023")
	requireDecimal(t, "close", got.close, "0.0000027")
	requireDecimal(t, "volume", got.volume, "1500")

	_, err = parsePoolCandle([]byte(fmt.Sprintf(`{"data":{"attributes":{"ohlcv_list":[[%d,1,1,1,1,1]]}}}`, poolOpen-3600)), key)
	if err != errNoCandle {
		t.Fatalf("a row of another hour: err = %v, want errNoCandle", err)
	}
}

// TestSettleClassifiesEveryPoolByTheRules checks each pool against the rules
// written out a second time: quiet pools go first, the median is taken over the
// rest, and a pool farther than a quarter of it goes too.
func TestSettleClassifiesEveryPoolByTheRules(t *testing.T) {
	random := rand.New(rand.NewSource(3))
	for round := range 3000 {
		n := 2 + random.Intn(5)
		observations := make([]observation, n)
		for i := range observations {
			price := constant(fmt.Sprintf("%d.%02d", 1+random.Intn(3), random.Intn(100)))
			observations[i] = observation{pool: pool{address: fakeAddress(i)}, candle: poolCandle{
				candle: candle{open: price, close: price, low: price, high: price, key: candleKey{close: poolClose}},
				volume: constant(fmt.Sprint(random.Intn(300))),
			}}
		}

		used := settle(observations, poolTrade)

		var traded []observation
		for _, o := range observations {
			if o.candle.volume.Cmp(minPoolVolume) >= 0 {
				o.point = o.candle.open
				traded = append(traded, o)
			}
		}
		var want int
		if len(traded) > 0 {
			reference := median(traded)
			for _, o := range traded {
				distance := o.point.Sub(reference)
				if distance.Sign() < 0 {
					distance = distance.Neg()
				}
				limit, err := reference.Mul(maxPoolDeviation)
				if err != nil {
					t.Fatal(err)
				}
				if distance.Cmp(limit) <= 0 {
					want++
				}
			}
		}
		if want < minAgreeingPools {
			want = 0
		}
		if len(used) != want {
			t.Fatalf("round %d: %d pools used, the rules give %d", round, len(used), want)
		}
		for _, o := range observations {
			quiet := o.candle.volume.Cmp(minPoolVolume) < 0
			if quiet && o.dropped != DroppedLowVolume {
				t.Fatalf("round %d: a quiet pool is %q", round, o.dropped)
			}
		}
		for _, o := range used {
			if o.candle.volume.Cmp(minPoolVolume) < 0 {
				t.Fatalf("round %d: a quiet pool was kept", round)
			}
		}
	}
}
