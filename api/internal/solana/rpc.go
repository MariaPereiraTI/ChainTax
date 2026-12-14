package solana

import (
	"bytes"
	"chaintax/api/internal/secret"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	jsonRPCVersion = "2.0"
	jsonRPCID      = 1

	// MaxResponseBytes bounds a single RPC response body.
	MaxResponseBytes = 8 << 20 // 8 MiB

	// DefaultRequestTimeout bounds one HTTP attempt.
	DefaultRequestTimeout = 15 * time.Second
	// DefaultMaxAttempts includes the first try.
	DefaultMaxAttempts = 4
	// DefaultBaseDelay is the first retry delay before jitter.
	DefaultBaseDelay = 200 * time.Millisecond
	// DefaultMaxDelay caps the exponential backoff.
	DefaultMaxDelay = 5 * time.Second
)

var (
	// ErrMissingRPCURL reports an empty CHAINTAX_SOLANA_RPC_URL.
	ErrMissingRPCURL = errors.New("solana RPC URL is required")
	// ErrInvalidRPCURL reports a URL that is not http(s).
	ErrInvalidRPCURL = errors.New("solana RPC URL is invalid")
	// ErrNetwork reports a transport failure without exposing the URL.
	ErrNetwork = errors.New("solana RPC network error")
	// ErrResponseTooLarge reports a body above MaxResponseBytes.
	ErrResponseTooLarge = errors.New("solana RPC response too large")
	// ErrInvalidResponse reports a body that is not a JSON-RPC response.
	ErrInvalidResponse = errors.New("solana RPC response invalid")
)

// RPCError is a JSON-RPC error returned with HTTP 200.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error implements error.
//
// The message comes from the provider, which may fill it with the request it
// got, so it is cut and stripped of control characters. RPCClient also removes
// the endpoint from it.
func (e *RPCError) Error() string {
	return fmt.Sprintf("json-rpc error %d: %s", e.Code, secret.Clean(e.Message))
}

// RPCClient calls a Solana JSON-RPC endpoint with retries and a fixed id.
type RPCClient struct {
	url              secret.Secret
	redactor         secret.Redactor
	httpClient       *http.Client
	maxResponseBytes int64
	maxAttempts      int
	baseDelay        time.Duration
	maxDelay         time.Duration
	sleep            func(context.Context, time.Duration) error
	jitter           func() float64
}

// secureTransport accepts https, and http only for the machine itself. The URL
// carries the provider's key, so over http it would cross the network in the
// clear. Loopback is how a local relay or a test server is reached.
func secureTransport(u *url.URL) bool {
	switch u.Scheme {
	case "https":
		return true
	case "http":
		host := strings.ToLower(u.Hostname())
		if host == "localhost" {
			return true
		}
		address, err := netip.ParseAddr(host)
		return err == nil && address.IsLoopback()
	default:
		return false
	}
}

// RPCClientConfig configures NewRPCClient. Zero values use defaults.
type RPCClientConfig struct {
	URL        secret.Secret
	HTTPClient *http.Client
}

// NewRPCClient validates the endpoint and returns a client safe for
// concurrent use. The URL is never included in errors or logs.
func NewRPCClient(cfg RPCClientConfig) (*RPCClient, error) {
	if strings.TrimSpace(cfg.URL.Reveal()) == "" {
		return nil, ErrMissingRPCURL
	}
	parsed, err := url.Parse(cfg.URL.Reveal())
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return nil, ErrInvalidRPCURL
	}
	if !secureTransport(parsed) {
		return nil, ErrInvalidRPCURL
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: DefaultRequestTimeout}
	}
	return &RPCClient{
		url:              cfg.URL,
		redactor:         secret.NewRedactor(secret.URLParts(cfg.URL.Reveal())...),
		httpClient:       httpClient,
		maxResponseBytes: MaxResponseBytes,
		maxAttempts:      DefaultMaxAttempts,
		baseDelay:        DefaultBaseDelay,
		maxDelay:         DefaultMaxDelay,
		sleep:            sleepContext,
		jitter:           rand.Float64,
	}, nil
}

// ErrWrongNetwork reports an endpoint that is not on the network it was
// configured for.
var ErrWrongNetwork = errors.New("solana RPC is on another network")

// genesisHashes identify the networks: a cluster is named by its first block.
var genesisHashes = map[string]string{
	NetworkMainnet: "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d",
	NetworkDevnet:  "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG",
}

// CheckNetwork asks the node for its genesis hash and compares it with the one
// of the network the API was told to read. It measures the network instead of
// trusting the URL or its name: a mainnet endpoint set as devnet, or the other
// way round, would otherwise label real data with the wrong network.
func (c *RPCClient) CheckNetwork(ctx context.Context, network string) error {
	want, known := genesisHashes[network]
	if !known {
		return fmt.Errorf("%w: %q is not a network the API reads", ErrWrongNetwork, network)
	}
	raw, err := c.call(ctx, "getGenesisHash", []any{})
	if err != nil {
		return err
	}
	var got string
	if err := json.Unmarshal(raw, &got); err != nil || got != want {
		return fmt.Errorf("%w: the node is not %s", ErrWrongNetwork, network)
	}
	return nil
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// call sends one JSON-RPC request and returns the raw result bytes.
// It retries 429, 5xx and transport failures, honoring Retry-After.
func (c *RPCClient) call(ctx context.Context, method string, params any) ([]byte, error) {
	body, err := json.Marshal(rpcRequest{
		JSONRPC: jsonRPCVersion,
		ID:      jsonRPCID,
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: encode request: %w", method, err)
	}

	var delay time.Duration
	for attempt := 1; attempt <= c.maxAttempts; attempt++ {
		if attempt > 1 {
			if err := c.sleep(ctx, delay); err != nil {
				return nil, fmt.Errorf("%s: %w", method, err)
			}
		}

		result, _, err := c.do(ctx, method, body)
		if err == nil {
			return result, nil
		}
		err = c.scrub(err)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("%s: %w", method, ctxErr)
		}
		serverDelay, retryable := retryableError(err)
		if !retryable || attempt == c.maxAttempts {
			return nil, err
		}
		delay = c.backoff(attempt)
		if serverDelay > 0 {
			delay = serverDelay
		}
	}
	return nil, fmt.Errorf("%s: %w", method, ErrNetwork)
}

func (c *RPCClient) do(ctx context.Context, method string, body []byte) ([]byte, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url.Reveal(), bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("%s: build request: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", method, sanitizeTransportError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, c.maxResponseBytes+1))
	if err != nil {
		return nil, 0, fmt.Errorf("%s: read response: %w", method, err)
	}
	if int64(len(raw)) > c.maxResponseBytes {
		return nil, 0, fmt.Errorf("%s: %w", method, ErrResponseTooLarge)
	}
	if resp.StatusCode != http.StatusOK {
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		return nil, retryAfter, &httpStatusError{
			method:     method,
			statusCode: resp.StatusCode,
			retryAfter: retryAfter,
		}
	}
	return c.parseEnvelope(method, raw)
}

func (c *RPCClient) parseEnvelope(method string, raw []byte) ([]byte, time.Duration, error) {
	var envelope struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *RPCError       `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, 0, fmt.Errorf("%s: %w: %v", method, ErrInvalidResponse, err)
	}
	if envelope.Error != nil {
		return nil, 0, fmt.Errorf("%s: %w", method, envelope.Error)
	}
	if envelope.Result == nil {
		return nil, 0, fmt.Errorf("%s: missing result: %w", method, ErrInvalidResponse)
	}
	return envelope.Result, 0, nil
}

type httpStatusError struct {
	method     string
	statusCode int
	retryAfter time.Duration
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("%s: http status %d", e.method, e.statusCode)
}

// retryableError reports whether err may succeed on a new attempt.
func retryableError(err error) (time.Duration, bool) {
	var status *httpStatusError
	if errors.As(err, &status) {
		if status.statusCode == http.StatusTooManyRequests || status.statusCode >= 500 {
			return status.retryAfter, true
		}
		return 0, false
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return 0, true
	}
	return 0, false
}

// sanitizeTransportError removes the endpoint from *url.Error before it is
// propagated or logged.
// scrubbedError is an error whose text no longer names the endpoint. Unwrap
// still leads to the original, so errors.Is and errors.As keep working.
type scrubbedError struct {
	text string
	err  error
}

func (e *scrubbedError) Error() string { return e.text }
func (e *scrubbedError) Unwrap() error { return e.err }

// scrub removes the endpoint from the text of err. Providers and the network
// stack both put it in messages: "dial tcp: lookup <host>", or an error
// message that repeats the request.
func (c *RPCClient) scrub(err error) error {
	text := err.Error()
	if cleaned := c.redactor.Apply(text); cleaned != text {
		return &scrubbedError{text: cleaned, err: err}
	}
	return err
}

func sanitizeTransportError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	sanitized := *urlErr
	sanitized.URL = ""
	return &sanitized
}

func (c *RPCClient) backoff(attempt int) time.Duration {
	delay := c.baseDelay
	for i := 1; i < attempt && delay < c.maxDelay; i++ {
		delay *= 2
	}
	if delay > c.maxDelay {
		delay = c.maxDelay
	}
	factor := 0.5 + c.jitter() // 50% to 150% of the base delay
	return time.Duration(float64(delay) * factor)
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if wait := time.Until(when); wait > 0 {
			return wait
		}
	}
	return 0
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
