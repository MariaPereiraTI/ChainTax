package prices

import (
	"chaintax/api/internal/secret"
	"chaintax/api/internal/solana"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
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
	// maxConcurrentRequests keeps a page with many hours from hitting the
	// source all at once.
	maxConcurrentRequests = 8
)

// KeyFromEnv reads the CoinGecko key. It may be empty.
func KeyFromEnv() secret.Secret {
	return secret.New(strings.TrimSpace(os.Getenv(EnvAPIKey)))
}

// RawStore keeps the exact response bytes, so a claim can be audited later.
type RawStore interface {
	Put(ctx context.Context, key string, data []byte) error
}

// Config configures the price service.
type Config struct {
	// APIKey is the CoinGecko Pro key. Without it every supported asset is
	// source_unavailable.
	APIKey secret.Secret
	Store  RawStore
	Logger *slog.Logger
	// PoolPrices lets a token CoinGecko does not list be priced from several
	// liquid pools that agree. It is off by default: the v1 contract has so far
	// priced only what CoinGecko lists.
	PoolPrices bool
	// Network is the network the wallets are on: mainnet-beta, or devnet,
	// whose few known assets are priced as their mainnet equivalents and
	// whose other tokens are not priced at all. Empty means mainnet-beta.
	Network string
	// Now is injectable for tests; it defaults to time.Now.
	Now func() time.Time
}

// Service answers price claims and is safe for concurrent use.
type Service struct {
	client *client
	store  RawStore
	logger *slog.Logger
	now    func() time.Time

	candles *shared[candleKey, candle]
	coins   *shared[string, string]

	network     string
	poolPrices  bool
	pools       *shared[string, poolList]
	poolCandles *shared[poolKey, poolCandle]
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
	network := cfg.Network
	switch network {
	case "":
		network = solana.NetworkMainnet
	case solana.NetworkMainnet, solana.NetworkDevnet:
	default:
		return nil, fmt.Errorf("prices: unknown network %q", network)
	}
	slots := make(chan struct{}, maxConcurrentRequests)
	return &Service{
		client:  newClient(cfg.APIKey),
		store:   cfg.Store,
		logger:  logger,
		now:     now,
		candles: newShared[candleKey, candle](slots),
		coins:   newShared[string, string](slots),

		network:     network,
		poolPrices:  cfg.PoolPrices,
		pools:       newShared[string, poolList](slots),
		poolCandles: newShared[poolKey, poolCandle](slots),
	}, nil
}

// Network is the network the service prices for.
func (s *Service) Network() string { return s.network }

// Price claims the USD price of one asset at the given time. A nil mint is
// native SOL. It never fails: a missing price comes with its reason.
func (s *Service) Price(ctx context.Context, mint *string, at *time.Time) Claim {
	if at == nil {
		return noPrice(ReasonMissingBlockTime)
	}
	coin, reason := s.coinID(ctx, mint)
	if reason == ReasonUnsupportedAsset && s.poolPrices && s.network != solana.NetworkDevnet && mint != nil && mintPattern.MatchString(*mint) {
		return s.priceFromPools(ctx, *mint, *at)
	}
	if reason != "" {
		return noPrice(reason)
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

// candle returns a closed candle from the cache or from CoinGecko.
func (s *Service) candle(ctx context.Context, key candleKey) (candle, Reason) {
	if s.client.apiKey.IsZero() {
		return candle{}, ReasonSourceUnavailable
	}
	return s.candles.get(ctx, key, func(ctx context.Context) (candle, Reason) {
		return s.load(ctx, key)
	})
}

// keep stores a response under its SHA-256, before anything reads it.
func (s *Service) keep(ctx context.Context, raw []byte) (string, error) {
	hash := sha256Hex(raw)
	return hash, s.store.Put(ctx, hash, raw)
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// load asks CoinGecko, stores the response and only then reads it.
func (s *Service) load(ctx context.Context, key candleKey) (candle, Reason) {
	raw, err := s.client.get(ctx, key.endpoint(), key.params())
	if err != nil {
		return s.unavailable(key, err)
	}
	queriedAt := s.now().UTC().Truncate(time.Second)

	hash, err := s.keep(ctx, raw)
	if err != nil {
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
