package prices

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// EnvAPIKey names the variable that holds the CoinGecko key.
const EnvAPIKey = "COINGECKO_API_KEY"

const (
	// requestTimeout bounds one CoinGecko call. The server cuts a response at
	// 30 seconds and the wallet read may use 20 of them.
	requestTimeout = 5 * time.Second
	// publishGrace is how long a closed hour may still be missing at the
	// source before the lack of a candle is treated as permanent.
	publishGrace = 15 * time.Minute
	// maxCachedCandles bounds memory; the cache restarts when it fills up.
	maxCachedCandles = 10_000
	// maxConcurrentRequests keeps a page with many hours from hitting the
	// source all at once.
	maxConcurrentRequests = 8
)

// KeyFromEnv reads the CoinGecko key. It may be empty.
func KeyFromEnv() string {
	return strings.TrimSpace(os.Getenv(EnvAPIKey))
}

// RawStore keeps the exact response bytes, so a claim can be audited later.
type RawStore interface {
	Put(ctx context.Context, key string, data []byte) error
}

// Config configures the price service.
type Config struct {
	// APIKey is the CoinGecko Pro key. Without it every supported asset is
	// source_unavailable.
	APIKey string
	Store  RawStore
	Logger *slog.Logger
	// Now is injectable for tests; it defaults to time.Now.
	Now func() time.Time
}

// Service answers price claims and is safe for concurrent use.
type Service struct {
	client *client
	store  RawStore
	logger *slog.Logger
	now    func() time.Time
	// slots holds one token per request in flight.
	slots chan struct{}

	mu      sync.Mutex
	cache   map[candleKey]candle
	pending map[candleKey]*fetch
}

// fetch is one request in flight, shared by everyone asking for its candle.
type fetch struct {
	done chan struct{}
	// waiters counts the callers still waiting; it is guarded by Service.mu.
	waiters int
	candle  candle
	reason  Reason
}

// New validates its dependencies and fills defaults.
func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, errors.New("prices: raw store is required")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		client:  newClient(cfg.APIKey),
		store:   cfg.Store,
		logger:  logger,
		now:     now,
		slots:   make(chan struct{}, maxConcurrentRequests),
		cache:   make(map[candleKey]candle),
		pending: make(map[candleKey]*fetch),
	}, nil
}

// Price claims the USD price of one asset at the given time. A nil mint is
// native SOL. It never fails: a missing price comes with its reason.
func (s *Service) Price(ctx context.Context, mint *string, at *time.Time) Claim {
	if at == nil {
		return noPrice(ReasonMissingBlockTime)
	}
	coin, supported := coinID(mint)
	if !supported {
		return noPrice(ReasonUnsupportedAsset)
	}
	key := keyAt(coin, *at)
	if s.now().Before(key.closeTime()) {
		return noPrice(ReasonCandleNotClosed)
	}
	found, reason := s.candle(ctx, key)
	if reason != "" {
		return noPrice(reason)
	}
	return Claim{Quote: found.quote(*at)}
}

// candle returns a closed candle from the cache or from CoinGecko, making one
// request however many callers want it.
func (s *Service) candle(ctx context.Context, key candleKey) (candle, Reason) {
	if s.client.apiKey == "" {
		return candle{}, ReasonSourceUnavailable
	}

	s.mu.Lock()
	if cached, ok := s.cache[key]; ok {
		s.mu.Unlock()
		return cached, ""
	}
	inFlight, ok := s.pending[key]
	if !ok {
		inFlight = &fetch{done: make(chan struct{})}
		s.pending[key] = inFlight
		// A request already sent outlives a caller that gives up, so it
		// still fills the cache for the others.
		go s.run(context.WithoutCancel(ctx), key, inFlight)
	}
	inFlight.waiters++
	s.mu.Unlock()

	select {
	case <-inFlight.done:
		return inFlight.candle, inFlight.reason
	case <-ctx.Done():
		s.mu.Lock()
		inFlight.waiters--
		s.mu.Unlock()
		return candle{}, ReasonSourceUnavailable
	}
}

func (s *Service) run(ctx context.Context, key candleKey, inFlight *fetch) {
	// Time spent waiting for a slot does not count against the request.
	s.slots <- struct{}{}
	defer func() { <-s.slots }()
	if s.abandoned(key, inFlight) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	inFlight.candle, inFlight.reason = s.load(ctx, key)

	s.mu.Lock()
	defer s.mu.Unlock()
	if inFlight.reason == "" {
		if len(s.cache) >= maxCachedCandles {
			clear(s.cache)
		}
		s.cache[key] = inFlight.candle
	}
	delete(s.pending, key)
	close(inFlight.done)
}

// abandoned drops a request that reached its turn with nobody left waiting, so
// a slow source cannot leave a backlog ahead of new callers.
func (s *Service) abandoned(key candleKey, inFlight *fetch) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inFlight.waiters > 0 {
		return false
	}
	inFlight.reason = ReasonSourceUnavailable
	delete(s.pending, key)
	close(inFlight.done)
	return true
}

// load asks CoinGecko, stores the response and only then reads it.
func (s *Service) load(ctx context.Context, key candleKey) (candle, Reason) {
	raw, err := s.client.get(ctx, key.endpoint(), key.params())
	if err != nil {
		return s.unavailable(key, err)
	}
	queriedAt := s.now().UTC().Truncate(time.Second)

	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	if err := s.store.Put(ctx, hash, raw); err != nil {
		return s.unavailable(key, err)
	}

	found, err := parseCandle(raw, key)
	if errors.Is(err, errNoCandle) {
		if s.now().Sub(key.closeTime()) < publishGrace {
			return candle{}, ReasonCandleNotClosed
		}
		return candle{}, ReasonNoData
	}
	if err != nil {
		return s.unavailable(key, err)
	}
	found.queriedAt, found.rawSHA256 = queriedAt, hash
	return found, ""
}

func (s *Service) unavailable(key candleKey, err error) (candle, Reason) {
	s.logger.Warn("price unavailable",
		"coin", key.coin,
		"candle_close", key.closeTime(),
		"error", err,
	)
	return candle{}, ReasonSourceUnavailable
}
