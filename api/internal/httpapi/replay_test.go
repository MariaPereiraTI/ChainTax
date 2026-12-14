package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

const (
	replayCandleFile = "../prices/testdata/solana_ohlc_1796914800.json"
	replayTxFile     = "../events/testdata/payment_sol_synthetic.json"
	// replayBlockTime is 22 minutes and 5 seconds into the recorded candle.
	replayBlockTime = int64(1796912525)
	replayCandleAt  = "/coins/solana/ohlc/range"
)

// replayRig is a real page, written by the real server, with the raw bodies it
// cites stored on disk.
type replayRig struct {
	t          *testing.T
	dir        string
	store      *solana.FileStore
	page       []byte
	txBody     []byte
	txHash     string
	candleBody []byte
	candleHash string
}

func candleParams() map[string]string {
	return map[string]string{"vs_currency": "usd", "interval": "hourly", "precision": "full", "from": "1796911200", "to": "1796914800"}
}

// newReplayRig serves one SOL payment. With priced false the pricer has no
// price, so every claim is no_price.
func newReplayRig(t *testing.T, priced bool) *replayRig {
	t.Helper()
	return newReplayRigOn(t, priced, solana.NetworkDevnet)
}

// newReplayRigOn is newReplayRig on a network. The default rig is devnet; a
// test of mainnet says so.
func newReplayRigOn(t *testing.T, priced bool, network string) *replayRig {
	t.Helper()
	rig := &replayRig{t: t, dir: t.TempDir()}
	store, err := solana.NewFileStore(rig.dir)
	if err != nil {
		t.Fatal(err)
	}
	rig.store = store

	var body map[string]any
	read := func(path string) []byte {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if err := json.Unmarshal(read(replayTxFile), &body); err != nil {
		t.Fatal(err)
	}
	body["blockTime"] = replayBlockTime
	if rig.txBody, err = json.Marshal(body); err != nil {
		t.Fatal(err)
	}
	rig.candleBody = read(replayCandleFile)
	rig.txHash = rig.put(rig.txBody)
	rig.candleHash = rig.put(rig.candleBody)

	var parsed solana.TransactionResult
	if err := json.Unmarshal(rig.txBody, &parsed); err != nil {
		t.Fatal(err)
	}
	blockTime := time.Unix(replayBlockTime, 0).UTC()
	reader := &fakeReader{result: solana.QueryResult{
		Address: mustAddress(t, testOwner),
		Transactions: []solana.TransactionRecord{{
			Signature: parsed.Transaction.Signatures[0], Slot: parsed.Slot, BlockTime: &blockTime,
			RawSHA256: rig.txHash, Transaction: &parsed,
		}},
	}}

	pricer := pricerFunc(func(_ context.Context, mint *string, at *time.Time) prices.Claim {
		if !priced || mint != nil || at == nil {
			return prices.Claim{Reason: prices.ReasonSourceUnavailable}
		}
		quote, err := prices.Requote(rig.candleBody, replayCandleAt, candleParams(), *at, time.Unix(1797000000, 0).UTC())
		if err != nil {
			t.Fatalf("build the claim: %v", err)
		}
		return prices.Claim{Quote: quote}
	})
	handler := newTestServer(t, reader, withPricer(pricer), func(c *Config) { c.Network = network })
	response := get(t, handler, "/v1/wallets/"+testOwner+"/events")
	if response.Code != 200 {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}
	rig.page = response.Body.Bytes()
	return rig
}

func (r *replayRig) put(body []byte) string {
	r.t.Helper()
	hash := solana.SHA256Hex(body)
	if err := r.store.Put(context.Background(), hash, body); err != nil {
		r.t.Fatal(err)
	}
	return hash
}

func (r *replayRig) replay(page []byte) Replay {
	r.t.Helper()
	return ReplayPage(context.Background(), page, r.store, events.NewEngine())
}

// edit changes the saved page the way an attacker with a text editor would.
func edit(t *testing.T, page []byte, change func(page map[string]any)) []byte {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(page, &decoded); err != nil {
		t.Fatal(err)
	}
	change(decoded)
	out, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func object(value any) map[string]any { return value.(map[string]any) }
func list(value any) []any            { return value.([]any) }

func firstTx(page map[string]any) map[string]any { return object(list(page["transactions"])[0]) }
func firstEvent(page map[string]any) map[string]any {
	return object(list(firstTx(page)["events"])[0])
}
func eventPrice(page map[string]any) map[string]any { return object(firstEvent(page)["price"]) }
func feePrice(page map[string]any) map[string]any {
	return object(object(firstTx(page)["fee"])["price"])
}

func requireOutcome(t *testing.T, report Replay, want Outcome, mention string) {
	t.Helper()
	if got := report.Outcome(); got != want {
		t.Fatalf("outcome = %v, want %v; findings: %+v", got, want, report.Findings)
	}
	if mention == "" {
		return
	}
	for _, finding := range report.Findings {
		if strings.Contains(finding.Where+" "+finding.Message, mention) {
			return
		}
	}
	t.Fatalf("no finding mentions %q: %+v", mention, report.Findings)
}

func TestReplayOfAnHonestPageMatches(t *testing.T) {
	rig := newReplayRig(t, true)

	report := rig.replay(rig.page)

	requireOutcome(t, report, OutcomeMatches, "")
	if len(report.Findings) != 0 {
		t.Fatalf("findings = %+v", report.Findings)
	}
	if report.Transactions != 1 || report.Events != 1 || report.PricesRebuilt != 2 || report.NoPrice != 0 || report.PricesNotRebuilt != 0 {
		t.Fatalf("counts = %+v", report)
	}
}

func TestReplayOfAPageWithoutPricesMatches(t *testing.T) {
	rig := newReplayRig(t, false)

	report := rig.replay(rig.page)

	requireOutcome(t, report, OutcomeMatches, "")
	if report.NoPrice != 2 || report.PricesRebuilt != 0 {
		t.Fatalf("counts = %+v", report)
	}
}

func TestReplayGivesTheSameReportEveryTime(t *testing.T) {
	rig := newReplayRig(t, true)
	tampered := edit(t, rig.page, func(p map[string]any) { firstEvent(p)["amount"] = "0.2" })

	first, second := rig.replay(tampered), rig.replay(tampered)

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("the report changed between runs:\n%+v\n%+v", first, second)
	}
	if !reflect.DeepEqual(rig.replay(rig.page), rig.replay(rig.page)) {
		t.Fatal("the honest report changed between runs")
	}
}

func TestReplayCatchesAnEditedPage(t *testing.T) {
	rig := newReplayRig(t, true)
	cases := []struct {
		name    string
		change  func(page map[string]any)
		mention string
	}{
		{"event amount", func(p map[string]any) { firstEvent(p)["amount"] = "0.2" }, "amount"},
		{"event direction", func(p map[string]any) { firstEvent(p)["direction"] = "in" }, "direction"},
		{"event counted in totals", func(p map[string]any) { firstEvent(p)["in_totals"] = false }, "in_totals"},
		{"event excluded with a reason", func(p map[string]any) { firstEvent(p)["excluded_reason"] = "liquidity" }, "excluded_reason"},
		{"event removed", func(p map[string]any) { firstTx(p)["events"] = []any{} }, "events"},
		{"fee amount", func(p map[string]any) { object(firstTx(p)["fee"])["amount"] = "0.000001" }, "fee"},
		{"fee removed", func(p map[string]any) { firstTx(p)["fee"] = nil }, "fee"},
		{"kind", func(p map[string]any) { firstTx(p)["kind"] = "swap" }, "kind"},
		{"slot", func(p map[string]any) { firstTx(p)["slot"] = 99999 }, "slot"},
		{"signature", func(p map[string]any) { firstTx(p)["signature"] = "other" }, "signature"},
		{"succeeded", func(p map[string]any) { firstTx(p)["succeeded"] = false }, "succeeded"},
		{"block time", func(p map[string]any) { firstTx(p)["block_time"] = "2026-12-10T14:00:00Z" }, "block_time"},
		{"page start", func(p map[string]any) { object(p["page"])["from"] = "2020-01-01T00:00:00Z" }, "page.from"},
		{"page end", func(p map[string]any) { object(p["page"])["to"] = nil }, "page.to"},
		{"network", func(p map[string]any) { p["network"] = "mainnet-beta" }, "network"},
		{"price point", func(p map[string]any) { eventPrice(p)["point_usd"] = "70" }, "point_usd"},
		{"price low", func(p map[string]any) { eventPrice(p)["lo_usd"] = "1" }, "lo_usd"},
		{"price high", func(p map[string]any) { eventPrice(p)["hi_usd"] = "999" }, "hi_usd"},
		{"price value", func(p map[string]any) { object(eventPrice(p)["value_usd"])["point"] = "1000.000000" }, "value_usd"},
		{"fee price value", func(p map[string]any) { object(feePrice(p)["value_usd"])["hi"] = "5.000000" }, "value_usd"},
		{"price distance", func(p map[string]any) { eventPrice(p)["distance_seconds"] = 1 }, "distance_seconds"},
		{"price request", func(p map[string]any) { object(object(eventPrice(p)["source"])["params"])["precision"] = "2" }, "price"},
		{"price pointing at another body", func(p map[string]any) { eventPrice(p)["raw_hash"] = rig.txHash }, "price"},
		{"price from another coin's candle", func(p map[string]any) {
			object(eventPrice(p)["source"])["endpoint"] = "/coins/bitcoin/ohlc/range"
		}, "another coin"},
		{"price without a hash", func(p map[string]any) { eventPrice(p)["raw_hash"] = nil }, "price"},
		{"price without a request", func(p map[string]any) { eventPrice(p)["source"] = nil }, "price"},
		{"price without a time", func(p map[string]any) { eventPrice(p)["queried_at"] = nil }, "price"},
		{"price level invented", func(p map[string]any) { eventPrice(p)["proof_level"] = "proven" }, "proof_level"},
		{"transaction body hash emptied", func(p map[string]any) { firstTx(p)["raw_hash"] = "" }, "raw_hash"},
		{"transaction body hash is a path", func(p map[string]any) { firstTx(p)["raw_hash"] = "../../etc/passwd" }, "raw_hash"},
		{"wallet that is not in the transaction", func(p map[string]any) { p["address"] = "11111111111111111111111111111111" }, "does not touch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := rig.replay(edit(t, rig.page, tc.change))
			requireOutcome(t, report, OutcomeDiverges, tc.mention)
		})
	}
}

func TestReplayCatchesAForgedNoPriceClaim(t *testing.T) {
	rig := newReplayRig(t, false)
	cases := []struct {
		name   string
		change func(page map[string]any)
	}{
		{"a price on a claim that says there is none", func(p map[string]any) { eventPrice(p)["point_usd"] = "60" }},
		{"a hash on a claim that says there is none", func(p map[string]any) { eventPrice(p)["raw_hash"] = "abc" }},
		{"a reason nobody defined", func(p map[string]any) { eventPrice(p)["reason"] = "because" }},
		{"no reason at all", func(p map[string]any) { eventPrice(p)["reason"] = nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireOutcome(t, rig.replay(edit(t, rig.page, tc.change)), OutcomeDiverges, "price")
		})
	}
}

func TestReplayCatchesAChangedBodyOnDisk(t *testing.T) {
	t.Run("the transaction", func(t *testing.T) {
		rig := newReplayRig(t, true)
		path := filepath.Join(rig.dir, rig.txHash+".json")
		if err := os.WriteFile(path, append(rig.txBody, ' '), 0o600); err != nil {
			t.Fatal(err)
		}
		requireOutcome(t, rig.replay(rig.page), OutcomeDiverges, "does not match its hash")
	})
	t.Run("a candle with other prices under the same name", func(t *testing.T) {
		rig := newReplayRig(t, true)
		other := []byte(`[[1796914800000,1,2,0.5,1]]`)
		if err := os.WriteFile(filepath.Join(rig.dir, rig.candleHash+".json"), other, 0o600); err != nil {
			t.Fatal(err)
		}
		requireOutcome(t, rig.replay(rig.page), OutcomeDiverges, "does not match its hash")
	})
	t.Run("a page that cites a body that says the transaction is unavailable", func(t *testing.T) {
		rig := newReplayRig(t, true)
		nullHash := rig.put([]byte("null"))
		page := edit(t, rig.page, func(p map[string]any) { firstTx(p)["raw_hash"] = nullHash })
		requireOutcome(t, rig.replay(page), OutcomeDiverges, "unavailable")
	})
	t.Run("a page that cites a body that is not a transaction", func(t *testing.T) {
		rig := newReplayRig(t, true)
		page := edit(t, rig.page, func(p map[string]any) { firstTx(p)["raw_hash"] = rig.candleHash })
		requireOutcome(t, rig.replay(page), OutcomeDiverges, "transaction")
	})
}

func TestReplayCannotVerifyWhatIsMissing(t *testing.T) {
	t.Run("the transaction body is gone", func(t *testing.T) {
		rig := newReplayRig(t, true)
		if err := os.Remove(filepath.Join(rig.dir, rig.txHash+".json")); err != nil {
			t.Fatal(err)
		}
		requireOutcome(t, rig.replay(rig.page), OutcomeUnverifiable, "missing")
	})
	t.Run("the price body is gone", func(t *testing.T) {
		rig := newReplayRig(t, true)
		if err := os.Remove(filepath.Join(rig.dir, rig.candleHash+".json")); err != nil {
			t.Fatal(err)
		}
		requireOutcome(t, rig.replay(rig.page), OutcomeUnverifiable, "missing")
	})
	t.Run("a gone body never hides an edit", func(t *testing.T) {
		rig := newReplayRig(t, true)
		if err := os.Remove(filepath.Join(rig.dir, rig.candleHash+".json")); err != nil {
			t.Fatal(err)
		}
		page := edit(t, rig.page, func(p map[string]any) { firstEvent(p)["amount"] = "0.2" })
		requireOutcome(t, rig.replay(page), OutcomeDiverges, "amount")
	})
	t.Run("a price from pools is not rebuilt, and is said", func(t *testing.T) {
		rig := newReplayRig(t, true)
		page := edit(t, rig.page, func(p map[string]any) {
			eventPrice(p)["basis"] = "pools"
			eventPrice(p)["pools"] = []any{}
		})
		report := rig.replay(page)
		requireOutcome(t, report, OutcomeUnverifiable, "pools")
		if report.PricesNotRebuilt != 1 || report.PricesRebuilt != 1 {
			t.Fatalf("counts = %+v", report)
		}
	})
	t.Run("a cancelled run says nothing is proven", func(t *testing.T) {
		rig := newReplayRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		report := ReplayPage(ctx, rig.page, rig.store, events.NewEngine())
		requireOutcome(t, report, OutcomeUnverifiable, "")
	})
}

func TestReplayRefusesInputItCannotRead(t *testing.T) {
	rig := newReplayRig(t, true)
	cases := map[string][]byte{
		"empty":                             nil,
		"not json":                          []byte("<html>"),
		"a list":                            []byte(`[]`),
		"a field of another version":        edit(t, rig.page, func(p map[string]any) { p["added_later"] = 1 }),
		"two documents":                     append(append([]byte{}, rig.page...), []byte(`{}`)...),
		"an address that is not an address": edit(t, rig.page, func(p map[string]any) { p["address"] = "not base58 0OIl" }),
	}
	for name, page := range cases {
		t.Run(name, func(t *testing.T) {
			requireOutcome(t, rig.replay(page), OutcomeUnverifiable, "")
		})
	}
}

func TestReplayOutranksUnverifiable(t *testing.T) {
	rig := newReplayRig(t, true)
	if err := os.Remove(filepath.Join(rig.dir, rig.candleHash+".json")); err != nil {
		t.Fatal(err)
	}
	// The price body is gone (unverifiable) and the transaction is edited (diverges).
	page := edit(t, rig.page, func(p map[string]any) { firstTx(p)["kind"] = "swap" })

	report := rig.replay(page)

	requireOutcome(t, report, OutcomeDiverges, "kind")
	hasUnverifiable := false
	for _, finding := range report.Findings {
		hasUnverifiable = hasUnverifiable || finding.Outcome == OutcomeUnverifiable
	}
	if !hasUnverifiable {
		t.Fatalf("the missing body must still be reported: %+v", report.Findings)
	}
}

// The report may be pasted into an issue, so it never carries a wallet address
// in full, whatever went wrong.
func TestReplayReportNeverCarriesTheFullWallet(t *testing.T) {
	rig := newReplayRig(t, true)
	pages := [][]byte{
		rig.page,
		edit(t, rig.page, func(p map[string]any) { firstEvent(p)["amount"] = "0.2" }),
		edit(t, rig.page, func(p map[string]any) { p["address"] = "11111111111111111111111111111111" }),
	}
	for _, page := range pages {
		report := rig.replay(page)
		for _, finding := range report.Findings {
			for _, text := range []string{finding.Where, finding.Message} {
				if strings.Contains(text, testOwner) || strings.Contains(text, "11111111111111111111111111111111") {
					t.Fatalf("a finding carries a full address: %+v", finding)
				}
			}
		}
	}
}

func TestReplayWorksOnTheFindingsOfEveryTransactionOfAPage(t *testing.T) {
	rig := newReplayRig(t, true)
	page := edit(t, rig.page, func(p map[string]any) {
		second := edit(t, rig.page, func(q map[string]any) {})
		var copyOf map[string]any
		if err := json.Unmarshal(second, &copyOf); err != nil {
			t.Fatal(err)
		}
		tx := firstTx(copyOf)
		tx["kind"] = "swap"
		p["transactions"] = append(list(p["transactions"]), tx)
	})

	report := rig.replay(page)

	requireOutcome(t, report, OutcomeDiverges, "transaction 2")
	for _, finding := range report.Findings {
		if strings.Contains(finding.Where, "transaction 1") {
			t.Fatalf("the honest first transaction was blamed: %+v", finding)
		}
	}
	if report.Transactions != 2 {
		t.Fatalf("transactions = %d", report.Transactions)
	}
}
