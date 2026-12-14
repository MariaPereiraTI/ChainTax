package prices_test

// These tests run the real HTTP handler against upstreams that misbehave on
// purpose and read everything the process wrote, looking for the secrets.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/httpapi"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/secret"
	"chaintax/api/internal/solana"
)

const (
	leakOwner     = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"
	leakRecipient = "HN7cABqLq46Es1jh92dQQisAq662SmxELLLsHHe4YWrH"

	// None of these may appear in a log line or in a response.
	priceKey = "price-key-0123456789abcdef"
	rpcToken = "rpc-path-token-0123456789"
	rpcQuery = "rpc-query-value-0123456789"
)

var secrets = []string{priceKey, rpcToken, rpcQuery}

// syncBuffer is a log destination safe for the handler's goroutines.
type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

type discardStore struct{}

func (discardStore) Put(context.Context, string, []byte) error { return nil }

// paymentReader returns one native transfer, which the engine asks a price for.
type paymentReader struct{}

func (paymentReader) Query(context.Context, solana.Address, solana.QueryOptions) (solana.QueryResult, error) {
	address, err := solana.ParseAddress(leakOwner)
	if err != nil {
		return solana.QueryResult{}, err
	}
	blockTime := time.Unix(1765300000, 0).UTC()
	unix := int64(1765300000)
	return solana.QueryResult{
		Address: address,
		Transactions: []solana.TransactionRecord{{
			Signature: "sig-payment", Slot: 42, BlockTime: &blockTime, RawSHA256: "hash-payment",
			Transaction: &solana.TransactionResult{
				Slot: 42, BlockTime: &unix,
				Transaction: solana.Transaction{
					Signatures: []string{"sig-payment"},
					Message: solana.Message{AccountKeys: []solana.AccountKey{
						{Pubkey: leakOwner, Signer: true, Writable: true},
						{Pubkey: leakRecipient, Writable: true},
					}},
				},
				Meta: &solana.Meta{
					Err: json.RawMessage("null"), Fee: 5000,
					PreBalances: []uint64{1000000000, 2039280}, PostBalances: []uint64{899995000, 2039280},
				},
			},
		}},
		Coverage: solana.Coverage{OldestBlockTime: &blockTime, NewestBlockTime: &blockTime, FetchedCount: 1},
	}, nil
}

// newLogger returns a logger that keeps everything, debug included.
func newLogger() (*slog.Logger, *syncBuffer) {
	logs := &syncBuffer{}
	return slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})), logs
}

// newPrices is the real price service, logging where the handler does.
func newPrices(t *testing.T, key secret.Secret, logger *slog.Logger) *prices.Service {
	t.Helper()
	service, err := prices.New(prices.Config{APIKey: key, Store: discardStore{}, Logger: logger, Network: solana.NetworkDevnet})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

// serve builds the real handler.
func serve(t *testing.T, reader httpapi.Reader, pricer httpapi.Pricer, logger *slog.Logger) http.Handler {
	t.Helper()
	api, err := httpapi.New(httpapi.Config{Reader: reader, Engine: events.NewEngine(), Prices: pricer, Logger: logger, Network: solana.NetworkDevnet})
	if err != nil {
		t.Fatal(err)
	}
	return api.Handler()
}

// newReader is the real wallet reader over the real RPC client.
func newReader(t *testing.T, rpcURL string) *solana.Reader {
	t.Helper()
	client, err := solana.NewRPCClient(solana.RPCClientConfig{URL: secret.New(rpcURL)})
	if err != nil {
		t.Fatal(err)
	}
	store, err := solana.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reader, err := solana.NewReader(solana.ReaderConfig{Client: client, Store: store})
	if err != nil {
		t.Fatal(err)
	}
	return reader
}

func getEvents(handler http.Handler) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/v1/wallets/"+leakOwner+"/events", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func requireNoSecrets(t *testing.T, where, text string) {
	t.Helper()
	for _, value := range secrets {
		if strings.Contains(text, value) {
			t.Errorf("%s contains a secret (%d bytes of text): %q", where, len(text), value)
		}
	}
}

// reflect answers with everything the caller sent, as a careless upstream could.
func reflect(w http.ResponseWriter, r *http.Request, status int) {
	var headers strings.Builder
	for name, values := range r.Header {
		headers.WriteString(name + ": " + strings.Join(values, ",") + "\n")
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	w.WriteHeader(status)
	_, _ = io.WriteString(w, r.URL.String()+"\n"+headers.String()+string(body))
}

func reset(w http.ResponseWriter, _ *http.Request) {
	connection, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		_ = connection.Close()
	}
}

func TestPriceUpstreamNeverLeaksTheKey(t *testing.T) {
	var attacker atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { attacker.Add(1) }))
	t.Cleanup(elsewhere.Close)

	cases := map[string]http.HandlerFunc{
		"server error echoing the request": func(w http.ResponseWriter, r *http.Request) { reflect(w, r, http.StatusInternalServerError) },
		"success that is not a candle":     func(w http.ResponseWriter, r *http.Request) { reflect(w, r, http.StatusOK) },
		"error message naming the key": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"error":"bad key `+priceKey+`"}`)
		},
		"connection reset": reset,
		"redirect to another host": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.URL+"/steal?key="+priceKey, http.StatusFound)
		},
	}
	for name, behave := range cases {
		t.Run(name, func(t *testing.T) {
			var sawKey atomic.Bool
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sawKey.Store(r.Header.Get("x-cg-pro-api-key") == priceKey)
				behave(w, r)
			}))
			t.Cleanup(upstream.Close)

			logger, logs := newLogger()
			service := newPrices(t, secret.New(priceKey), logger)
			service.SetBaseURLForTest(upstream.URL)
			handler := serve(t, paymentReader{}, service, logger)

			response := getEvents(handler)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, a failed price must not fail the page: %s", response.Code, response.Body)
			}
			if !strings.Contains(response.Body.String(), "source_unavailable") {
				t.Fatalf("the event must say the price is unavailable: %s", response.Body)
			}
			if !sawKey.Load() {
				t.Fatal("the upstream never received the key, so the test proved nothing")
			}
			if !strings.Contains(logs.String(), "price unavailable") {
				t.Fatalf("the failure was not logged, so the log check proved nothing:\n%s", logs)
			}
			requireNoSecrets(t, "response", response.Body.String())
			requireNoSecrets(t, "log", logs.String())
			if attacker.Load() != 0 {
				t.Fatalf("the redirect was followed %d times, which would carry the key away", attacker.Load())
			}
		})
	}
}

func TestRPCUpstreamNeverLeaksItsURL(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"server error echoing the request": func(w http.ResponseWriter, r *http.Request) { reflect(w, r, http.StatusServiceUnavailable) },
		"json-rpc error naming the url": func(w http.ResponseWriter, r *http.Request) {
			message, _ := json.Marshal("denied for " + r.Host + r.URL.String())
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"error":{"code":-32005,"message":`+string(message)+`}}`)
		},
		"connection reset": reset,
		"garbage": func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "<html>"+r.URL.String()+"</html>")
		},
	}
	for name, behave := range cases {
		t.Run(name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(behave))
			t.Cleanup(upstream.Close)
			// The URL carries a token in its path and in its query, as providers do.
			rpcURL := upstream.URL + "/v2/" + rpcToken + "?api-key=" + rpcQuery

			logger, logs := newLogger()
			handler := serve(t, newReader(t, rpcURL), newPrices(t, secret.Secret{}, logger), logger)

			response := getEvents(handler)

			if response.Code != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502: %s", response.Code, response.Body)
			}
			if !strings.Contains(logs.String(), "upstream") && !strings.Contains(logs.String(), "request") {
				t.Fatalf("nothing was logged, so the log check proved nothing:\n%s", logs)
			}
			requireNoSecrets(t, "response", response.Body.String())
			requireNoSecrets(t, "log", logs.String())
		})
	}
}

func TestRPCUpstreamThatIsDownNeverLeaksItsURL(t *testing.T) {
	// A closed port makes the transport fail with an error that names the URL.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()

	logger, logs := newLogger()
	reader := newReader(t, "http://"+address+"/v2/"+rpcToken+"?api-key="+rpcQuery)
	handler := serve(t, reader, newPrices(t, secret.Secret{}, logger), logger)

	response := getEvents(handler)

	if response.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %s", response.Code, response.Body)
	}
	requireNoSecrets(t, "response", response.Body.String())
	requireNoSecrets(t, "log", logs.String())
	if strings.Contains(logs.String(), address) {
		t.Errorf("the log names the RPC host, which can identify the provider:\n%s", logs)
	}
}
