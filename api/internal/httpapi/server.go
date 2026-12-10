// Package httpapi exposes the ChainTax engine over HTTP.
package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/solana"
)

const (
	// DefaultRateLimitPerMinute bounds requests per client IP.
	DefaultRateLimitPerMinute = 30
	// rateLimitWindow is the fixed window of the per-IP limiter.
	rateLimitWindow = time.Minute
	// maxTransactionsPerQuery mirrors the reader cap.
	maxTransactionsPerQuery = solana.MaxTransactionsPerQuery
)

// Reader is the Solana reader the endpoint depends on.
type Reader interface {
	Query(ctx context.Context, address solana.Address, limit int) (solana.QueryResult, error)
}

// Config configures the HTTP handler.
type Config struct {
	Reader Reader
	Engine *events.Engine
	Logger *slog.Logger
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
	reader      Reader
	engine      *events.Engine
	logger      *slog.Logger
	limiter     *rateLimiter
	proxyHeader string
	now         func() time.Time
}

// New validates its dependencies and returns a server.
func New(cfg Config) (*Server, error) {
	if cfg.Reader == nil {
		return nil, errors.New("httpapi: reader is required")
	}
	if cfg.Engine == nil {
		return nil, errors.New("httpapi: engine is required")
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
		reader:      cfg.Reader,
		engine:      cfg.Engine,
		logger:      logger,
		limiter:     newRateLimiter(limit, rateLimitWindow, now),
		proxyHeader: cfg.TrustedProxyHeader,
		now:         now,
	}, nil
}

// Handler returns the routes wrapped in request ID, logging, recover and
// per-IP rate limiting middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.health)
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
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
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

	result, err := s.reader.Query(r.Context(), address, maxTransactionsPerQuery)
	if err != nil {
		s.writeReaderError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, buildResponse(address, result, s.engine))
}

func (s *Server) notFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, codeNotFound, "resource not found")
}

func (s *Server) writeReaderError(w http.ResponseWriter, r *http.Request, err error) {
	status, code := http.StatusBadGateway, codeUpstreamUnavailable
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		status, code = http.StatusGatewayTimeout, codeUpstreamTimeout
	}
	s.logger.Error("wallet query failed",
		"request_id", requestIDFrom(r.Context()),
		"status", status,
		"error", err,
	)
	writeError(w, status, code, "wallet query could not be completed")
}

type healthResponse struct {
	Status string `json:"status"`
}

type walletResponse struct {
	Wallet       string              `json:"wallet"`
	Coverage     solana.Coverage     `json:"coverage"`
	Events       []events.Event      `json:"events"`
	Unclassified []unclassifiedEvent `json:"unclassified"`
	Quarantined  []events.Event      `json:"quarantined"`
}

type unclassifiedEvent struct {
	Signature string `json:"signature"`
	Reason    string `json:"reason"`
}

func buildResponse(address solana.Address, result solana.QueryResult, engine *events.Engine) walletResponse {
	response := walletResponse{
		Wallet:       address.String(),
		Coverage:     result.Coverage,
		Events:       []events.Event{},
		Unclassified: []unclassifiedEvent{},
		Quarantined:  []events.Event{},
	}
	for _, record := range result.Transactions {
		if record.Transaction == nil {
			continue
		}
		signature := record.Signature
		if signature == "" && len(record.Transaction.Transaction.Signatures) > 0 {
			signature = record.Transaction.Transaction.Signatures[0]
		}
		derived := engine.Derive(signature, record.Transaction, address)
		response.Events = append(response.Events, derived.Events...)
		response.Quarantined = append(response.Quarantined, derived.Quarantined...)
		for _, item := range derived.Unclassified {
			response.Unclassified = append(response.Unclassified, unclassifiedEvent{
				Signature: item.Signature,
				Reason:    item.Reason,
			})
		}
	}
	return response
}
