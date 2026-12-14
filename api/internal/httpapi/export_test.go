package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/events"
	"chaintax/api/internal/ledger"
	"chaintax/api/internal/solana"
)

const (
	demoWallet  = "3iFKAQv2iiFH9u16qxqs9gaQmJz1pHBeMSc94GbyfVKe"
	otherWallet = "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"
)

// exportHistory is the history of docs/questions.md with a raw body behind
// every transaction and every price, stored in the returned store.
func exportHistory() ([]transactionResponse, memoryRaw, []string) {
	txs := history()
	var bodies []string
	for i := range txs {
		bodies = append(bodies, `{"transaction":`+txs[i].Signature+`}`)
		bodies = append(bodies, `{"candle":`+txs[i].Signature+`}`)
	}
	store, hashes := storeOf(bodies...)
	for i := range txs {
		txs[i].RawHash = hashes[2*i]
		priceHash := hashes[2*i+1]
		for j := range txs[i].Events {
			txs[i].Events[j].Price.RawHash = &priceHash
		}
	}
	return txs, store, hashes
}

func pageOf(t *testing.T, address string, txs []transactionResponse) json.RawMessage {
	t.Helper()
	page, err := json.Marshal(walletResponse{
		Address: address, Network: solana.NetworkDevnet, Transactions: txs,
		Page: pageResponse{HistoryComplete: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

type exportBody struct {
	Method  string            `json:"method"`
	Network string            `json:"network"`
	Pages   []json.RawMessage `json:"pages"`
	Records []ledger.Record   `json:"records"`
}

func postExport(t *testing.T, handler http.Handler, body any) *httptest.ResponseRecorder {
	t.Helper()
	encoded, ok := body.([]byte)
	if !ok {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	return post(t, handler, "/v1/export", string(encoded))
}

func okExport(t *testing.T, address string, txs []transactionResponse) exportBody {
	t.Helper()
	return exportBody{Method: "fifo", Network: solana.NetworkDevnet, Pages: []json.RawMessage{pageOf(t, address, txs)}, Records: []ledger.Record{}}
}

func unzip(t *testing.T, recorder *httptest.ResponseRecorder) map[string][]byte {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
	reader, err := zip.NewReader(bytes.NewReader(recorder.Body.Bytes()), int64(recorder.Body.Len()))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	files := make(map[string][]byte)
	for _, file := range reader.File {
		handle, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(handle)
		if err != nil {
			t.Fatal(err)
		}
		_ = handle.Close()
		files[file.Name] = data
	}
	return files
}

func manifestOf(t *testing.T, files map[string][]byte) exportManifest {
	t.Helper()
	var manifest exportManifest
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func rowsOf(t *testing.T, data []byte) [][]string {
	t.Helper()
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatalf("not a csv: %v", err)
	}
	return rows
}

// sameNumber compares two decimals as numbers: the API keeps six fraction digits.
func sameNumber(t *testing.T, got, want string) bool {
	t.Helper()
	a, err := decimal.Parse(got)
	if err != nil {
		t.Fatalf("%q is not a number", got)
	}
	b, err := decimal.Parse(want)
	if err != nil {
		t.Fatal(err)
	}
	return a.Cmp(b) == 0
}

func exportServer(t *testing.T, raw RawReader) http.Handler {
	t.Helper()
	return rawServer(t, raw, func(c *Config) { c.Now = func() time.Time { return sealedAt } })
}

func TestExportHoldsEveryFileAndEveryFileMatchesTheManifest(t *testing.T) {
	txs, store, hashes := exportHistory()
	answers := seal(t, [2]string{"sigReceipt:0", "no_cost"})
	body := okExport(t, demoWallet, txs)
	body.Records = answers

	recorder := postExport(t, exportServer(t, store), body)
	files := unzip(t, recorder)

	if got := recorder.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("content type = %q", got)
	}
	if strings.Contains(recorder.Header().Get("Content-Disposition"), demoWallet) {
		t.Fatal("the file name must not carry the wallet address")
	}
	manifest := manifestOf(t, files)
	if manifest.Schema != ExportSchema || manifest.Wallet != demoWallet || manifest.Network != solana.NetworkDevnet {
		t.Fatalf("manifest = %+v", manifest)
	}
	if !manifest.EvidenceComplete || len(manifest.RawMissing) != 0 {
		t.Fatalf("every cited body is stored, but the manifest says %+v", manifest.RawMissing)
	}
	for _, name := range []string{"README.md", "methodology.md", "events.csv", "results.csv", "questions.csv", "costing.json", "ledger.jsonl", "pages/page-001.json"} {
		if _, ok := files[name]; !ok {
			t.Errorf("the package has no %s", name)
		}
	}
	for _, hash := range hashes {
		if string(files["raw/"+hash+".json"]) == "" {
			t.Errorf("the package has no raw body %s…", hash[:12])
		}
	}
	for _, file := range manifest.Files {
		data, ok := files[file.Path]
		if !ok || solana.SHA256Hex(data) != file.SHA256 || len(data) != file.Bytes {
			t.Errorf("%s does not match the manifest", file.Path)
		}
	}
	if len(manifest.Files)+1 != len(files) {
		t.Errorf("manifest lists %d files for a package of %d (manifest included)", len(manifest.Files), len(files))
	}
	if string(files["pages/page-001.json"]) != string(body.Pages[0]) {
		t.Fatal("the page was not carried byte for byte")
	}
}

func TestExportEventsAndResultsAreTheEngineOutput(t *testing.T) {
	txs, store, _ := exportHistory()
	files := unzip(t, postExport(t, exportServer(t, store), okExport(t, demoWallet, txs)))

	events := rowsOf(t, files["events.csv"])
	if len(events) != 1+3 {
		t.Fatalf("events.csv has %d rows for 3 events", len(events))
	}
	if strings.Join(events[0], ",") != strings.Join(eventsHeader, ",") {
		t.Fatalf("header = %v", events[0])
	}
	if events[1][1] != "devnet" || events[1][0] != demoWallet {
		t.Fatalf("row = %v", events[1])
	}

	results := rowsOf(t, files["results.csv"])
	if len(results) != 1+1 {
		t.Fatalf("results.csv has %d rows for one sale", len(results))
	}
	// Open receipt: the gain is [20, 32] (docs/questions.md).
	header, sale := results[0], results[1]
	column := func(name string) string {
		for i, h := range header {
			if h == name {
				return sale[i]
			}
		}
		t.Fatalf("no column %s", name)
		return ""
	}
	if column("sale_id") != "sigSell:0" || !sameNumber(t, column("gain_lo_usd"), "20") || !sameNumber(t, column("gain_hi_usd"), "32") {
		t.Fatalf("sale = %v", sale)
	}

	questions := rowsOf(t, files["questions.csv"])
	if len(questions) != 1+1 || questions[1][1] != "sigReceipt:0" || questions[1][3] != "open" {
		t.Fatalf("questions = %v", questions)
	}
}

func TestExportCarriesTheAnswersAndTheyNarrowTheResult(t *testing.T) {
	txs, store, _ := exportHistory()
	body := okExport(t, demoWallet, txs)
	body.Records = seal(t, [2]string{"sigReceipt:0", "no_cost"})
	files := unzip(t, postExport(t, exportServer(t, store), body))

	lines := strings.Split(strings.TrimSuffix(string(files["ledger.jsonl"]), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("ledger.jsonl has %d lines for one answer", len(lines))
	}
	if manifest := manifestOf(t, files); manifest.Result.Gain == nil || !sameNumber(t, manifest.Result.Gain.Lo.String(), "32") || !sameNumber(t, manifest.Result.Gain.Hi.String(), "32") {
		t.Fatalf("a free receipt gives the gain 32, the manifest says %+v", manifest.Result.Gain)
	}
	questions := rowsOf(t, files["questions.csv"])
	if questions[1][3] == "open" || questions[1][4] != "no_cost" {
		t.Fatalf("the answer is not in questions.csv: %v", questions[1])
	}
}

func TestExportLedgerFileIsReadableByTheLedgerVerifier(t *testing.T) {
	txs, store, _ := exportHistory()
	body := okExport(t, demoWallet, txs)
	body.Records = seal(t, [2]string{"sigReceipt:0", "no_cost"}, [2]string{"sigBuy:0", "dont_know"})
	files := unzip(t, postExport(t, exportServer(t, store), body))

	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	if err := os.WriteFile(path, files["ledger.jsonl"], 0o644); err != nil {
		t.Fatal(err)
	}
	records, err := ledger.ReadFile(context.Background(), path)
	if err != nil {
		t.Fatalf("verify-ledger could not read the file: %v", err)
	}
	if err := ledger.Verify(records); err != nil || len(records) != 2 {
		t.Fatalf("%d records, verify: %v", len(records), err)
	}
}

func TestExportSaysWhenAResponseIsMissingInsteadOfHidingIt(t *testing.T) {
	txs, store, hashes := exportHistory()
	delete(store, hashes[1])

	files := unzip(t, postExport(t, exportServer(t, store), okExport(t, demoWallet, txs)))

	manifest := manifestOf(t, files)
	if manifest.EvidenceComplete || len(manifest.RawMissing) != 1 || manifest.RawMissing[0] != hashes[1] {
		t.Fatalf("raw_missing = %v, evidence_complete = %v", manifest.RawMissing, manifest.EvidenceComplete)
	}
	if _, ok := files["raw/"+hashes[1]+".json"]; ok {
		t.Fatal("a body that is missing cannot be in the package")
	}
}

func TestExportRefusesAForgedStoredBody(t *testing.T) {
	txs, store, hashes := exportHistory()
	store[hashes[0]] = []byte(`{"transaction":"edited"}`)

	recorder := postExport(t, exportServer(t, store), okExport(t, demoWallet, txs))

	if recorder.Code != http.StatusInternalServerError || errorCode(t, recorder) != codeRawCorrupt {
		t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
	}
}

func TestExportWithoutAStoreSaysEveryBodyIsMissing(t *testing.T) {
	txs, _, hashes := exportHistory()

	files := unzip(t, postExport(t, exportServer(t, nil), okExport(t, demoWallet, txs)))

	manifest := manifestOf(t, files)
	if manifest.EvidenceComplete || len(manifest.RawMissing) != len(hashes) {
		t.Fatalf("raw_missing = %d, want %d", len(manifest.RawMissing), len(hashes))
	}
}

func TestExportRefusesWhatItCannotUse(t *testing.T) {
	txs, store, _ := exportHistory()
	good := func() exportBody { return okExport(t, demoWallet, txs) }
	badHash := history()
	badHash[0].RawHash = "not-a-hash"
	chain := seal(t, [2]string{"sigReceipt:0", "no_cost"})
	chain[0].RecordHash = strings.Repeat("0", 64)

	cases := map[string]struct {
		mutate func(*exportBody)
		status int
		code   string
	}{
		"a method that does not exist": {func(b *exportBody) { b.Method = "lifo" }, 400, codeInvalidRequest},
		"no network":                   {func(b *exportBody) { b.Network = "" }, 400, codeInvalidRequest},
		"another network":              {func(b *exportBody) { b.Network = solana.NetworkMainnet }, 400, codeWrongNetwork},
		"no pages":                     {func(b *exportBody) { b.Pages = nil }, 400, codeInvalidRequest},
		"a page that is not a page":    {func(b *exportBody) { b.Pages = []json.RawMessage{json.RawMessage(`{"extra":1}`)} }, 400, codeInvalidRequest},
		"a page of another network": {func(b *exportBody) {
			b.Pages = []json.RawMessage{json.RawMessage(strings.Replace(string(b.Pages[0]), `"devnet"`, `"mainnet-beta"`, 1))}
		}, 400, codeWrongNetwork},
		"an address that is not one": {func(b *exportBody) {
			b.Pages = []json.RawMessage{pageOf(t, "not-an-address", txs)}
		}, 400, codeInvalidAddress},
		"two wallets": {func(b *exportBody) {
			b.Pages = append(b.Pages, pageOf(t, otherWallet, nil))
		}, 400, codeInvalidRequest},
		"a citation that is not a hash": {func(b *exportBody) { b.Pages = []json.RawMessage{pageOf(t, demoWallet, badHash)} }, 400, codeInvalidRequest},
		"a broken chain":                {func(b *exportBody) { b.Records = chain }, 400, codeInvalidLedger},
		"too many pages": {func(b *exportBody) {
			b.Pages = make([]json.RawMessage, maxExportPages+1)
			for i := range b.Pages {
				b.Pages[i] = pageOf(t, demoWallet, nil)
			}
		}, 400, codeInvalidRequest},
		"too many transactions": {func(b *exportBody) {
			b.Pages = []json.RawMessage{pageOf(t, demoWallet, make([]transactionResponse, maxCostingTransactions+1))}
		}, 400, codeInvalidRequest},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := good()
			tc.mutate(&body)
			recorder := postExport(t, exportServer(t, store), body)
			if recorder.Code != tc.status || errorCode(t, recorder) != tc.code {
				t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
			}
		})
	}

	t.Run("unknown field", func(t *testing.T) {
		recorder := postExport(t, exportServer(t, store), []byte(`{"method":"fifo","network":"devnet","pages":[],"extra":1}`))
		if recorder.Code != http.StatusBadRequest || errorCode(t, recorder) != codeInvalidRequest {
			t.Fatalf("status = %d, body %s", recorder.Code, recorder.Body.String())
		}
	})
	t.Run("only POST", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		exportServer(t, store).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/export", nil))
		if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodPost {
			t.Fatalf("status = %d, Allow = %q", recorder.Code, recorder.Header().Get("Allow"))
		}
	})
}

func TestExportCellsCannotBeFormulas(t *testing.T) {
	txs, store, _ := exportHistory()
	hostile := "=HYPERLINK(\"http://evil.example\",\"click\")"
	txs[0].Events[0].Asset.Symbol = &hostile
	// Out of the totals, so it is listed without being costed.
	txs[0].Events[0].InTotals = false
	txs[0].Events[0].Amount = "-10.000000"
	files := unzip(t, postExport(t, exportServer(t, store), okExport(t, demoWallet, txs)))

	rows := rowsOf(t, files["events.csv"])
	symbol, amount := rows[1][10], rows[1][11]
	if !strings.HasPrefix(symbol, "'=") {
		t.Fatalf("a symbol that starts with = must be quoted, got %q", symbol)
	}
	if amount != "-10.000000" {
		t.Fatalf("a negative amount is a number, not a formula, got %q", amount)
	}
}

func TestExportOfTheSameInputGivesTheSameBytes(t *testing.T) {
	txs, store, _ := exportHistory()
	body := okExport(t, demoWallet, txs)
	body.Records = seal(t, [2]string{"sigReceipt:0", "market_value"})

	first := postExport(t, exportServer(t, store), body)
	second := postExport(t, exportServer(t, store), body)

	if !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
		// The clock is the only thing that may differ, and the tests pin it.
		t.Fatal("two exports of the same input differ")
	}
}

func TestExportMethodNamesTheCostBasisInTheMethodology(t *testing.T) {
	txs, store, _ := exportHistory()
	body := okExport(t, demoWallet, txs)
	body.Method = "average_cost"
	files := unzip(t, postExport(t, exportServer(t, store), body))

	if !strings.Contains(string(files["methodology.md"]), "average_cost") || strings.Contains(string(files["methodology.md"]), "fifo:") {
		t.Fatalf("methodology = %s", files["methodology.md"])
	}
}

// recordedDir is the real Devnet history of the demo wallet.
const recordedDir = "../../testdata/devnet-demo"

// TestExportOfTheRecordedDemoWalletPassesTheReplayAndTheLedgerCheck is the
// acceptance test of the package: built from the real Devnet history of the
// demo wallet and its stored bodies, then opened the way a receiver would, in a
// folder of its own, it must replay and its ledger must verify. It skips,
// loudly, while the fixtures are missing.
func TestExportOfTheRecordedDemoWalletPassesTheReplayAndTheLedgerCheck(t *testing.T) {
	pageFiles, err := filepath.Glob(filepath.Join(recordedDir, "pages", "page-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pageFiles) == 0 {
		t.Skip("NOT VERIFIED: no recorded Devnet pages at api/testdata/devnet-demo")
	}
	store, err := solana.OpenFileStore(filepath.Join(recordedDir, "raw"))
	if err != nil {
		t.Fatal(err)
	}
	handler := exportServer(t, store)
	var pages []json.RawMessage
	for _, name := range pageFiles {
		page, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, page)
	}
	body := exportBody{Method: "fifo", Network: solana.NetworkDevnet, Pages: pages, Records: []ledger.Record{}}

	// A first export tells which questions the real history raises; the owner
	// then answers the first one, and the package is built again with it.
	first := unzip(t, postExport(t, handler, body))
	open := rowsOf(t, first["questions.csv"])
	if len(open) < 2 {
		t.Fatal("the recorded history raises no question, so the answers path would go untested")
	}
	body.Records = seal(t, [2]string{open[1][1], "market_value"})
	files := unzip(t, postExport(t, handler, body))

	// Open it in a folder of its own, as the receiver does.
	dir := t.TempDir()
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := manifestOf(t, files)
	if !manifest.EvidenceComplete {
		t.Fatalf("the stored bodies of the recorded history are all there, but raw_missing = %v", manifest.RawMissing)
	}
	extracted, err := solana.OpenFileStore(filepath.Join(dir, "raw"))
	if err != nil {
		t.Fatal(err)
	}
	replayed := 0
	for name := range files {
		if !strings.HasPrefix(name, "pages/") {
			continue
		}
		page, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if report := ReplayPage(context.Background(), page, extracted, events.NewEngine()); report.Outcome() != OutcomeMatches {
			t.Errorf("%s does not replay from the package: %+v", name, report.Findings)
		}
		replayed++
	}
	if replayed != len(pages) {
		t.Fatalf("replayed %d pages of %d", replayed, len(pages))
	}
	records, err := ledger.ReadFile(context.Background(), filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ledger.Verify(records); err != nil || len(records) != 1 {
		t.Fatalf("%d records, verify: %v", len(records), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "raw")); errors.Is(err, fs.ErrNotExist) {
		t.Fatal("no raw folder")
	}
}
