package solana

import (
	"bytes"
	"chaintax/api/internal/secret"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestReader(t *testing.T, handler http.HandlerFunc) *Reader {
	t.Helper()
	return newTestReaderConfig(t, handler, 5*time.Second, DefaultWorkers)
}

// newTestReaderConfig serves a wallet without token accounts, so handler only
// sees the wallet's own signatures and transactions.
func newTestReaderConfig(t *testing.T, handler http.HandlerFunc, timeout time.Duration, workers int) *Reader {
	t.Helper()
	return newRawTestReader(t, withoutTokenAccounts(t, handler), timeout, workers)
}

func withoutTokenAccounts(t *testing.T, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
			return
		}
		var request recordedRequest
		if err := json.Unmarshal(body, &request); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if request.Method == "getTokenAccountsByOwner" {
			writeRawResult(t, w, `{"context":{"slot":1},"value":[]}`)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		handler(w, r)
	}
}

func newRawTestReader(t *testing.T, handler http.HandlerFunc, timeout time.Duration, workers int) *Reader {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewReader(ReaderConfig{
		Client:       newTestClient(t, server.URL),
		Store:        store,
		Workers:      workers,
		QueryTimeout: timeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	return reader
}

func writeRawResult(t *testing.T, w http.ResponseWriter, result string) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if _, err := io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":`+result+`}`); err != nil {
		t.Errorf("write result: %v", err)
	}
}

func decodeParams[T any](t *testing.T, request recordedRequest, index int) T {
	t.Helper()
	var value T
	if index >= len(request.Params) {
		t.Errorf("missing param %d", index)
		return value
	}
	if err := json.Unmarshal(request.Params[index], &value); err != nil {
		t.Errorf("decode param %d: %v", index, err)
	}
	return value
}

func txResult(slot uint64, blockTime string) string {
	return fmt.Sprintf(
		`{"slot":%d,"blockTime":%s,"transaction":{"signatures":["sig"],"message":{"accountKeys":[],"instructions":[]}},"meta":{"err":null,"fee":5000,"preBalances":[],"postBalances":[],"preTokenBalances":[],"postTokenBalances":[]},"version":"legacy"}`,
		slot, blockTime,
	)
}

func signatureList(t *testing.T, infos []SignatureInfo) string {
	t.Helper()
	encoded, err := json.Marshal(infos)
	if err != nil {
		t.Errorf("marshal signatures: %v", err)
		return "[]"
	}
	return string(encoded)
}

func testAddress(t *testing.T) Address {
	t.Helper()
	address, err := ParseAddress("11111111111111111111111111111111")
	if err != nil {
		t.Fatal(err)
	}
	return address
}

func TestListSignaturesPagination(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		if request.Method != "getSignaturesForAddress" {
			t.Errorf("method = %q", request.Method)
		}
		if got := decodeParams[string](t, request, 0); got != "11111111111111111111111111111111" {
			t.Errorf("address = %q", got)
		}
		params := decodeParams[signaturesParams](t, request, 1)
		if params.Limit != 2 || params.Before != "cursor" || params.Commitment != CommitmentConfirmed {
			t.Errorf("params = %+v", params)
		}
		blockTime := int64(100)
		writeRawResult(t, w, signatureList(t, []SignatureInfo{{
			Signature: "sig1",
			Slot:      9,
			BlockTime: &blockTime,
		}}))
	})

	infos, err := reader.ListSignatures(context.Background(), testAddress(t), ListOptions{Before: "cursor", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 || infos[0].Signature != "sig1" || infos[0].Slot != 9 {
		t.Fatalf("infos = %+v", infos)
	}
	if infos[0].BlockTime == nil || *infos[0].BlockTime != 100 {
		t.Fatalf("block time = %v", infos[0].BlockTime)
	}
}

func TestListSignaturesDecodeFailure(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		writeRawResult(t, w, `{"not":"a list"}`)
	})
	if _, err := reader.ListSignatures(context.Background(), testAddress(t), ListOptions{}); !errors.Is(err, ErrDecode) {
		t.Fatalf("error = %v, want ErrDecode", err)
	}
}

func TestFetchTransactionStoresRawAndParses(t *testing.T) {
	raw := txResult(11, "1000")
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		if request.Method != "getTransaction" {
			t.Errorf("method = %q", request.Method)
		}
		if got := decodeParams[string](t, request, 0); got != "sig1" {
			t.Errorf("signature = %q", got)
		}
		config := decodeParams[getTransactionParams](t, request, 1)
		if config.Encoding != "jsonParsed" || config.Commitment != CommitmentConfirmed || config.MaxSupportedTransactionVersion != maxSupportedTransactionVersion {
			t.Errorf("config = %+v", config)
		}
		writeRawResult(t, w, raw)
	})

	record, err := reader.FetchTransaction(context.Background(), "sig1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Unavailable || record.Transaction == nil {
		t.Fatalf("record = %+v", record)
	}
	if record.Slot != 11 || record.BlockTime == nil || !record.BlockTime.Equal(time.Unix(1000, 0).UTC()) {
		t.Fatalf("slot/block time = %d/%v", record.Slot, record.BlockTime)
	}
	if want := SHA256Hex([]byte(raw)); record.RawSHA256 != want {
		t.Fatalf("hash = %s, want %s", record.RawSHA256, want)
	}
	stored, err := reader.store.Get(context.Background(), record.RawSHA256)
	if err != nil {
		t.Fatal(err)
	}
	if string(stored) != raw {
		t.Fatalf("stored bytes = %s, want %s", stored, raw)
	}
}

func TestFetchTransactionUnavailable(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		writeRawResult(t, w, "null")
	})
	record, err := reader.FetchTransaction(context.Background(), "sig1")
	if err != nil {
		t.Fatal(err)
	}
	if !record.Unavailable || record.Transaction != nil {
		t.Fatalf("record = %+v", record)
	}
	if want := SHA256Hex([]byte("null")); record.RawSHA256 != want {
		t.Fatalf("hash = %s, want %s", record.RawSHA256, want)
	}
}

func TestFetchTransactionDecodeFailureKeepsRaw(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		writeRawResult(t, w, `{"slot":"bad"}`)
	})
	record, err := reader.FetchTransaction(context.Background(), "sig1")
	if !errors.Is(err, ErrDecode) {
		t.Fatalf("error = %v, want ErrDecode", err)
	}
	if record.RawSHA256 == "" {
		t.Fatal("raw hash should be set before decoding")
	}
	if _, getErr := reader.store.Get(context.Background(), record.RawSHA256); getErr != nil {
		t.Fatalf("raw bytes not stored: %v", getErr)
	}
}

func TestQueryCoverageOrderingAndNullBlockTime(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		switch request.Method {
		case "getSignaturesForAddress":
			blockTime1, blockTime2, blockTime3, blockTime5 := int64(100), int64(400), int64(300), int64(50)
			writeRawResult(t, w, signatureList(t, []SignatureInfo{
				{Signature: "sig1", Slot: 5, BlockTime: &blockTime1},
				{Signature: "sig2", Slot: 4},
				{Signature: "sig3", Slot: 3, BlockTime: &blockTime3},
				{Signature: "sig4", Slot: 2, BlockTime: &blockTime2},
				{Signature: "sig5", Slot: 1, BlockTime: &blockTime5},
			}))
		case "getTransaction":
			switch decodeParams[string](t, request, 0) {
			case "sig1":
				writeRawResult(t, w, txResult(5, "100"))
			case "sig2":
				writeRawResult(t, w, txResult(4, "null"))
			case "sig3":
				writeRawResult(t, w, "null")
			case "sig4":
				writeRawResult(t, w, `{"slot":"bad"}`)
			case "sig5":
				writeRawResult(t, w, txResult(1, "50"))
			default:
				http.Error(w, "unexpected signature", http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected method %q", request.Method)
		}
	})

	result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if result.Coverage.Truncated {
		t.Fatal("query should not be truncated")
	}
	if got, want := result.Coverage.FetchedCount, 3; got != want {
		t.Fatalf("fetched = %d, want %d", got, want)
	}
	if got, want := result.Coverage.UnavailableCount, 1; got != want {
		t.Fatalf("unavailable = %d, want %d", got, want)
	}
	if got, want := result.Coverage.FailedDecodeCount, 1; got != want {
		t.Fatalf("failed decode = %d, want %d", got, want)
	}
	if result.Coverage.OldestBlockTime == nil || result.Coverage.OldestBlockTime.Unix() != 50 {
		t.Fatalf("oldest = %v, want 50", result.Coverage.OldestBlockTime)
	}
	if result.Coverage.NewestBlockTime == nil || result.Coverage.NewestBlockTime.Unix() != 100 {
		t.Fatalf("newest = %v, want 100", result.Coverage.NewestBlockTime)
	}

	wantOrder := []string{"sig1", "sig2", "sig3", "sig4", "sig5"}
	for i, record := range result.Transactions {
		if record.Signature != wantOrder[i] {
			t.Fatalf("order[%d] = %s, want %s", i, record.Signature, wantOrder[i])
		}
	}
	if result.Transactions[1].BlockTime != nil {
		t.Fatalf("null blockTime was invented: %v", result.Transactions[1].BlockTime)
	}
	if !result.Transactions[2].Unavailable {
		t.Fatal("null result should be unavailable")
	}
	for _, record := range result.Transactions {
		if record.RawSHA256 == "" {
			t.Fatalf("%s: missing raw hash", record.Signature)
		}
		if _, err := reader.store.Get(context.Background(), record.RawSHA256); err != nil {
			t.Fatalf("%s: raw bytes not stored: %v", record.Signature, err)
		}
	}
}

func TestQueryTruncates(t *testing.T) {
	var transactionCalls atomic.Int32
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		switch request.Method {
		case "getSignaturesForAddress":
			params := decodeParams[signaturesParams](t, request, 1)
			if params.Limit != 3 {
				t.Errorf("limit = %d, want 3", params.Limit)
			}
			blockTime := int64(100)
			writeRawResult(t, w, signatureList(t, []SignatureInfo{
				{Signature: "sig1", Slot: 3, BlockTime: &blockTime},
				{Signature: "sig2", Slot: 2, BlockTime: &blockTime},
				{Signature: "sig3", Slot: 1, BlockTime: &blockTime},
			}))
		case "getTransaction":
			transactionCalls.Add(1)
			writeRawResult(t, w, txResult(1, "100"))
		}
	})

	result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Coverage.Truncated {
		t.Fatal("query should be truncated")
	}
	if len(result.Transactions) != 2 {
		t.Fatalf("transactions = %d, want 2", len(result.Transactions))
	}
	if got := transactionCalls.Load(); got != 2 {
		t.Fatalf("transaction calls = %d, want 2", got)
	}
}

func TestQueryDeduplicatesSignatures(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		switch request.Method {
		case "getSignaturesForAddress":
			blockTime := int64(100)
			writeRawResult(t, w, signatureList(t, []SignatureInfo{
				{Signature: "sigA", Slot: 4, BlockTime: &blockTime},
				{Signature: "sigB", Slot: 3, BlockTime: &blockTime},
				{Signature: "sigA", Slot: 4, BlockTime: &blockTime},
				{Signature: "sigC", Slot: 2, BlockTime: &blockTime},
			}))
		case "getTransaction":
			signature := decodeParams[string](t, request, 0)
			mu.Lock()
			calls[signature]++
			mu.Unlock()
			writeRawResult(t, w, txResult(1, "100"))
		}
	})

	result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Transactions) != 3 {
		t.Fatalf("transactions = %d, want 3", len(result.Transactions))
	}
	mu.Lock()
	defer mu.Unlock()
	if calls["sigA"] != 1 {
		t.Fatalf("sigA fetched %d times, want 1", calls["sigA"])
	}
}

func TestQueryEmpty(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		writeRawResult(t, w, "[]")
	})
	result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Transactions) != 0 {
		t.Fatalf("transactions = %d, want 0", len(result.Transactions))
	}
	if result.Coverage.Truncated || result.Coverage.FetchedCount != 0 {
		t.Fatalf("coverage = %+v", result.Coverage)
	}
}

func TestQueryClampsLimit(t *testing.T) {
	var requested atomic.Int32
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		if request.Method == "getSignaturesForAddress" {
			requested.Store(int32(decodeParams[signaturesParams](t, request, 1).Limit))
		}
		writeRawResult(t, w, "[]")
	})
	if _, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 1000}); err != nil {
		t.Fatal(err)
	}
	if got := int(requested.Load()); got != MaxTransactionsPerQuery+1 {
		t.Fatalf("requested limit = %d, want %d", got, MaxTransactionsPerQuery+1)
	}
}

func TestQueryHonorsCancellation(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		writeRawResult(t, w, "[]")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := reader.Query(ctx, testAddress(t), QueryOptions{Limit: 1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestQueryDoesNotLeakURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	serverURL := server.URL
	server.Close()

	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewReader(ReaderConfig{
		Client: newTestClient(t, serverURL),
		Store:  store,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 1})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), serverURL) {
		t.Fatalf("error leaks URL: %v", err)
	}
}

func TestQueryStartsBeforeCursor(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		if request.Method == "getSignaturesForAddress" {
			params := decodeParams[signaturesParams](t, request, 1)
			if params.Before != "cursor" {
				t.Errorf("before = %q, want cursor", params.Before)
			}
		}
		writeRawResult(t, w, "[]")
	})
	cursor := &Cursor{Sources: []CursorSource{{Address: testAddress(t), Before: "cursor"}}}
	result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 20, Cursor: cursor})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Transactions) != 0 || result.Coverage.Truncated {
		t.Fatalf("result = %+v", result)
	}
}

func TestQueryKeepsRPCOrder(t *testing.T) {
	reader := newTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		switch request.Method {
		case "getSignaturesForAddress":
			blockTime := int64(100)
			writeRawResult(t, w, signatureList(t, []SignatureInfo{
				{Signature: "sigB", Slot: 7, BlockTime: &blockTime},
				{Signature: "sigA", Slot: 7, BlockTime: &blockTime},
				{Signature: "sigC", Slot: 7, BlockTime: &blockTime},
			}))
		case "getTransaction":
			writeRawResult(t, w, txResult(7, "100"))
		default:
			t.Errorf("unexpected method %q", request.Method)
		}
	})

	result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"sigB", "sigA", "sigC"}
	if len(result.Transactions) != len(want) {
		t.Fatalf("transactions = %d, want %d", len(result.Transactions), len(want))
	}
	for i, signature := range want {
		if result.Transactions[i].Signature != signature {
			t.Fatalf("order[%d] = %s, want %s", i, result.Transactions[i].Signature, signature)
		}
	}
}

func TestQueryReturnsPartialPageOnDeadline(t *testing.T) {
	reader := newTestReaderConfig(t, func(w http.ResponseWriter, r *http.Request) {
		request := decodeRequest(t, r)
		switch request.Method {
		case "getSignaturesForAddress":
			blockTime := int64(100)
			writeRawResult(t, w, signatureList(t, []SignatureInfo{
				{Signature: "sig1", Slot: 3, BlockTime: &blockTime},
				{Signature: "sig2", Slot: 2, BlockTime: &blockTime},
				{Signature: "sig3", Slot: 1, BlockTime: &blockTime},
			}))
		case "getTransaction":
			if decodeParams[string](t, request, 0) != "sig1" {
				// Hold the request until the reader gives up on this page.
				<-r.Context().Done()
				return
			}
			writeRawResult(t, w, txResult(3, "100"))
		default:
			t.Errorf("unexpected method %q", request.Method)
		}
	}, 200*time.Millisecond, 1)

	result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 3})
	if err != nil {
		t.Fatalf("partial page should not fail: %v", err)
	}
	if !result.Coverage.Truncated {
		t.Fatal("a partial page must report the older history as unread")
	}
	if len(result.Transactions) != 1 || result.Transactions[0].Signature != "sig1" {
		t.Fatalf("transactions = %+v, want only sig1", result.Transactions)
	}
}

func TestQueryReturnsPartialPageOnUpstreamError(t *testing.T) {
	cases := []struct {
		name    string
		failing string
		want    []string
	}{
		{name: "failure after the first transaction keeps the prefix", failing: "sig2", want: []string{"sig1"}},
		{name: "failure on the first transaction fails the page", failing: "sig1", want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := newTestReaderConfig(t, func(w http.ResponseWriter, r *http.Request) {
				request := decodeRequest(t, r)
				switch request.Method {
				case "getSignaturesForAddress":
					blockTime := int64(100)
					writeRawResult(t, w, signatureList(t, []SignatureInfo{
						{Signature: "sig1", Slot: 3, BlockTime: &blockTime},
						{Signature: "sig2", Slot: 2, BlockTime: &blockTime},
						{Signature: "sig3", Slot: 1, BlockTime: &blockTime},
					}))
				case "getTransaction":
					if decodeParams[string](t, request, 0) == tc.failing {
						// No Retry-After: the client gives up before the page budget.
						w.WriteHeader(http.StatusTooManyRequests)
						return
					}
					writeRawResult(t, w, txResult(3, "100"))
				default:
					t.Errorf("unexpected method %q", request.Method)
				}
			}, 10*time.Second, 1)

			result, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 3})
			if tc.want == nil {
				if err == nil {
					t.Fatalf("an empty prefix must fail, got %+v", result.Transactions)
				}
				return
			}
			if err != nil {
				t.Fatalf("partial page should not fail: %v", err)
			}
			if !result.Coverage.Truncated {
				t.Fatal("a partial page must report the older history as unread")
			}
			var got []string
			for _, record := range result.Transactions {
				got = append(got, record.Signature)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("signatures = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNewReaderValidation(t *testing.T) {
	if _, err := NewReader(ReaderConfig{}); err == nil {
		t.Fatal("expected error for missing client and store")
	}
	client, err := NewRPCClient(RPCClientConfig{URL: secret.New("https://example.invalid")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewReader(ReaderConfig{Client: client}); err == nil {
		t.Fatal("expected error for missing store")
	}
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewReader(ReaderConfig{Store: store}); err == nil {
		t.Fatal("expected error for missing client")
	}
}
