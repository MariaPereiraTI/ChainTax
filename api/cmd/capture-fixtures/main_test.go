package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/httpapi"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

const (
	owner      = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"
	txFile     = "../../internal/events/testdata/payment_sol_synthetic.json"
	candleFile = "../../internal/prices/testdata/solana_ohlc_1796914800.json"
	blockTime  = int64(1796912525)
)

type onePage struct{ result solana.QueryResult }

func (p onePage) Query(context.Context, solana.Address, solana.QueryOptions) (solana.QueryResult, error) {
	return p.result, nil
}

type candlePricer struct{ body []byte }

func (c candlePricer) Price(_ context.Context, mint *string, at *time.Time) prices.Claim {
	if mint != nil || at == nil {
		return prices.Claim{Reason: prices.ReasonSourceUnavailable}
	}
	quote, err := prices.Requote(c.body, "/coins/solana/ohlc/range", map[string]string{
		"vs_currency": "usd", "interval": "hourly", "precision": "full", "from": "1796911200", "to": "1796914800",
	}, *at, time.Unix(1797000000, 0).UTC())
	if err != nil {
		return prices.Claim{Reason: prices.ReasonNoData}
	}
	return prices.Claim{Quote: quote}
}

// liveAPI runs the real handler over one recorded transaction, on a network,
// and returns its URL and the directory of raw bodies it cites.
func liveAPI(t *testing.T, network string) (apiURL, rawDir string) {
	t.Helper()
	rawDir = t.TempDir()
	store, err := solana.NewFileStore(rawDir)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(txFile)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(source, &body); err != nil {
		t.Fatal(err)
	}
	body["blockTime"] = blockTime
	txBody, _ := json.Marshal(body)
	candleBody, err := os.ReadFile(candleFile)
	if err != nil {
		t.Fatal(err)
	}
	txHash, candleHash := solana.SHA256Hex(txBody), solana.SHA256Hex(candleBody)
	for hash, data := range map[string][]byte{txHash: txBody, candleHash: candleBody} {
		if err := store.Put(context.Background(), hash, data); err != nil {
			t.Fatal(err)
		}
	}
	var parsed solana.TransactionResult
	if err := json.Unmarshal(txBody, &parsed); err != nil {
		t.Fatal(err)
	}
	at := time.Unix(blockTime, 0).UTC()
	address, err := solana.ParseAddress(owner)
	if err != nil {
		t.Fatal(err)
	}
	server, err := httpapi.New(httpapi.Config{
		Reader: onePage{solana.QueryResult{Address: address, Transactions: []solana.TransactionRecord{{
			Signature: parsed.Transaction.Signatures[0], Slot: parsed.Slot, BlockTime: &at, RawSHA256: txHash, Transaction: &parsed,
		}}}},
		Engine: events.NewEngine(), Prices: candlePricer{candleBody}, Network: network,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return httpServer.URL, rawDir
}

func capturer(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut, func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) })
	return code, out.String(), errOut.String()
}

func TestItWritesFixturesOnlyAfterTheyReplay(t *testing.T) {
	apiURL, rawDir := liveAPI(t, solana.NetworkDevnet)
	out := filepath.Join(t.TempDir(), "fixtures")
	code, stdout, stderr := capturer(t, "-api", apiURL, "-wallet", owner, "-raw", rawDir, "-out", out, "-require", "none")
	if code != exitWritten {
		t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
	}
	var m manifest
	data, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Schema != manifestSchema || m.Network != "devnet" || m.Wallet != owner || m.CapturedAt != "2026-12-13T12:00:00Z" {
		t.Fatalf("manifest header: %+v", m)
	}
	if len(m.Pages) != 1 || len(m.Raw) != 2 || len(m.Transactions) != 1 {
		t.Fatalf("pages %d, raw %d, transactions %d", len(m.Pages), len(m.Raw), len(m.Transactions))
	}
	if !strings.Contains(m.Transactions[0].Explorer, "cluster=devnet") || m.Transactions[0].Signature == "" || m.Transactions[0].RawHash == "" {
		t.Fatalf("the transaction is not traceable: %+v", m.Transactions[0])
	}
	// Every file is what the manifest says, and the fixtures replay on their own.
	for _, file := range append(append([]manifestFile{}, m.Pages...), m.Raw...) {
		body, err := os.ReadFile(filepath.Join(out, file.File))
		if err != nil || sha(body) != file.SHA256 {
			t.Fatalf("%s does not match the manifest: %v", file.File, err)
		}
	}
	store, err := solana.OpenFileStore(filepath.Join(out, "raw"))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := os.ReadFile(filepath.Join(out, m.Pages[0].File))
	if report := httpapi.ReplayPage(context.Background(), page, store, events.NewEngine()); report.Outcome() != httpapi.OutcomeMatches {
		t.Fatalf("the written fixtures do not replay: %+v", report.Findings)
	}
}

func TestItWritesNothingWhenTheHistoryIsMissing(t *testing.T) {
	apiURL, rawDir := liveAPI(t, solana.NetworkDevnet)
	out := filepath.Join(t.TempDir(), "fixtures")
	code, stdout, stderr := capturer(t, "-api", apiURL, "-wallet", owner, "-raw", rawDir, "-out", out)
	if code != exitNotReady {
		t.Fatalf("exit %d, want %d\n%s%s", code, exitNotReady, stdout, stderr)
	}
	for _, name := range []string{"swap", "usdc", "unlisted"} {
		if !strings.Contains(stderr, name) {
			t.Errorf("it does not say that %s is missing: %s", name, stderr)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("fixtures were written for a wallet without the required history")
	}
	// A single payment is a priced event, so that scenario alone is satisfied.
	if code, _, stderr := capturer(t, "-api", apiURL, "-wallet", owner, "-raw", rawDir, "-out", out, "-require", "priced"); code != exitWritten {
		t.Fatalf("priced alone: exit %d\n%s", code, stderr)
	}
}

func TestItRefusesAnythingThatIsNotDevnet(t *testing.T) {
	apiURL, rawDir := liveAPI(t, solana.NetworkMainnet)
	out := filepath.Join(t.TempDir(), "fixtures")
	code, _, stderr := capturer(t, "-api", apiURL, "-wallet", owner, "-raw", rawDir, "-out", out, "-require", "none")
	if code != exitRefused || !strings.Contains(stderr, "devnet only") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("mainnet data was written as a fixture")
	}
}

func TestItRefusesAPageThatDoesNotReplay(t *testing.T) {
	apiURL, rawDir := liveAPI(t, solana.NetworkDevnet)
	// Edit the stored candle: the page cites a body that no longer matches.
	entries, _ := os.ReadDir(rawDir)
	for _, entry := range entries {
		path := filepath.Join(rawDir, entry.Name())
		data, _ := os.ReadFile(path)
		if bytes.Contains(data, []byte("[[")) && !bytes.Contains(data, []byte("\"blockTime\"")) {
			_ = os.WriteFile(path, bytes.Replace(data, []byte("1"), []byte("2"), 1), 0o600)
		}
	}
	out := filepath.Join(t.TempDir(), "fixtures")
	code, _, stderr := capturer(t, "-api", apiURL, "-wallet", owner, "-raw", rawDir, "-out", out, "-require", "none")
	if code != exitRefused || !strings.Contains(stderr, "does not replay") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("fixtures that do not replay were written")
	}
}

func TestItDoesNotRewriteFixturesSilently(t *testing.T) {
	apiURL, rawDir := liveAPI(t, solana.NetworkDevnet)
	out := filepath.Join(t.TempDir(), "fixtures")
	args := []string{"-api", apiURL, "-wallet", owner, "-raw", rawDir, "-out", out, "-require", "none"}
	if code, _, stderr := capturer(t, args...); code != exitWritten {
		t.Fatalf("first run: exit %d\n%s", code, stderr)
	}
	if code, _, stderr := capturer(t, args...); code != exitRefused || !strings.Contains(stderr, "-force") {
		t.Fatalf("second run: exit %d: %s", code, stderr)
	}
	if code, _, stderr := capturer(t, append(args, "-force")...); code != exitWritten {
		t.Fatalf("forced: exit %d\n%s", code, stderr)
	}
}

func TestItRefusesABodyThatCarriesASecret(t *testing.T) {
	apiURL, rawDir := liveAPI(t, solana.NetworkDevnet)
	// A raw body that cites a key must never become a fixture.
	if err := rejectSecrets([]byte(`{"url":"https://rpc.example/?api-key=abc"}`)); err == nil {
		t.Fatal("an api-key was accepted")
	}
	if err := rejectSecrets([]byte(`{"result":"ordinary public chain data"}`)); err != nil {
		t.Fatalf("ordinary data was refused: %v", err)
	}
	_, _ = apiURL, rawDir
}

func TestItRefusesAWrongWalletAndAMissingAPI(t *testing.T) {
	apiURL, rawDir := liveAPI(t, solana.NetworkDevnet)
	out := filepath.Join(t.TempDir(), "fixtures")
	if code, _, _ := capturer(t, "-api", apiURL, "-wallet", "not-an-address", "-raw", rawDir, "-out", out); code != exitRefused {
		t.Fatalf("a bad address: exit %d", code)
	}
	if code, _, _ := capturer(t, "-api", "http://127.0.0.1:1", "-wallet", owner, "-raw", rawDir, "-out", out); code != exitRefused {
		t.Fatalf("no API: exit %d", code)
	}
	if code, _, stderr := capturer(t, "-require", "swap,nonsense"); code != exitRefused || !strings.Contains(stderr, "nonsense") {
		t.Fatalf("a bad -require: exit %d: %s", code, stderr)
	}
	_ = http.StatusOK
}

func TestScenariosAreFoundInWhatTheAPIReported(t *testing.T) {
	usdc, other := events.DevnetUSDCMint, "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263"
	symbol, mainnet, noPrice, unsupported := "USDC", solana.NetworkMainnet, "no_price", string(prices.ReasonUnsupportedAsset)
	ref := func(e *eventView) { e.Price.ProofLevel = "reference"; e.Price.ValuationNetwork = &mainnet }
	token := func(mint *string, symbol *string, direction string, mods ...func(*eventView)) eventView {
		e := eventView{Direction: direction}
		e.Asset.Kind, e.Asset.Mint, e.Asset.Symbol = events.KindToken, mint, symbol
		for _, mod := range mods {
			mod(&e)
		}
		return e
	}
	sol := func(direction string) eventView {
		e := eventView{Direction: direction}
		e.Asset.Kind = events.KindNative
		return e
	}
	unsup := func(e *eventView) { e.Price.ProofLevel = noPrice; e.Price.Reason = &unsupported }

	page := pageView{Transactions: []transactionView{
		{Signature: "swap", Succeeded: true, Kind: events.KindSwap, Events: []eventView{sol(events.DirectionOut), token(&usdc, &symbol, events.DirectionIn, ref)}},
		{Signature: "usdc-only", Succeeded: true, Kind: events.KindReceipt, Events: []eventView{token(&usdc, &symbol, events.DirectionIn)}},
		{Signature: "custom", Succeeded: true, Kind: events.KindReceipt, Events: []eventView{token(&other, nil, events.DirectionIn, unsup)}},
		{Signature: "failed-swap", Succeeded: false, Kind: events.KindSwap, Events: []eventView{sol(events.DirectionOut), token(&usdc, &symbol, events.DirectionIn)}},
		{Signature: "usdc-out", Succeeded: true, Kind: events.KindPayment, Events: []eventView{token(&usdc, &symbol, events.DirectionOut)}},
		{Signature: "swap-without-usdc", Succeeded: true, Kind: events.KindSwap, Events: []eventView{sol(events.DirectionOut), token(&other, nil, events.DirectionIn, unsup)}},
	}}
	found := findScenarios([]recordedPage{{page: page}})
	want := map[string]string{
		scenarioSwap:     "swap",
		scenarioUSDC:     "swap,usdc-only",
		scenarioUnlisted: "custom,swap-without-usdc",
		scenarioPriced:   "swap",
	}
	for name, signatures := range want {
		if got := strings.Join(found[name], ","); got != signatures {
			t.Errorf("%s: %q, want %q", name, got, signatures)
		}
	}
	// Circle's USDC that the app calls unsupported is not recognized.
	notRecognized := pageView{Transactions: []transactionView{{Signature: "x", Succeeded: true, Kind: events.KindReceipt,
		Events: []eventView{token(&usdc, &symbol, events.DirectionIn, unsup)}}}}
	if got := findScenarios([]recordedPage{{page: notRecognized}})[scenarioUSDC]; len(got) != 0 {
		t.Errorf("an unsupported USDC counted as recognized: %v", got)
	}
}

// stubAPI answers health with healthNetwork and every page with page.
func stubAPI(t *testing.T, healthNetwork, page string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/health") {
			_, _ = w.Write([]byte(`{"network":"` + healthNetwork + `"}`))
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestEachGuardHoldsOnItsOwn(t *testing.T) {
	out := filepath.Join(t.TempDir(), "fixtures")
	args := func(url string) []string {
		return []string{"-api", url, "-wallet", owner, "-raw", t.TempDir(), "-out", out, "-require", "none"}
	}
	// Health says mainnet, pages say devnet.
	code, _, stderr := capturer(t, args(stubAPI(t, "mainnet-beta", `{"address":"`+owner+`","network":"devnet","transactions":[]}`))...)
	if code != exitRefused || !strings.Contains(stderr, "devnet only") {
		t.Errorf("health guard: exit %d: %s", code, stderr)
	}
	// Health says devnet, a page says mainnet.
	code, _, stderr = capturer(t, args(stubAPI(t, "devnet", `{"address":"`+owner+`","network":"mainnet-beta","transactions":[{"signature":"s"}]}`))...)
	if code != exitRefused || !strings.Contains(stderr, "devnet only") {
		t.Errorf("page guard: exit %d: %s", code, stderr)
	}
	// A page for another wallet.
	code, _, stderr = capturer(t, args(stubAPI(t, "devnet", `{"address":"11111111111111111111111111111111","network":"devnet","transactions":[{"signature":"s"}]}`))...)
	if code != exitRefused || !strings.Contains(stderr, "another wallet") {
		t.Errorf("wallet guard: exit %d: %s", code, stderr)
	}
	// An empty wallet is not ready, not an error and not fixtures.
	code, _, stderr = capturer(t, args(stubAPI(t, "devnet", `{"address":"`+owner+`","network":"devnet","transactions":[]}`))...)
	if code != exitNotReady || !strings.Contains(stderr, "no transactions") {
		t.Errorf("empty wallet: exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("something was written")
	}
}
