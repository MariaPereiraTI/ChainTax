package prices

import (
	"bytes"
	"chaintax/api/internal/secret"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"chaintax/api/internal/solana"
)

const (
	testKey = "test-key-never-logged"

	// Recorded on 2026-12-11 for the candle that closed 2026-12-10 15:00 UTC.
	recordedClose = int64(1796914800)
	solFixture    = "testdata/solana_ohlc_1796914800.json"
	usdcFixture   = "testdata/usd-coin_ohlc_1796914800.json"
)

var (
	usdcMint = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
	wsolMint = "So11111111111111111111111111111111111111112"
	bonkMint = "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263"
	// otherMint is a well formed address CoinGecko does not list.
	otherMint = "HN7cABqLq46Es1jh92dQQisAq662SmxELLLsHHe4YWrH"
	badMint   = "../../coins/list"

	candleClose = time.Unix(recordedClose, 0).UTC()
	candleOpen  = candleClose.Add(-time.Hour)
	// tradeTime is 22 minutes and 5 seconds into the recorded candle.
	tradeTime = candleOpen.Add(22*time.Minute + 5*time.Second)
	queryTime = candleClose.Add(24 * time.Hour)
)

type harness struct {
	service *Service
	store   solana.RawStore
	logs    *bytes.Buffer
	calls   atomic.Int32
}

func newHarness(t *testing.T, handler http.HandlerFunc, customize ...func(*Config)) *harness {
	t.Helper()
	h := &harness{logs: &bytes.Buffer{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.calls.Add(1)
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	store, err := solana.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h.store = store
	// The harness exercises the lookup of listed tokens, which only mainnet has;
	// devnet has its own tests in devnet_test.go.
	config := Config{
		Network: solana.NetworkMainnet,
		APIKey:  secret.New(testKey),
		Store:   store,
		Logger:  slog.New(slog.NewTextHandler(h.logs, nil)),
		Now:     func() time.Time { return queryTime },
	}
	for _, change := range customize {
		change(&config)
	}
	h.service, err = New(config)
	if err != nil {
		t.Fatal(err)
	}
	h.service.client.baseURL = server.URL
	// Runs after the test's own cleanups (which release a blocked handler) and
	// before the temp directory is removed: a request still in flight writes its
	// raw response into that directory, and removing it at the same time fails.
	t.Cleanup(func() { h.waitUntilIdle(t) })
	return h
}

// waitUntilIdle waits for every request the service started to finish.
func (h *harness) waitUntilIdle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.busy() {
		if time.Now().After(deadline) {
			t.Errorf("a request is still in flight after the test")
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func (h *harness) busy() bool {
	s := h.service
	if len(s.candles.slots) > 0 {
		return true
	}
	return s.candles.hasPending() || s.coins.hasPending() || s.pools.hasPending() || s.poolCandles.hasPending()
}

func serveFile(t *testing.T, path string) http.HandlerFunc {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }
}

func serveText(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func requireReason(t *testing.T, claim Claim, want Reason) {
	t.Helper()
	if claim.Quote != nil || claim.Reason != want {
		t.Fatalf("claim = %+v, want no price with reason %q", claim, want)
	}
	if claim.ProofLevel() != ProofNone {
		t.Fatalf("proof level = %q, want %q", claim.ProofLevel(), ProofNone)
	}
}

func requireQuote(t *testing.T, claim Claim) *Quote {
	t.Helper()
	if claim.Quote == nil {
		t.Fatalf("claim has no quote, reason %q", claim.Reason)
	}
	if claim.ProofLevel() != ProofReference || claim.Reason != "" {
		t.Fatalf("claim = %+v, want a reference claim", claim)
	}
	return claim.Quote
}

func TestPriceBuildsClaimFromTheTradeHourCandle(t *testing.T) {
	var request *http.Request
	fixture := serveFile(t, solFixture)
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		request = r.Clone(context.Background())
		fixture(w, r)
	})

	quote := requireQuote(t, h.service.Price(context.Background(), nil, &tradeTime))

	if request.URL.Path != "/coins/solana/ohlc/range" {
		t.Fatalf("path = %q", request.URL.Path)
	}
	wantParams := map[string]string{"vs_currency": "usd", "interval": "hourly", "precision": "full", "from": "1796911200", "to": "1796914800"}
	for name, value := range wantParams {
		if got := request.URL.Query().Get(name); got != value {
			t.Fatalf("query %s = %q, want %q", name, got, value)
		}
	}
	if got := request.Header.Get("x-cg-pro-api-key"); got != testKey {
		t.Fatal("the key must travel in the header")
	}
	if bytes.Contains([]byte(request.URL.String()), []byte(testKey)) {
		t.Fatal("the key must not travel in the URL")
	}

	if quote.Point.String() != "60.20158074293" || quote.Lo.String() != "59.689557134701374" || quote.Hi.String() != "60.52651912344985" {
		t.Fatalf("point=%s lo=%s hi=%s", quote.Point, quote.Lo, quote.Hi)
	}
	if !quote.OpenTime.Equal(candleOpen) || !quote.CloseTime.Equal(candleClose) {
		t.Fatalf("candle = %s to %s", quote.OpenTime, quote.CloseTime)
	}
	if quote.Distance != 1325*time.Second {
		t.Fatalf("distance = %s", quote.Distance)
	}
	if quote.Endpoint != "/coins/solana/ohlc/range" || !reflect.DeepEqual(quote.Params, wantParams) {
		t.Fatalf("source = %s %v", quote.Endpoint, quote.Params)
	}
	if !quote.QueriedAt.Equal(queryTime) {
		t.Fatalf("queried at = %s", quote.QueriedAt)
	}

	raw, err := h.store.Get(context.Background(), quote.RawSHA256)
	if err != nil {
		t.Fatalf("raw response was not stored: %v", err)
	}
	if want, _ := os.ReadFile(solFixture); !bytes.Equal(raw, want) {
		t.Fatal("stored bytes differ from the response")
	}
}

func TestPricePointIsTheNearerEndOfTheCandle(t *testing.T) {
	h := newHarness(t, serveFile(t, solFixture))
	cases := []struct {
		name     string
		offset   time.Duration
		point    string
		distance time.Duration
	}{
		{name: "on the hour uses the open", offset: 0, point: "60.20158074293", distance: 0},
		{name: "half past is a tie and uses the open", offset: 30 * time.Minute, point: "60.20158074293", distance: 30 * time.Minute},
		{name: "after half past uses the close", offset: 31 * time.Minute, point: "59.689557134701374", distance: 29 * time.Minute},
		{name: "last second uses the close", offset: time.Hour - time.Second, point: "59.689557134701374", distance: time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			at := candleOpen.Add(tc.offset)
			quote := requireQuote(t, h.service.Price(context.Background(), nil, &at))
			if quote.Point.String() != tc.point || quote.Distance != tc.distance {
				t.Fatalf("point=%s distance=%s", quote.Point, quote.Distance)
			}
		})
	}
}

func TestPriceUsesTheMeasuredStablecoinValue(t *testing.T) {
	h := newHarness(t, serveFile(t, usdcFixture))

	quote := requireQuote(t, h.service.Price(context.Background(), &usdcMint, &tradeTime))

	if quote.Point.String() != "0.9998064145625499" {
		t.Fatalf("point = %s, a stablecoin must not be assumed to be 1.00", quote.Point)
	}
	if quote.Endpoint != "/coins/usd-coin/ohlc/range" {
		t.Fatalf("endpoint = %s", quote.Endpoint)
	}
}

func TestPriceTreatsWrappedSOLAsSOL(t *testing.T) {
	h := newHarness(t, serveFile(t, solFixture))

	quote := requireQuote(t, h.service.Price(context.Background(), &wsolMint, &tradeTime))

	if quote.Endpoint != "/coins/solana/ohlc/range" {
		t.Fatalf("endpoint = %s", quote.Endpoint)
	}
}

func TestPriceWithoutCallingTheSource(t *testing.T) {
	inCurrentHour := queryTime.Add(10 * time.Minute)
	later := queryTime.Add(2 * time.Hour)
	cases := []struct {
		name   string
		mint   *string
		at     *time.Time
		now    time.Time
		want   Reason
		custom func(*Config)
	}{
		{name: "not a mint address", mint: &badMint, at: &tradeTime, want: ReasonUnsupportedAsset},
		{name: "missing block time", mint: &bonkMint, at: nil, want: ReasonMissingBlockTime},
		{name: "candle still open", at: &inCurrentHour, now: queryTime.Add(20 * time.Minute), want: ReasonCandleNotClosed},
		{name: "time in the future", at: &later, want: ReasonCandleNotClosed},
		{name: "no API key", at: &tradeTime, want: ReasonSourceUnavailable, custom: func(c *Config) { c.APIKey = secret.Secret{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, serveText(http.StatusOK, "[]"), func(c *Config) {
				if !tc.now.IsZero() {
					c.Now = func() time.Time { return tc.now }
				}
				if tc.custom != nil {
					tc.custom(c)
				}
			})

			requireReason(t, h.service.Price(context.Background(), tc.mint, tc.at), tc.want)

			if got := h.calls.Load(); got != 0 {
				t.Fatalf("source was called %d times", got)
			}
		})
	}
}

func TestPriceWhenTheCandleIsMissing(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want Reason
	}{
		{name: "just closed may still be published", now: candleClose.Add(time.Minute), want: ReasonCandleNotClosed},
		{name: "old hour has no data", now: queryTime, want: ReasonNoData},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, serveText(http.StatusOK, "[]"), func(c *Config) {
				c.Now = func() time.Time { return tc.now }
			})

			requireReason(t, h.service.Price(context.Background(), nil, &tradeTime), tc.want)
			requireReason(t, h.service.Price(context.Background(), nil, &tradeTime), tc.want)

			if got := h.calls.Load(); got != 2 {
				t.Fatalf("a missing candle must not be cached, calls = %d", got)
			}
		})
	}
}

func TestPriceWhenTheSourceFails(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{name: "rate limited", handler: serveText(http.StatusTooManyRequests, `{"status":{}}`)},
		{name: "server error", handler: serveText(http.StatusInternalServerError, "oops")},
		{name: "rejected key", handler: serveText(http.StatusUnauthorized, `{"status":{}}`)},
		{name: "not JSON", handler: serveText(http.StatusOK, "<html>")},
		{name: "short row", handler: serveText(http.StatusOK, `[[1796914800000,60.2]]`)},
		{name: "low above high", handler: serveText(http.StatusOK, `[[1796914800000,60,59,61,60]]`)},
		{name: "negative price", handler: serveText(http.StatusOK, `[[1796914800000,-1,-1,-1,-1]]`)},
		{name: "absurd exponent", handler: serveText(http.StatusOK, `[[1796914800000,6e999,6e999,6e999,6e999]]`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.handler)

			requireReason(t, h.service.Price(context.Background(), nil, &tradeTime), ReasonSourceUnavailable)
			requireReason(t, h.service.Price(context.Background(), nil, &tradeTime), ReasonSourceUnavailable)

			if got := h.calls.Load(); got != 2 {
				t.Fatalf("a failure must not be cached, calls = %d", got)
			}
			if bytes.Contains(h.logs.Bytes(), []byte(testKey)) {
				t.Fatalf("the key reached the log: %s", h.logs)
			}
			if h.logs.Len() == 0 {
				t.Fatal("a source failure must be logged")
			}
		})
	}
}

func TestPriceDoesNotFollowRedirects(t *testing.T) {
	var leaked atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked.Add(1) }))
	t.Cleanup(other.Close)
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	})

	requireReason(t, h.service.Price(context.Background(), nil, &tradeTime), ReasonSourceUnavailable)

	if leaked.Load() != 0 {
		t.Fatal("the redirect was followed")
	}
}

func TestPriceDoesNotLogTheKeyOnNetworkFailure(t *testing.T) {
	h := newHarness(t, serveText(http.StatusOK, "[]"))
	h.service.client.baseURL = "http://127.0.0.1:1"

	requireReason(t, h.service.Price(context.Background(), nil, &tradeTime), ReasonSourceUnavailable)

	if bytes.Contains(h.logs.Bytes(), []byte(testKey)) {
		t.Fatalf("the key reached the log: %s", h.logs)
	}
}

func TestPriceCachesByAssetAndHour(t *testing.T) {
	now := queryTime
	h := newHarness(t, serveFile(t, solFixture), func(c *Config) {
		c.Now = func() time.Time { return now }
	})

	first := requireQuote(t, h.service.Price(context.Background(), nil, &tradeTime))
	now = now.Add(time.Hour)
	second := requireQuote(t, h.service.Price(context.Background(), nil, &tradeTime))

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("the same trade must give the same claim: %+v != %+v", first, second)
	}
	if got := h.calls.Load(); got != 1 {
		t.Fatalf("calls = %d, want 1", got)
	}
}

func TestPriceSharesOneRequestBetweenConcurrentCallers(t *testing.T) {
	release := make(chan struct{})
	fixture := serveFile(t, solFixture)
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		<-release
		fixture(w, r)
	})

	const callers = 20
	claims := make([]Claim, callers)
	var started, done sync.WaitGroup
	started.Add(callers)
	done.Add(callers)
	for i := range callers {
		go func() {
			defer done.Done()
			started.Done()
			claims[i] = h.service.Price(context.Background(), nil, &tradeTime)
		}()
	}
	started.Wait()
	time.Sleep(50 * time.Millisecond)
	close(release)
	done.Wait()

	for _, claim := range claims {
		requireQuote(t, claim)
	}
	if got := h.calls.Load(); got != 1 {
		t.Fatalf("calls = %d, want 1", got)
	}
}

func TestPriceLimitsRequestsInFlight(t *testing.T) {
	var inFlight, peak atomic.Int32
	h := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		current := inFlight.Add(1)
		for seen := peak.Load(); current > seen && !peak.CompareAndSwap(seen, current); seen = peak.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
		_, _ = w.Write([]byte("[]"))
	})

	var done sync.WaitGroup
	for i := range 3 * maxConcurrentRequests {
		done.Add(1)
		go func() {
			defer done.Done()
			at := tradeTime.Add(-time.Duration(i) * time.Hour)
			h.service.Price(context.Background(), nil, &at)
		}()
	}
	done.Wait()

	if got := peak.Load(); got > maxConcurrentRequests {
		t.Fatalf("%d requests in flight, want at most %d", got, maxConcurrentRequests)
	}
	if got := h.calls.Load(); got != 3*maxConcurrentRequests {
		t.Fatalf("calls = %d, every candle must still be asked for", got)
	}
}

// waitFor polls a condition that another goroutine will make true.
func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func (h *harness) pending() int {
	h.service.candles.mu.Lock()
	defer h.service.candles.mu.Unlock()
	return len(h.service.candles.pending)
}

// blockedHarness serves empty responses only after release is called.
func blockedHarness(t *testing.T) (*harness, func()) {
	t.Helper()
	blocked := make(chan struct{})
	release := sync.OnceFunc(func() { close(blocked) })
	h := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		<-blocked
		_, _ = w.Write([]byte("[]"))
	})
	t.Cleanup(release)
	return h, release
}

// priceHoursBack asks, in the background, for one candle per hour.
func (h *harness) priceHoursBack(ctx context.Context, done *sync.WaitGroup, from, count int) {
	for i := from; i < from+count; i++ {
		done.Add(1)
		go func() {
			defer done.Done()
			at := tradeTime.Add(-time.Duration(i) * time.Hour)
			h.service.Price(ctx, nil, &at)
		}()
	}
}

func TestPriceDropsQueuedRequestsNobodyWaitsFor(t *testing.T) {
	h, release := blockedHarness(t)
	ctx, giveUp := context.WithCancel(context.Background())
	defer giveUp()

	var callers sync.WaitGroup
	h.priceHoursBack(ctx, &callers, 0, 3*maxConcurrentRequests)
	waitFor(t, "a full queue", func() bool {
		return h.pending() == 3*maxConcurrentRequests && h.calls.Load() == maxConcurrentRequests
	})
	giveUp()
	callers.Wait()
	release()
	waitFor(t, "the queue to empty", func() bool { return h.pending() == 0 })

	if got := h.calls.Load(); got != maxConcurrentRequests {
		t.Fatalf("calls = %d, only the %d already started should reach the source", got, maxConcurrentRequests)
	}

	// A dropped hour is asked for again when somebody wants it.
	for i := range 3 * maxConcurrentRequests {
		at := tradeTime.Add(-time.Duration(i) * time.Hour)
		requireReason(t, h.service.Price(context.Background(), nil, &at), ReasonNoData)
	}
}

func TestPriceKeepsAQueuedRequestSomeoneStillWaitsFor(t *testing.T) {
	h, release := blockedHarness(t)
	var blockers sync.WaitGroup
	h.priceHoursBack(context.Background(), &blockers, 1, maxConcurrentRequests)
	waitFor(t, "every slot to be taken", func() bool { return h.calls.Load() == maxConcurrentRequests })

	ctx, giveUp := context.WithCancel(context.Background())
	defer giveUp()
	left, stayed := make(chan Claim, 1), make(chan Claim, 1)
	at := tradeTime
	key := keyAt(nativeCoinID, at)
	go func() { left <- h.service.Price(ctx, nil, &at) }()
	go func() { stayed <- h.service.Price(context.Background(), nil, &at) }()
	waitFor(t, "both callers to queue", func() bool {
		h.service.candles.mu.Lock()
		defer h.service.candles.mu.Unlock()
		queued := h.service.candles.pending[key]
		return queued != nil && queued.waiters == 2
	})
	giveUp()
	requireReason(t, <-left, ReasonSourceUnavailable)
	release()

	requireReason(t, <-stayed, ReasonNoData)
	blockers.Wait()
	if got := h.calls.Load(); got != maxConcurrentRequests+1 {
		t.Fatalf("calls = %d, the queued request must still run", got)
	}
}

func TestPriceStopsWaitingWhenTheCallerGivesUp(t *testing.T) {
	release := make(chan struct{})
	h := newHarness(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()

	requireReason(t, h.service.Price(ctx, nil, &tradeTime), ReasonSourceUnavailable)

	if waited := time.Since(start); waited > time.Second {
		t.Fatalf("waited %s after the caller gave up", waited)
	}
}

func TestNewRequiresAStore(t *testing.T) {
	if _, err := New(Config{APIKey: secret.New(testKey), Network: solana.NetworkDevnet}); err == nil {
		t.Fatal("expected an error without a raw store")
	}
}

func TestKeyFromEnv(t *testing.T) {
	t.Setenv(EnvAPIKey, "  "+testKey+"  ")
	if got := KeyFromEnv(); got.Reveal() != testKey {
		t.Fatalf("key = %q", got)
	}
}
