package solana

import (
	"chaintax/api/internal/secret"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type recordedRequest struct {
	JSONRPC string            `json:"jsonrpc"`
	ID      int               `json:"id"`
	Method  string            `json:"method"`
	Params  []json.RawMessage `json:"params"`
}

func newTestClient(t *testing.T, serverURL string) *RPCClient {
	t.Helper()
	client, err := NewRPCClient(RPCClientConfig{URL: secret.New(serverURL)})
	if err != nil {
		t.Fatalf("NewRPCClient: %v", err)
	}
	client.sleep = func(context.Context, time.Duration) error { return nil }
	client.jitter = func() float64 { return 0.5 }
	return client
}

func decodeRequest(t *testing.T, r *http.Request) recordedRequest {
	t.Helper()
	var request recordedRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		t.Errorf("decode request: %v", err)
	}
	return request
}

func writeEnvelope(t *testing.T, w http.ResponseWriter, result any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"result":  result,
	}); err != nil {
		t.Errorf("write envelope: %v", err)
	}
}

func TestNewRPCClientValidation(t *testing.T) {
	cases := []struct {
		url  string
		want error
	}{
		{"", ErrMissingRPCURL},
		{"   ", ErrMissingRPCURL},
		{"not a url", ErrInvalidRPCURL},
		{"ftp://example.invalid", ErrInvalidRPCURL},
		{"https://user:secret@example.invalid", ErrInvalidRPCURL},
		// The URL carries the provider's key, so it never travels in clear text
		// to another machine.
		{"http://example.invalid/key-123", ErrInvalidRPCURL},
		{"http://rpc.example.com:8899", ErrInvalidRPCURL},
		{"HTTP://rpc.example.com", ErrInvalidRPCURL},
		{"http://localhost.example.com", ErrInvalidRPCURL},
		{"http://127.0.0.1.example.com", ErrInvalidRPCURL},
		{"http://10.0.0.5:8899", ErrInvalidRPCURL},
		{"http://0.0.0.0:8899", ErrInvalidRPCURL},
		// Loopback is the same machine, as the local relay and the tests use.
		{"http://127.0.0.1:8899", nil},
		{"http://127.9.9.9:8899", nil},
		{"http://localhost:8899", nil},
		{"http://[::1]:8899", nil},
		{"https://rpc.example.com/key-123", nil},
	}
	for _, tc := range cases {
		t.Run(tc.url, func(t *testing.T) {
			_, err := NewRPCClient(RPCClientConfig{URL: secret.New(tc.url)})
			if tc.want == nil {
				if err != nil {
					t.Fatalf("error = %v, want none", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.url != "" && !strings.Contains(tc.url, " ") && strings.Contains(err.Error(), tc.url) {
				t.Fatalf("error leaks URL: %v", err)
			}
		})
	}
}

func TestCallSendsFixedEnvelopeAndReturnsRawResult(t *testing.T) {
	const result = `{"slot":42,"value":"ok"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		if request.JSONRPC != "2.0" {
			t.Errorf("jsonrpc = %q, want 2.0", request.JSONRPC)
		}
		if request.ID != 1 {
			t.Errorf("id = %d, want 1", request.ID)
		}
		if request.Method != "getSlot" {
			t.Errorf("method = %q, want getSlot", request.Method)
		}
		if len(request.Params) != 1 || string(request.Params[0]) != `{"commitment":"confirmed"}` {
			t.Errorf("params = %v", request.Params)
		}
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":`+result+`}`)
	}))
	defer server.Close()

	raw, err := newTestClient(t, server.URL).call(context.Background(), "getSlot", []any{map[string]string{"commitment": "confirmed"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != result {
		t.Fatalf("raw result = %s, want %s", got, result)
	}
}

func TestCallJSONRPCErrorIsNotRetried(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"invalid params"}}`)
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).call(context.Background(), "getTransaction", []any{"sig"})
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("error = %v, want *RPCError", err)
	}
	if rpcErr.Code != -32602 {
		t.Fatalf("code = %d, want -32602", rpcErr.Code)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

func TestCallRetries429HonoringRetryAfter(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		writeEnvelope(t, w, "ok")
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	var delays []time.Duration
	client.sleep = func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	}

	raw, err := client.call(context.Background(), "getSlot", []any{})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != `"ok"` {
		t.Fatalf("result = %s, want \"ok\"", got)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2", got)
	}
	if len(delays) != 1 || delays[0] != 2*time.Second {
		t.Fatalf("delays = %v, want [2s]", delays)
	}
}

func TestCallRetries5xx(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		writeEnvelope(t, w, true)
	}))
	defer server.Close()

	raw, err := newTestClient(t, server.URL).call(context.Background(), "getSlot", []any{})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != "true" {
		t.Fatalf("result = %s", got)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
}

func TestCallDoesNotRetryOther4xx(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).call(context.Background(), "getSlot", []any{})
	if err == nil {
		t.Fatal("expected error")
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

func TestCallStopsAfterMaxAttempts(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	client.maxAttempts = 3
	_, err := client.call(context.Background(), "getSlot", []any{})
	if err == nil {
		t.Fatal("expected error")
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
}

func TestCallHonorsCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(t, w, true)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := newTestClient(t, server.URL).call(ctx, "getSlot", []any{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestCallRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":"`+strings.Repeat("a", 100)+`"}`)
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	client.maxResponseBytes = 32
	_, err := client.call(context.Background(), "getSlot", []any{})
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("error = %v, want ErrResponseTooLarge", err)
	}
}

func TestCallRejectsInvalidResponse(t *testing.T) {
	cases := []string{
		"not json",
		`{"jsonrpc":"2.0","id":1}`,
		`{"jsonrpc":"2.0","id":1,"error":{"code":-32005,"message":"node is behind"}}`,
	}
	for _, body := range cases {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, body)
			}))
			defer server.Close()

			_, err := newTestClient(t, server.URL).call(context.Background(), "getSlot", []any{})
			if err == nil {
				t.Fatal("expected error")
			}
			var rpcErr *RPCError
			if strings.Contains(body, "error") {
				if !errors.As(err, &rpcErr) {
					t.Fatalf("error = %v, want *RPCError", err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatalf("error = %v, want ErrInvalidResponse", err)
			}
		})
	}
}

func TestCallDoesNotLeakURLOnTransportError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	serverURL := server.URL
	server.Close()

	_, err := newTestClient(t, serverURL).call(context.Background(), "getSlot", []any{})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), serverURL) {
		t.Fatalf("error leaks URL: %v", err)
	}
	var urlErr interface{ Unwrap() error }
	if !errors.As(err, &urlErr) {
		t.Fatalf("error = %v, want a wrapped transport error", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	if got := parseRetryAfter("3"); got != 3*time.Second {
		t.Fatalf("seconds = %v, want 3s", got)
	}
	if got := parseRetryAfter("0"); got != 0 {
		t.Fatalf("zero = %v, want 0", got)
	}
	if got := parseRetryAfter("garbage"); got != 0 {
		t.Fatalf("garbage = %v, want 0", got)
	}
	when := time.Now().Add(2 * time.Second).UTC()
	if got := parseRetryAfter(when.Format(http.TimeFormat)); got <= 0 || got > 2*time.Second {
		t.Fatalf("http date = %v, want a positive wait below 2s", got)
	}
}

func TestBackoffGrowsAndIsCapped(t *testing.T) {
	client := &RPCClient{
		baseDelay: 100 * time.Millisecond,
		maxDelay:  150 * time.Millisecond,
		jitter:    func() float64 { return 0.5 },
	}
	if got, want := client.backoff(1), 100*time.Millisecond; got != want {
		t.Fatalf("backoff(1) = %v, want %v", got, want)
	}
	if got, want := client.backoff(2), 150*time.Millisecond; got != want {
		t.Fatalf("backoff(2) = %v, want %v", got, want)
	}
	if got, want := client.backoff(10), 150*time.Millisecond; got != want {
		t.Fatalf("backoff(10) = %v, want %v", got, want)
	}
}

func genesisServer(t *testing.T, hash string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if request := decodeRequest(t, r); request.Method != "getGenesisHash" {
			t.Errorf("method = %q", request.Method)
		}
		writeEnvelope(t, w, hash)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestCheckNetworkAcceptsTheNetworkItReads(t *testing.T) {
	cases := map[string]string{
		NetworkMainnet: "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d",
		NetworkDevnet:  "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG",
	}
	for network, genesis := range cases {
		client := newTestClient(t, genesisServer(t, genesis).URL)
		if err := client.CheckNetwork(context.Background(), network); err != nil {
			t.Fatalf("%s: %v", network, err)
		}
	}
}

func TestCheckNetworkRefusesAnotherNetwork(t *testing.T) {
	mainnet := "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d"
	devnet := "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG"
	cases := []struct {
		name, claimed, genesis string
	}{
		{"mainnet url set as devnet", NetworkDevnet, mainnet},
		{"devnet url set as mainnet", NetworkMainnet, devnet},
		{"another cluster", NetworkDevnet, "4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY"},
		{"empty answer", NetworkMainnet, ""},
		{"unknown network", "testnet", devnet},
		{"unknown network and an empty answer", "testnet", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newTestClient(t, genesisServer(t, tc.genesis).URL)
			err := client.CheckNetwork(context.Background(), tc.claimed)
			if !errors.Is(err, ErrWrongNetwork) {
				t.Fatalf("error = %v, want ErrWrongNetwork", err)
			}
		})
	}
}

func TestCheckNetworkReportsAnUnreachableNode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadRequest)
	}))
	defer server.Close()
	err := newTestClient(t, server.URL).CheckNetwork(context.Background(), NetworkMainnet)
	if err == nil || errors.Is(err, ErrWrongNetwork) {
		t.Fatalf("error = %v, want a failure that is not a wrong network", err)
	}
}
