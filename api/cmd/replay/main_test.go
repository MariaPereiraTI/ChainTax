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
	// blockTime is inside the recorded candle.
	blockTime = int64(1796912525)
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

// savedPage writes a real page, made by the real server, and the bodies it
// cites. It returns the page file and the raw directory.
func savedPage(t *testing.T) (pagePath, rawDir string) {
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
		Engine:  events.NewEngine(),
		Prices:  candlePricer{candleBody},
		Network: solana.NetworkDevnet,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/wallets/"+owner+"/events", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	pagePath = filepath.Join(t.TempDir(), "page.json")
	if err := os.WriteFile(pagePath, recorder.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return pagePath, rawDir
}

func runReplay(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestAnHonestPageExitsZero(t *testing.T) {
	page, raw := savedPage(t)

	code, stdout, stderr := runReplay("-raw", raw, page)

	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, want := range []string{"matches", "1 transactions", "1 events", "2 prices rebuilt"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("output lacks %q:\n%s", want, stdout)
		}
	}
	if stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestAnEditedPageExitsOneAndSaysWhere(t *testing.T) {
	page, raw := savedPage(t)
	data, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(data, []byte(`"amount":"0.1`), []byte(`"amount":"0.2`), 1)
	if bytes.Equal(edited, data) {
		t.Fatal("the test did not edit the page")
	}
	if err := os.WriteFile(page, edited, 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, _ := runReplay("-raw", raw, page)

	if code != 1 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	if !strings.Contains(stdout, "diverges") || !strings.Contains(stdout, "events[0].amount") {
		t.Fatalf("output does not say what changed:\n%s", stdout)
	}
	if strings.Contains(stdout, owner) {
		t.Fatalf("the output carries the full wallet:\n%s", stdout)
	}
}

func TestAMissingBodyExitsTwo(t *testing.T) {
	page, raw := savedPage(t)
	entries, err := os.ReadDir(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if err := os.Remove(filepath.Join(raw, entry.Name())); err != nil {
			t.Fatal(err)
		}
	}

	code, stdout, _ := runReplay("-raw", raw, page)

	if code != 2 || !strings.Contains(stdout, "unverifiable") {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
}

func TestTheWorstPageDecidesTheExitCode(t *testing.T) {
	good, raw := savedPage(t)
	data, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, bytes.Replace(data, []byte(`"kind":"payment"`), []byte(`"kind":"swap"`), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	unreadable := filepath.Join(t.TempDir(), "nothing.json")

	for name, tc := range map[string]struct {
		pages []string
		want  int
	}{
		"good then bad":        {[]string{good, bad}, 1},
		"bad then good":        {[]string{bad, good}, 1},
		"good then unreadable": {[]string{good, unreadable}, 2},
		"bad then unreadable":  {[]string{bad, unreadable}, 1},
		"unreadable then bad":  {[]string{unreadable, bad}, 1},
		"good twice":           {[]string{good, good}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, _ := runReplay(append([]string{"-raw", raw}, tc.pages...)...)
			if code != tc.want {
				t.Fatalf("exit %d, want %d\n%s", code, tc.want, stdout)
			}
		})
	}
}

func TestItNeverCreatesTheRawDirectory(t *testing.T) {
	page, _ := savedPage(t)
	missing := filepath.Join(t.TempDir(), "typo")

	code, _, stderr := runReplay("-raw", missing, page)

	if code != 2 || stderr == "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("the replay created the directory")
	}
}

func TestTheRawDirectoryDefaultsToTheOneTheAPIUses(t *testing.T) {
	page, raw := savedPage(t)
	t.Setenv("CHAINTAX_RAW_STORE_DIR", raw)

	if code, stdout, _ := runReplay(page); code != 0 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
}

func TestBadUsageExitsTwo(t *testing.T) {
	page, raw := savedPage(t)
	oversized := filepath.Join(t.TempDir(), "huge.json")
	if err := os.WriteFile(oversized, bytes.Repeat([]byte(" "), maxPageBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, args := range map[string][]string{
		"no page":          {"-raw", raw},
		"unknown flag":     {"-url", "https://example.com", page},
		"a directory":      {"-raw", raw, filepath.Dir(page)},
		"a page too large": {"-raw", raw, oversized},
	} {
		t.Run(name, func(t *testing.T) {
			if code, stdout, stderr := runReplay(args...); code != 2 {
				t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
			}
		})
	}
}

// The command has no flag, argument or variable that could make it reach the
// network: a URL is not an accepted page.
func TestAURLIsNotAPage(t *testing.T) {
	_, raw := savedPage(t)
	if code, _, _ := runReplay("-raw", raw, "https://example.com/page.json"); code != 2 {
		t.Fatalf("exit %d", code)
	}
}
