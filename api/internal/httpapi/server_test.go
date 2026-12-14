package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

const (
	testOwner     = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"
	testRecipient = "HN7cABqLq46Es1jh92dQQisAq662SmxELLLsHHe4YWrH"
	// testSignature is a real 64-byte base58 signature used for cursors.
	testSignature = "5VERv8NMvzbJMEkV8xnrLkEaWRtSz9CosKDYjCJjBRnbJLgp8uirBgmQpjKhoR4tjF3ZpRzrFmBV6UjKdiSZkQUW"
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
	options  solana.QueryOptions
}

func (f *fakeReader) Query(ctx context.Context, address solana.Address, opts solana.QueryOptions) (solana.QueryResult, error) {
	f.mu.Lock()
	f.calls++
	f.address = address
	f.options = opts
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

func (f *fakeReader) snapshot() (calls int, address solana.Address, options solana.QueryOptions, observed error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.address, f.options, f.observed
}

func newTestServer(t *testing.T, reader Reader, customize ...func(*Config)) http.Handler {
	t.Helper()
	config := Config{
		Reader:             reader,
		Engine:             events.NewEngine(),
		Logger:             slog.New(slog.NewTextHandler(io.Discard, nil)),
		RateLimitPerMinute: 0,
		Prices:             keylessPrices(t),
		// Development, tests and the demo run on devnet.
		Network: solana.NetworkDevnet,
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

type discardStore struct{}

func (discardStore) Put(context.Context, string, []byte) error { return nil }

// keylessPrices is the real price service without a key: it never leaves the
// process and answers source_unavailable.
func keylessPrices(t *testing.T) Pricer {
	t.Helper()
	service, err := prices.New(prices.Config{Store: discardStore{}, Network: solana.NetworkDevnet})
	if err != nil {
		t.Fatalf("new price service: %v", err)
	}
	return service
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
			RawSHA256: "hash-payment",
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

type assetPayload struct {
	Kind     string  `json:"kind"`
	Mint     *string `json:"mint"`
	Symbol   *string `json:"symbol"`
	Decimals int     `json:"decimals"`
}

type pricePayload struct {
	ProofLevel string  `json:"proof_level"`
	PointUSD   *string `json:"point_usd"`
	Reason     *string `json:"reason"`
}

type eventPayload struct {
	ID        string       `json:"id"`
	Direction string       `json:"direction"`
	Asset     assetPayload `json:"asset"`
	Amount    string       `json:"amount"`
	InTotals  bool         `json:"in_totals"`
	// ExcludedReason is a pointer so a missing key and null differ only in
	// the raw body, which TestWalletEventsPayment checks.
	ExcludedReason *string      `json:"excluded_reason"`
	Price          pricePayload `json:"price"`
}

type feePayload struct {
	PaidByOwner bool         `json:"paid_by_owner"`
	Amount      string       `json:"amount"`
	Price       pricePayload `json:"price"`
}

type transactionPayload struct {
	Signature string         `json:"signature"`
	Slot      uint64         `json:"slot"`
	BlockTime *time.Time     `json:"block_time"`
	Succeeded bool           `json:"succeeded"`
	Kind      string         `json:"kind"`
	Events    []eventPayload `json:"events"`
	Fee       *feePayload    `json:"fee"`
	RawHash   string         `json:"raw_hash"`
}

type pagePayload struct {
	From                 *time.Time `json:"from"`
	To                   *time.Time `json:"to"`
	HistoryComplete      bool       `json:"history_complete"`
	UnavailableCount     int        `json:"unavailable_count"`
	FailedDecodeCount    int        `json:"failed_decode_count"`
	SkippedTokenAccounts int        `json:"skipped_token_accounts"`
}

type responsePayload struct {
	Address      string               `json:"address"`
	Network      string               `json:"network"`
	Transactions []transactionPayload `json:"transactions"`
	Page         pagePayload          `json:"page"`
	NextCursor   *string              `json:"next_cursor"`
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
	for _, path := range []string{"/healthz", "/v1/health"} {
		t.Run(path, func(t *testing.T) {
			recorder := get(t, handler, path)

			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			if got, want := recorder.Body.String(), `{"status":"ok","network":"devnet"}`+"\n"; got != want {
				t.Fatalf("body = %q, want %q", got, want)
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Fatalf("content type = %q", got)
			}
		})
	}
}

func TestHealthRejectsOtherMethods(t *testing.T) {
	handler := newTestServer(t, &fakeReader{})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/healthz", nil))

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
	if got := recorder.Header().Get("Allow"); got != "GET, HEAD" {
		t.Fatalf("allow = %q, want %q", got, "GET, HEAD")
	}
	if code, _ := decodeError(t, recorder); code != codeMethodNotAllowed {
		t.Fatalf("code = %q", code)
	}
}

func TestWalletEventsPayment(t *testing.T) {
	reader := &fakeReader{result: paymentQuery(t, testOwner)}
	handler := newTestServer(t, reader)
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	payload := decodeResponse(t, recorder)
	if payload.Address != testOwner {
		t.Fatalf("address = %q, want %q", payload.Address, testOwner)
	}
	if payload.Network != "devnet" {
		t.Fatalf("network = %q", payload.Network)
	}
	if len(payload.Transactions) != 1 {
		t.Fatalf("transactions = %+v, want 1", payload.Transactions)
	}
	tx := payload.Transactions[0]
	if tx.Signature != "sig-payment" || tx.Kind != events.KindPayment || !tx.Succeeded {
		t.Fatalf("transaction = %+v", tx)
	}
	if tx.RawHash != "hash-payment" {
		t.Fatalf("raw hash = %q", tx.RawHash)
	}
	if tx.BlockTime == nil || !tx.BlockTime.Equal(time.Unix(1765300000, 0).UTC()) {
		t.Fatalf("block time = %v", tx.BlockTime)
	}
	if len(tx.Events) != 1 {
		t.Fatalf("events = %+v", tx.Events)
	}
	event := tx.Events[0]
	if event.ID != "sig-payment:0" || event.Direction != events.DirectionOut {
		t.Fatalf("event = %+v", event)
	}
	if event.Amount != "0.100000000" || !event.InTotals || event.ExcludedReason != nil {
		t.Fatalf("event = %+v", event)
	}
	if !strings.Contains(recorder.Body.String(), `"excluded_reason":null`) {
		t.Fatalf("body has no null excluded_reason: %s", recorder.Body.String())
	}
	if event.Asset.Kind != events.KindNative || event.Asset.Symbol == nil || *event.Asset.Symbol != "SOL" {
		t.Fatalf("asset = %+v", event.Asset)
	}
	if event.Asset.Mint != nil {
		t.Fatalf("native mint = %v, want null", event.Asset.Mint)
	}
	if tx.Fee == nil || tx.Fee.Amount != "0.000005000" || !tx.Fee.PaidByOwner {
		t.Fatalf("fee = %+v", tx.Fee)
	}
	if !payload.Page.HistoryComplete {
		t.Fatal("the reader reported no older transaction, so the history is complete")
	}
	if payload.Page.From == nil || payload.Page.To == nil {
		t.Fatalf("page = %+v", payload.Page)
	}
	if payload.NextCursor != nil {
		t.Fatalf("next_cursor = %v, want null", *payload.NextCursor)
	}

	_, address, options, _ := reader.snapshot()
	if address.String() != testOwner {
		t.Fatalf("reader address = %q", address.String())
	}
	if options.Limit != defaultPageLimit || options.Cursor != nil {
		t.Fatalf("reader options = %+v", options)
	}
}

func TestEmptyPage(t *testing.T) {
	handler := newTestServer(t, &fakeReader{result: emptyQuery(t, testOwner)})
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(raw["transactions"])); got != "[]" {
		t.Fatalf("transactions = %s, want []", got)
	}
	if got := strings.TrimSpace(string(raw["next_cursor"])); got != "null" {
		t.Fatalf("next_cursor = %s, want null", got)
	}
	payload := decodeResponse(t, recorder)
	if !payload.Page.HistoryComplete || payload.Page.From != nil || payload.Page.To != nil {
		t.Fatalf("page = %+v", payload.Page)
	}
}

func TestPageReportsUnreadableTransactions(t *testing.T) {
	result := paymentQuery(t, testOwner)
	result.Coverage.UnavailableCount = 1
	result.Coverage.FailedDecodeCount = 2
	handler := newTestServer(t, &fakeReader{result: result})
	payload := decodeResponse(t, get(t, handler, "/v1/wallets/"+testOwner+"/events"))

	if payload.Page.UnavailableCount != 1 || payload.Page.FailedDecodeCount != 2 {
		t.Fatalf("page = %+v, want the coverage counts", payload.Page)
	}
}

func TestLimitValidation(t *testing.T) {
	for _, value := range []string{"0", "21", "-1", "abc", "1.5", " "} {
		t.Run(value, func(t *testing.T) {
			reader := &fakeReader{result: emptyQuery(t, testOwner)}
			handler := newTestServer(t, reader)
			recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events?limit="+url.QueryEscape(value))

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", recorder.Code)
			}
			if code, _ := decodeError(t, recorder); code != codeInvalidLimit {
				t.Fatalf("code = %q", code)
			}
			if calls, _, _, _ := reader.snapshot(); calls != 0 {
				t.Fatalf("reader called %d times", calls)
			}
		})
	}

	reader := &fakeReader{result: emptyQuery(t, testOwner)}
	handler := newTestServer(t, reader)
	if recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events?limit=5"); recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if _, _, options, _ := reader.snapshot(); options.Limit != 5 {
		t.Fatalf("limit = %d, want 5", options.Limit)
	}
}

func TestNextCursorRoundTrip(t *testing.T) {
	blockTime := time.Unix(1765300000, 0).UTC()
	result := paymentQuery(t, testOwner)
	result.Coverage.Truncated = true
	result.Transactions[0].Signature = testSignature
	result.Transactions[0].BlockTime = &blockTime
	result.Transactions[0].Transaction.Transaction.Signatures = []string{testSignature}
	next := &solana.Cursor{
		Sources: []solana.CursorSource{
			{Address: mustAddress(t, testOwner), Before: testSignature},
			{Address: mustAddress(t, testRecipient)},
		},
		BoundarySlot:         42,
		BoundarySignatures:   []string{testSignature},
		SkippedTokenAccounts: 3,
	}
	result.Next = next

	reader := &fakeReader{result: result}
	handler := newTestServer(t, reader)
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	payload := decodeResponse(t, recorder)
	if payload.Page.HistoryComplete {
		t.Fatal("truncated page claimed a complete history")
	}
	if payload.NextCursor == nil {
		t.Fatal("missing next_cursor on a truncated page")
	}

	second := get(t, handler, "/v1/wallets/"+testOwner+"/events?cursor="+url.QueryEscape(*payload.NextCursor))
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, body %s", second.Code, second.Body.String())
	}
	_, _, options, _ := reader.snapshot()
	if !reflect.DeepEqual(options.Cursor, next) {
		t.Fatalf("cursor = %+v, want %+v", options.Cursor, next)
	}
}

func TestSkippedTokenAccountsMarkHistoryIncomplete(t *testing.T) {
	result := paymentQuery(t, testOwner)
	result.Coverage.SkippedTokenAccounts = 2
	recorder := get(t, newTestServer(t, &fakeReader{result: result}), "/v1/wallets/"+testOwner+"/events")
	payload := decodeResponse(t, recorder)
	if payload.Page.HistoryComplete {
		t.Fatal("a page that skipped token accounts claimed a complete history")
	}
	if payload.Page.SkippedTokenAccounts != 2 {
		t.Fatalf("skipped = %d, want 2", payload.Page.SkippedTokenAccounts)
	}
}

func TestCursorValidation(t *testing.T) {
	handler := newTestServer(t, &fakeReader{result: emptyQuery(t, testOwner)})
	encode := func(wire string) string { return base64.RawURLEncoding.EncodeToString([]byte(wire)) }
	source := `["` + testOwner + `","` + testSignature + `"]`

	cases := map[string]string{
		"not base64":        "not-base64!",
		"not json":          "Zm9v",
		"legacy format":     encode(testOwner + ":" + testSignature),
		"other wallet":      encode(`{"w":"` + testRecipient + `","s":[` + source + `]}`),
		"no sources":        encode(`{"w":"` + testOwner + `","s":[]}`),
		"bad source":        encode(`{"w":"` + testOwner + `","s":[["nope",""]]}`),
		"bad before":        encode(`{"w":"` + testOwner + `","s":[["` + testOwner + `","nope"]]}`),
		"duplicate source":  encode(`{"w":"` + testOwner + `","s":[` + source + `,` + source + `]}`),
		"bad boundary":      encode(`{"w":"` + testOwner + `","s":[` + source + `],"b":["nope"]}`),
		"negative skipped":  encode(`{"w":"` + testOwner + `","s":[` + source + `],"k":-1}`),
		"unknown field":     encode(`{"w":"` + testOwner + `","s":[` + source + `],"x":1}`),
		"trailing data":     encode(`{"w":"` + testOwner + `","s":[` + source + `]}{}`),
		"too many sources":  encode(`{"w":"` + testOwner + `","s":[` + tooManySources(t) + `]}`),
		"oversized":         strings.Repeat("A", maxCursorLength+1),
		"too many boundary": encode(`{"w":"` + testOwner + `","s":[` + source + `],"b":[` + repeatedSignatures(solana.MaxBoundarySignatures+1) + `]}`),
	}
	for name, cursor := range cases {
		t.Run(name, func(t *testing.T) {
			recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events?cursor="+url.QueryEscape(cursor))
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", recorder.Code)
			}
			if code, _ := decodeError(t, recorder); code != codeInvalidCursor {
				t.Fatalf("code = %q", code)
			}
		})
	}
}

func TestPriceIsAlwaysPresent(t *testing.T) {
	handler := newTestServer(t, &fakeReader{result: paymentQuery(t, testOwner)})
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	payload := decodeResponse(t, recorder)
	tx := payload.Transactions[0]
	if tx.Events[0].Price.ProofLevel != prices.ProofNone {
		t.Fatalf("price = %+v", tx.Events[0].Price)
	}
	if tx.Events[0].Price.Reason == nil || *tx.Events[0].Price.Reason != string(prices.ReasonSourceUnavailable) {
		t.Fatalf("reason = %v", tx.Events[0].Price.Reason)
	}
	if tx.Fee == nil || tx.Fee.Price.ProofLevel != prices.ProofNone {
		t.Fatalf("fee price = %+v", tx.Fee)
	}
}

func TestPriceWithoutBlockTimeSaysWhy(t *testing.T) {
	result := paymentQuery(t, testOwner)
	result.Transactions[0].BlockTime = nil
	result.Transactions[0].Transaction.BlockTime = nil
	handler := newTestServer(t, &fakeReader{result: result})
	payload := decodeResponse(t, get(t, handler, "/v1/wallets/"+testOwner+"/events"))
	if got := *payload.Transactions[0].Events[0].Price.Reason; got != string(prices.ReasonMissingBlockTime) {
		t.Fatalf("reason = %q, want %q", got, string(prices.ReasonMissingBlockTime))
	}
	if payload.Page.From != nil || payload.Page.To != nil {
		t.Fatalf("page = %+v, want null bounds", payload.Page)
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

func TestUpstreamTimeoutIsBadGateway(t *testing.T) {
	reader := &fakeReader{err: fmt.Errorf("query: %w", context.DeadlineExceeded)}
	handler := newTestServer(t, reader)
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")

	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
	}
	if code, _ := decodeError(t, recorder); code != codeUpstreamUnavailable {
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
	if code, _ := decodeError(t, recorder); code != codeInternal {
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
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadGateway)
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

func TestForwardedHeaderUsesTheLastLine(t *testing.T) {
	now := time.Unix(1765300000, 0).UTC()
	handler := newTestServer(t, &fakeReader{}, func(config *Config) {
		config.RateLimitPerMinute = 1
		config.TrustedProxyHeader = "X-Forwarded-For"
		config.Now = func() time.Time { return now }
	})

	// A proxy may add its own header line instead of appending to the client's.
	request := func(forged string) int {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "198.51.100.7:5555"
		req.Header.Add("X-Forwarded-For", forged)
		req.Header.Add("X-Forwarded-For", "203.0.113.9")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder.Code
	}

	if code := request("10.0.0.1"); code != http.StatusOK {
		t.Fatalf("first request = %d, want 200", code)
	}
	if code := request("10.0.0.2"); code != http.StatusTooManyRequests {
		t.Fatalf("a forged first line must not open a new bucket, got %d", code)
	}
}

func TestForwardedHeaderUsesTheLastValue(t *testing.T) {
	now := time.Unix(1765300000, 0).UTC()
	handler := newTestServer(t, &fakeReader{}, func(config *Config) {
		config.RateLimitPerMinute = 1
		config.TrustedProxyHeader = "X-Forwarded-For"
		config.Now = func() time.Time { return now }
	})

	request := func(forwarded string) int {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "198.51.100.7:5555"
		req.Header.Set("X-Forwarded-For", forwarded)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder.Code
	}

	// A client may forge the leftmost value; the proxy appends the real one.
	if got := request("203.0.113.1, 198.51.100.50"); got != http.StatusOK {
		t.Fatalf("first status = %d, want %d", got, http.StatusOK)
	}
	if got := request("203.0.113.2, 198.51.100.50"); got != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want %d for the same real client", got, http.StatusTooManyRequests)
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
	if _, err := New(Config{Reader: &fakeReader{}, Engine: events.NewEngine()}); err == nil {
		t.Fatal("expected error without prices")
	}
}

func TestHealthAnswersHead(t *testing.T) {
	handler := newTestServer(t, &fakeReader{})
	for _, path := range []string{"/healthz", "/v1/health"} {
		t.Run(path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodHead, path, nil))

			// Uptime monitors probe with HEAD; a 405 would read as "down".
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
		})
	}
}

func TestWalletEventsReportAccountRent(t *testing.T) {
	query := paymentQuery(t, testOwner)
	meta := query.Transactions[0].Transaction.Meta
	// The owner opens its own USDC account and receives 1 USDC into it.
	meta.PreBalances = []uint64{1000000000, 0}
	meta.PostBalances = []uint64{1000000000 - 5000 - 2039280, 2039280}
	owner := testOwner
	meta.PostTokenBalances = []solana.TokenBalance{{
		AccountIndex:  1,
		Mint:          events.USDCMint,
		Owner:         &owner,
		UiTokenAmount: solana.TokenAmount{Amount: "1000000", Decimals: 6},
	}}
	handler := newTestServer(t, &fakeReader{result: query})
	recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	tx := decodeResponse(t, recorder).Transactions[0]
	if tx.Kind != events.KindReceipt || len(tx.Events) != 2 {
		t.Fatalf("transaction = %+v", tx)
	}
	rent := tx.Events[1]
	if rent.InTotals || rent.ExcludedReason == nil || *rent.ExcludedReason != events.ExcludedAccountRent || rent.Amount != "0.002039280" {
		t.Fatalf("rent event = %+v", rent)
	}
}
