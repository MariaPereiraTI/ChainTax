package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/solana"
)

const (
	testOwner     = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"
	testRecipient = "HN7cABqLq46Es1jh92dQQisAq662SmxELLLsHHe4YWrH"
)

type fakeReader struct {
	mu         sync.Mutex
	result     solana.QueryResult
	err        error
	panicValue any
	block      bool

	entered  chan struct{}
	once     sync.Once
	observed error
	calls    int
	address  solana.Address
	limit    int
}

func (f *fakeReader) Query(ctx context.Context, address solana.Address, limit int) (solana.QueryResult, error) {
	f.mu.Lock()
	f.calls++
	f.address = address
	f.limit = limit
	f.mu.Unlock()

	if f.panicValue != nil {
		panic(f.panicValue)
	}
	if f.block {
		f.once.Do(func() { close(f.entered) })
		<-ctx.Done()
		f.mu.Lock()
		f.observed = ctx.Err()
		f.mu.Unlock()
		return solana.QueryResult{}, ctx.Err()
	}
	return f.result, f.err
}

func (f *fakeReader) snapshot() (calls int, address solana.Address, limit int, observed error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.address, f.limit, f.observed
}

func newTestServer(t *testing.T, reader Reader, customize ...func(*Config)) http.Handler {
	t.Helper()
	config := Config{
		Reader:             reader,
		Engine:             events.NewEngine(nil),
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
		RateLimitPerMinute: 0,
	}
	for _, apply := range customize {
		apply(&config)
	}
	server, err := New(config)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return server.Handler()
}

func paymentQuery(t *testing.T, owner string) solana.QueryResult {
	t.Helper()
	blockTime := time.Unix(1765300000, 0).UTC()
	return solana.QueryResult{
		Address: mustAddress(t, owner),
		Transactions: []solana.TransactionRecord{{
			Signature: "sig-payment",
			Slot:      42,
			BlockTime: &blockTime,
			Transaction: &solana.TransactionResult{
				Slot:      42,
				BlockTime: int64Pointer(1765300000),
				Transaction: solana.Transaction{
					Signatures: []string{"sig-payment"},
					Message: solana.Message{AccountKeys: []solana.AccountKey{
						{Pubkey: owner, Signer: true, Writable: true},
						{Pubkey: testRecipient, Writable: true},
					}},
				},
				Meta: &solana.Meta{
					Err:          json.RawMessage("null"),
					Fee:          5000,
					PreBalances:  []uint64{1000000000, 2039280},
					PostBalances: []uint64{899995000, 2039280},
				},
			},
		}},
		Coverage: solana.Coverage{
			OldestBlockTime: &blockTime,
			NewestBlockTime: &blockTime,
			FetchedCount:    1,
		},
	}
}

func emptyQuery(t *testing.T, owner string) solana.QueryResult {
	t.Helper()
	return solana.QueryResult{Address: mustAddress(t, owner)}
}

func mustAddress(t *testing.T, value string) solana.Address {
	t.Helper()
	address, err := solana.ParseAddress(value)
	if err != nil {
		t.Fatalf("parse address: %v", err)
	}
	return address
}

func int64Pointer(value int64) *int64 { return &value }

func get(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

type eventPayload struct {
	ID        string       `json:"id"`
	Signature string       `json:"signature"`
	BlockTime *time.Time   `json:"block_time"`
	Type      string       `json:"type"`
	Asset     assetPayload `json:"asset"`
	Amount    string       `json:"amount"`
}

type assetPayload struct {
	Kind     string `json:"kind"`
	Mint     string `json:"mint"`
	Symbol   string `json:"symbol"`
	Decimals int    `json:"decimals"`
}

type unclassifiedPayload struct {
	Signature string `json:"signature"`
	Reason    string `json:"reason"`
}

type responsePayload struct {
	Wallet       string                `json:"wallet"`
	Coverage     solana.Coverage       `json:"coverage"`
	Events       []eventPayload        `json:"events"`
	Unclassified []unclassifiedPayload `json:"unclassified"`
	Quarantined  []eventPayload        `json:"quarantined"`
}

func decodeResponse(t *testing.T, recorder *httptest.ResponseRecorder) responsePayload {
	t.Helper()
	var payload responsePayload
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v (%s)", err, recorder.Body.String())
	}
	return payload
}

func decodeError(t *testing.T, recorder *httptest.ResponseRecorder) (code, message string) {
	t.Helper()
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode error: %v (%s)", err, recorder.Body.String())
	}
	return envelope.Error.Code, envelope.Error.Message
}

func TestHealth(t *testing.T) {
	handler := newTestServer(t, &fakeReader{})
	recorder := get(t, handler, "/healthz")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if got, want := recorder.Body.String(), `{"status":"ok"}`+"\n"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
}

func TestHealthRejectsOtherMethods(t *testing.T) {
	handler := newTestServer(t, &fakeReader{})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/healthz", nil))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
	if got := recorder.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("allow = %q, want %q", got, http.MethodGet)
	}
	if code, _ := decodeError(t, recorder); code != codeMethodNotAllowed {
		t.Fatalf("code = %q", code)
	}
}

func TestWalletEvents(t *testing.T) {
	reader := &fakeReader{result: paymentQuery(t, testOwner)}
	handler := newTestServer(t, reader)
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	payload := decodeResponse(t, recorder)
	if payload.Wallet != testOwner {
		t.Fatalf("wallet = %q, want %q", payload.Wallet, testOwner)
	}
	if payload.Coverage.FetchedCount != 1 {
		t.Fatalf("fetched_count = %d, want 1", payload.Coverage.FetchedCount)
	}
	if len(payload.Events) != 2 {
		t.Fatalf("events = %+v, want 2", payload.Events)
	}

	byType := make(map[string]eventPayload, len(payload.Events))
	for _, event := range payload.Events {
		byType[event.Type] = event
		if len(event.ID) != 64 {
			t.Fatalf("event id = %q", event.ID)
		}
		if event.Signature != "sig-payment" {
			t.Fatalf("signature = %q", event.Signature)
		}
	}
	payment, ok := byType[events.TypePaymentOut]
	if !ok {
		t.Fatalf("missing payment_out in %+v", payload.Events)
	}
	if payment.Amount != "0.100000000" || payment.Asset.Kind != events.KindNative || payment.Asset.Symbol != "SOL" {
		t.Fatalf("payment_out = %+v", payment)
	}
	fee, ok := byType[events.TypeFee]
	if !ok {
		t.Fatalf("missing fee in %+v", payload.Events)
	}
	if fee.Amount != "0.000005000" {
		t.Fatalf("fee = %+v", fee)
	}

	_, address, limit, _ := reader.snapshot()
	if address.String() != testOwner {
		t.Fatalf("reader address = %q", address.String())
	}
	if limit != solana.MaxTransactionsPerQuery {
		t.Fatalf("reader limit = %d", limit)
	}
}

func TestWalletEventsEmptyCollectionsAreArrays(t *testing.T) {
	handler := newTestServer(t, &fakeReader{result: emptyQuery(t, testOwner)})
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"events", "unclassified", "quarantined"} {
		if got := strings.TrimSpace(string(raw[key])); got != "[]" {
			t.Fatalf("%s = %s, want []", key, got)
		}
	}
}

func TestInvalidAddress(t *testing.T) {
	reader := &fakeReader{}
	handler := newTestServer(t, reader)
	recorder := get(t, handler, "/v1/wallets/not-a-key/events")

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
	if code, _ := decodeError(t, recorder); code != codeInvalidAddress {
		t.Fatalf("code = %q", code)
	}
	if calls, _, _, _ := reader.snapshot(); calls != 0 {
		t.Fatalf("reader called %d times", calls)
	}
}

func TestNotFound(t *testing.T) {
	handler := newTestServer(t, &fakeReader{})
	recorder := get(t, handler, "/v1/unknown")

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if code, _ := decodeError(t, recorder); code != codeNotFound {
		t.Fatalf("code = %q", code)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	handler := newTestServer(t, &fakeReader{})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder,
		httptest.NewRequest(http.MethodPost, "/v1/wallets/"+testOwner+"/events", strings.NewReader("{}")))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
	if code, _ := decodeError(t, recorder); code != codeMethodNotAllowed {
		t.Fatalf("code = %q", code)
	}
}

func TestUpstreamUnavailable(t *testing.T) {
	reader := &fakeReader{err: errors.New("rpc exploded")}
	handler := newTestServer(t, reader)
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
	if code, _ := decodeError(t, recorder); code != codeUpstreamUnavailable {
		t.Fatalf("code = %q", code)
	}
	if strings.Contains(recorder.Body.String(), "rpc exploded") {
		t.Fatalf("internal error leaked: %s", recorder.Body.String())
	}
}

func TestUpstreamTimeout(t *testing.T) {
	reader := &fakeReader{err: fmt.Errorf("query: %w", context.DeadlineExceeded)}
	handler := newTestServer(t, reader)
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusGatewayTimeout)
	}
	if code, _ := decodeError(t, recorder); code != codeUpstreamTimeout {
		t.Fatalf("code = %q", code)
	}
}

func TestPanicBecomesInternalError(t *testing.T) {
	var logs bytes.Buffer
	reader := &fakeReader{panicValue: "boom"}
	handler := newTestServer(t, reader, func(config *Config) {
		config.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	})
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if code, _ := decodeError(t, recorder); code != codeInternalError {
		t.Fatalf("code = %q", code)
	}
	if !strings.Contains(logs.String(), "panic recovered") {
		t.Fatalf("panic not logged: %s", logs.String())
	}
	if strings.Contains(logs.String(), testOwner) {
		t.Fatalf("log leaked full address: %s", logs.String())
	}
}

func TestRequestCancellationReachesReader(t *testing.T) {
	reader := &fakeReader{block: true, entered: make(chan struct{})}
	handler := newTestServer(t, reader)

	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequest(http.MethodGet, "/v1/wallets/"+testOwner+"/events", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(recorder, request)
		close(done)
	}()

	select {
	case <-reader.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("reader was never called")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not return after cancellation")
	}

	_, _, _, observed := reader.snapshot()
	if !errors.Is(observed, context.Canceled) {
		t.Fatalf("reader observed %v, want context canceled", observed)
	}
	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusGatewayTimeout)
	}
}

func TestRateLimitPerIP(t *testing.T) {
	now := time.Unix(1765300000, 0).UTC()
	handler := newTestServer(t, &fakeReader{}, func(config *Config) {
		config.RateLimitPerMinute = 1
		config.Now = func() time.Time { return now }
	})

	first := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	first.RemoteAddr = "198.51.100.7:5555"
	firstRecorder := httptest.NewRecorder()
	handler.ServeHTTP(firstRecorder, first)
	if firstRecorder.Code != http.StatusOK {
		t.Fatalf("first status = %d", firstRecorder.Code)
	}

	second := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	second.RemoteAddr = "198.51.100.7:5555"
	secondRecorder := httptest.NewRecorder()
	handler.ServeHTTP(secondRecorder, second)
	if secondRecorder.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want %d", secondRecorder.Code, http.StatusTooManyRequests)
	}
	if got := secondRecorder.Header().Get("Retry-After"); got != "60" {
		t.Fatalf("retry-after = %q, want 60", got)
	}
	if code, _ := decodeError(t, secondRecorder); code != codeRateLimited {
		t.Fatalf("code = %q", code)
	}

	other := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	other.RemoteAddr = "198.51.100.8:5555"
	otherRecorder := httptest.NewRecorder()
	handler.ServeHTTP(otherRecorder, other)
	if otherRecorder.Code != http.StatusOK {
		t.Fatalf("other ip status = %d", otherRecorder.Code)
	}
}

func TestForwardedHeaderOnlyWhenTrusted(t *testing.T) {
	now := time.Unix(1765300000, 0).UTC()
	trusted := newTestServer(t, &fakeReader{}, func(config *Config) {
		config.RateLimitPerMinute = 1
		config.TrustedProxyHeader = "X-Forwarded-For"
		config.Now = func() time.Time { return now }
	})

	request := func(forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "198.51.100.7:5555"
		req.Header.Set("X-Forwarded-For", forwarded)
		recorder := httptest.NewRecorder()
		trusted.ServeHTTP(recorder, req)
		return recorder
	}
	if got := request("203.0.113.1").Code; got != http.StatusOK {
		t.Fatalf("client one status = %d", got)
	}
	if got := request("203.0.113.2").Code; got != http.StatusOK {
		t.Fatalf("client two status = %d", got)
	}
	if got := request("203.0.113.1").Code; got != http.StatusTooManyRequests {
		t.Fatalf("client one repeat status = %d, want %d", got, http.StatusTooManyRequests)
	}

	untrusted := newTestServer(t, &fakeReader{}, func(config *Config) {
		config.RateLimitPerMinute = 1
		config.Now = func() time.Time { return now }
	})
	request = func(forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "198.51.100.7:5555"
		req.Header.Set("X-Forwarded-For", forwarded)
		recorder := httptest.NewRecorder()
		untrusted.ServeHTTP(recorder, req)
		return recorder
	}
	if got := request("203.0.113.1").Code; got != http.StatusOK {
		t.Fatalf("untrusted first status = %d", got)
	}
	if got := request("203.0.113.2").Code; got != http.StatusTooManyRequests {
		t.Fatalf("untrusted second status = %d, want %d", got, http.StatusTooManyRequests)
	}
}

func TestRequestIDHeader(t *testing.T) {
	handler := newTestServer(t, &fakeReader{})
	recorder := get(t, handler, "/healthz")

	id := recorder.Header().Get(requestIDHeader)
	if len(id) != requestIDBytes*2 {
		t.Fatalf("request id = %q, want %d hex chars", id, requestIDBytes*2)
	}
	if strings.Trim(id, "0123456789abcdef") != "" {
		t.Fatalf("request id = %q, want lowercase hex", id)
	}
}

func TestLogsUseRoutePatternAndAbbreviatedAddress(t *testing.T) {
	var logs bytes.Buffer
	handler := newTestServer(t, &fakeReader{result: paymentQuery(t, testOwner)}, func(config *Config) {
		config.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	})
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}

	output := logs.String()
	if strings.Contains(output, testOwner) {
		t.Fatalf("log leaked the full address: %s", output)
	}
	if !strings.Contains(output, "route=/v1/wallets/{address}/events") {
		t.Fatalf("log missing route pattern: %s", output)
	}
	if !strings.Contains(output, "wallet=") {
		t.Fatalf("log missing abbreviated wallet: %s", output)
	}
	if !strings.Contains(output, "request_id=") {
		t.Fatalf("log missing request id: %s", output)
	}
}

func TestLogsNeverIncludeTheQueryErrorDetails(t *testing.T) {
	var logs bytes.Buffer
	reader := &fakeReader{err: &urlLikeError{}}
	handler := newTestServer(t, reader, func(config *Config) {
		config.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	})
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "rpc.invalid") {
		t.Fatalf("response leaked the endpoint: %s", recorder.Body.String())
	}
	if strings.Contains(logs.String(), testOwner) {
		t.Fatalf("log leaked the full address: %s", logs.String())
	}
}

// urlLikeError stands in for a sanitized transport error: it carries no URL.
type urlLikeError struct{}

func (*urlLikeError) Error() string { return "solana RPC network error" }

func TestNewRejectsMissingDependencies(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("expected error without reader")
	}
	if _, err := New(Config{Reader: &fakeReader{}}); err == nil {
		t.Fatal("expected error without engine")
	}
}
