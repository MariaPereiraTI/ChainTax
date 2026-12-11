// Package httpapi exposes the ChainTax engine over HTTP.
package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/solana"
)

const (
	// DefaultRateLimitPerMinute bounds requests per client IP.
	DefaultRateLimitPerMinute = 30
	// rateLimitWindow is the fixed window of the per-IP limiter.
	rateLimitWindow = time.Minute
	// defaultPageLimit and maxPageLimit come from the contract: one page holds
	// at most 20 transactions because the public RPC rate-limits calls.
	defaultPageLimit = solana.MaxTransactionsPerQuery
	maxPageLimit     = solana.MaxTransactionsPerQuery
	// networkMainnet is the only network the API reads.
	networkMainnet = "mainnet-beta"
)

var (
	errInvalidLimit  = errors.New("invalid limit")
	errInvalidCursor = errors.New("invalid cursor")
)

// Reader is the Solana reader the endpoint depends on.
type Reader interface {
	Query(ctx context.Context, address solana.Address, opts solana.QueryOptions) (solana.QueryResult, error)
}

// Config configures the HTTP handler.
type Config struct {
	Reader Reader
	Engine *events.Engine
	Prices Pricer
	// PricingTimeout bounds the price lookups of one page. Zero means
	// DefaultPricingTimeout.
	PricingTimeout time.Duration
	Logger         *slog.Logger
	// RateLimitPerMinute is requests per client IP per minute. Zero disables
	// the limiter.
	RateLimitPerMinute int
	// TrustedProxyHeader names the forwarded header the deployment host
	// documents. It is ignored when empty.
	TrustedProxyHeader string
	// Now is injectable for tests; it defaults to time.Now.
	Now func() time.Time
}

// Server is the HTTP handler of the API.
type Server struct {
	reader         Reader
	engine         *events.Engine
	prices         Pricer
	pricingTimeout time.Duration
	logger         *slog.Logger
	limiter        *rateLimiter
	proxyHeader    string
	now            func() time.Time
}

// New validates its dependencies and returns a server.
func New(cfg Config) (*Server, error) {
	if cfg.Reader == nil {
		return nil, errors.New("httpapi: reader is required")
	}
	if cfg.Engine == nil {
		return nil, errors.New("httpapi: engine is required")
	}
	if cfg.Prices == nil {
		return nil, errors.New("httpapi: prices is required")
	}
	pricingTimeout := cfg.PricingTimeout
	if pricingTimeout <= 0 {
		pricingTimeout = DefaultPricingTimeout
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	limit := cfg.RateLimitPerMinute
	if limit < 0 {
		limit = 0
	}
	return &Server{
		reader:         cfg.Reader,
		engine:         cfg.Engine,
		prices:         cfg.Prices,
		pricingTimeout: pricingTimeout,
		logger:         logger,
		limiter:        newRateLimiter(limit, rateLimitWindow, now),
		proxyHeader:    cfg.TrustedProxyHeader,
		now:            now,
	}, nil
}

// Handler returns the routes wrapped in request ID, logging, recover and
// per-IP rate limiting middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.health)
	mux.HandleFunc("/v1/health", s.health)
	mux.HandleFunc("/v1/wallets/{address}/events", s.walletEvents)
	mux.HandleFunc("/", s.notFound)

	var handler http.Handler = mux
	handler = s.rateLimit(handler)
	handler = s.recover(handler)
	handler = s.logging(handler)
	handler = s.requestID(handler)
	return handler
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, http.MethodGet, http.MethodHead)
		return
	}
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (s *Server) walletEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	address, err := solana.ParseAddress(r.PathValue("address"))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidAddress,
			"wallet address is not a valid base58 Solana public key")
		return
	}

	limit, err := pageLimit(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidLimit,
			"limit must be an integer from 1 to 20")
		return
	}
	cursor, err := pageCursor(r, address)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidCursor,
			"cursor is malformed or belongs to another address")
		return
	}

	result, err := s.reader.Query(r.Context(), address, solana.QueryOptions{Limit: limit, Before: cursor})
	if err != nil {
		s.writeReaderError(w, r, err)
		return
	}

	response, err := buildResponse(address, result, s.engine)
	if err != nil {
		s.logger.Error("derive events failed",
			"request_id", requestIDFrom(r.Context()),
			"error", err,
		)
		writeError(w, http.StatusInternalServerError, codeInternal, "wallet query could not be completed")
		return
	}
	s.attachPrices(r.Context(), response.Transactions)
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) notFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, codeNotFound, "resource not found")
}

func (s *Server) writeReaderError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.Error("wallet query failed",
		"request_id", requestIDFrom(r.Context()),
		"status", http.StatusBadGateway,
		"error", err,
	)
	writeError(w, http.StatusBadGateway, codeUpstreamUnavailable,
		"wallet query could not be completed, retry later")
}

// pageLimit reads the contract's limit query parameter. An absent value means
// the default; anything that is not an integer from 1 to maxPageLimit fails.
func pageLimit(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return defaultPageLimit, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > maxPageLimit {
		return 0, errInvalidLimit
	}
	return value, nil
}

// pageCursor decodes the opaque cursor into the signature the page starts
// after. The address is inside the cursor so it cannot be replayed on another
// wallet.
func pageCursor(r *http.Request, address solana.Address) (string, error) {
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return "", nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return "", errInvalidCursor
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 || parts[0] != address.String() {
		return "", errInvalidCursor
	}
	signature, err := solana.ParseSignature(parts[1])
	if err != nil {
		return "", errInvalidCursor
	}
	return signature, nil
}

func encodeCursor(address solana.Address, signature string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(address.String() + ":" + signature))
}

type healthResponse struct {
	Status string `json:"status"`
}

type walletResponse struct {
	Address      string                `json:"address"`
	Network      string                `json:"network"`
	Transactions []transactionResponse `json:"transactions"`
	Page         pageResponse          `json:"page"`
	NextCursor   *string               `json:"next_cursor"`
}

type transactionResponse struct {
	Signature string          `json:"signature"`
	Slot      uint64          `json:"slot"`
	BlockTime *time.Time      `json:"block_time"`
	Succeeded bool            `json:"succeeded"`
	Kind      string          `json:"kind"`
	Events    []eventResponse `json:"events"`
	Fee       *feeResponse    `json:"fee"`
	RawHash   string          `json:"raw_hash"`
}

type eventResponse struct {
	ID        string       `json:"id"`
	Direction string       `json:"direction"`
	Asset     events.Asset `json:"asset"`
	Amount    string       `json:"amount"`
	InTotals  bool         `json:"in_totals"`
	// ExcludedReason says why an event is out of the totals; null when it
	// counts.
	ExcludedReason *string    `json:"excluded_reason"`
	Price          priceClaim `json:"price"`
}

type feeResponse struct {
	PaidByOwner bool       `json:"paid_by_owner"`
	Amount      string     `json:"amount"`
	Price       priceClaim `json:"price"`
}

type pageResponse struct {
	From              *time.Time `json:"from"`
	To                *time.Time `json:"to"`
	HistoryComplete   bool       `json:"history_complete"`
	UnavailableCount  int        `json:"unavailable_count"`
	FailedDecodeCount int        `json:"failed_decode_count"`
}

// priceClaim mirrors the contract's PriceClaim: a reference claim carries the
// quote it came from, a no_price claim carries only its reason.
type priceClaim struct {
	ProofLevel      string       `json:"proof_level"`
	PointUSD        *string      `json:"point_usd"`
	LoUSD           *string      `json:"lo_usd"`
	HiUSD           *string      `json:"hi_usd"`
	ValueUSD        *valueUSD    `json:"value_usd"`
	Reason          *string      `json:"reason"`
	Source          *priceSource `json:"source"`
	Candle          *candle      `json:"candle"`
	DistanceSeconds *int64       `json:"distance_seconds"`
	Granularity     *string      `json:"granularity"`
	QueriedAt       *time.Time   `json:"queried_at"`
	RawHash         *string      `json:"raw_hash"`
	// Basis and Pools appear only on a price built from liquidity pools, so an
	// aggregated claim keeps exactly the fields of v1.
	Basis *string     `json:"basis,omitempty"`
	Pools []poolClaim `json:"pools,omitempty"`
}

// poolClaim is one pool a pool-based price looked at, with the pool's own
// numbers for the hour and whether they counted.
type poolClaim struct {
	Address    string      `json:"address"`
	ReserveUSD string      `json:"reserve_usd"`
	VolumeUSD  *string     `json:"volume_usd"`
	PointUSD   *string     `json:"point_usd"`
	LoUSD      *string     `json:"lo_usd"`
	HiUSD      *string     `json:"hi_usd"`
	Used       bool        `json:"used"`
	Dropped    *string     `json:"dropped"`
	Source     priceSource `json:"source"`
	QueriedAt  *time.Time  `json:"queried_at"`
	RawHash    string      `json:"raw_hash"`
}

type valueUSD struct {
	Point string `json:"point"`
	Lo    string `json:"lo"`
	Hi    string `json:"hi"`
}

type priceSource struct {
	Provider string            `json:"provider"`
	Endpoint string            `json:"endpoint"`
	Params   map[string]string `json:"params"`
}

type candle struct {
	OpenTime  time.Time `json:"open_time"`
	CloseTime time.Time `json:"close_time"`
}

// buildResponse renders one page without prices, which attachPrices fills. It
// fails only when the RPC data cannot be rendered exactly, which is an internal
// error and never a partial number.
func buildResponse(address solana.Address, result solana.QueryResult, engine *events.Engine) (walletResponse, error) {
	response := walletResponse{
		Address:      address.String(),
		Network:      networkMainnet,
		Transactions: make([]transactionResponse, 0, len(result.Transactions)),
		Page: pageResponse{
			HistoryComplete:   !result.Coverage.Truncated,
			UnavailableCount:  result.Coverage.UnavailableCount,
			FailedDecodeCount: result.Coverage.FailedDecodeCount,
		},
	}

	var older *time.Time
	var newer *time.Time
	for _, record := range result.Transactions {
		if record.Signature == "" && record.Transaction != nil && len(record.Transaction.Transaction.Signatures) > 0 {
			record.Signature = record.Transaction.Transaction.Signatures[0]
		}
		derived, included, err := engine.Derive(record, address)
		if err != nil {
			return walletResponse{}, err
		}
		if !included {
			continue
		}

		item := transactionResponse{
			Signature: derived.Signature,
			Slot:      derived.Slot,
			BlockTime: derived.BlockTime,
			Succeeded: derived.Succeeded,
			Kind:      derived.Kind,
			Events:    make([]eventResponse, 0, len(derived.Events)),
			RawHash:   derived.RawHash,
		}
		for _, event := range derived.Events {
			item.Events = append(item.Events, eventResponse{
				ID:             event.ID,
				Direction:      event.Direction,
				Asset:          event.Asset,
				Amount:         event.Amount,
				InTotals:       event.InTotals,
				ExcludedReason: excludedReason(event),
			})
		}
		if derived.Fee != nil {
			item.Fee = &feeResponse{
				PaidByOwner: true,
				Amount:      derived.Fee.Amount,
			}
		}
		response.Transactions = append(response.Transactions, item)

		if derived.BlockTime != nil {
			if older == nil || derived.BlockTime.Before(*older) {
				older = derived.BlockTime
			}
			if newer == nil || derived.BlockTime.After(*newer) {
				newer = derived.BlockTime
			}
		}
	}

	response.Page.From = older
	response.Page.To = newer

	if result.Coverage.Truncated && len(result.Transactions) > 0 {
		last := result.Transactions[len(result.Transactions)-1]
		signature := last.Signature
		if signature == "" && last.Transaction != nil && len(last.Transaction.Transaction.Signatures) > 0 {
			signature = last.Transaction.Transaction.Signatures[0]
		}
		if signature != "" {
			cursor := encodeCursor(address, signature)
			response.NextCursor = &cursor
		}
	}
	return response, nil
}

func excludedReason(event events.Event) *string {
	if event.ExcludedReason == "" {
		return nil
	}
	reason := event.ExcludedReason
	return &reason
}
