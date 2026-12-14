package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/events"
	"chaintax/api/internal/ledger"
	"chaintax/api/internal/questions"
	"chaintax/api/internal/solana"
)

const tokenMint = "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263"

func stringPointer(value string) *string { return &value }

var (
	solAsset   = events.Asset{Kind: "native", Symbol: stringPointer("SOL"), Decimals: 9}
	usdcAsset  = events.Asset{Kind: "token", Mint: stringPointer("EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v"), Symbol: stringPointer("USDC"), Decimals: 6}
	tokenAsset = events.Asset{Kind: "token", Mint: stringPointer(tokenMint), Decimals: 6}
)

func hourAt(hours int) *time.Time {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(hours) * time.Hour)
	return &at
}

// quote is a reference claim with a unit price range.
func quote(lo, hi string) priceClaim {
	return priceClaim{ProofLevel: "reference", LoUSD: stringPointer(lo), HiUSD: stringPointer(hi), PointUSD: stringPointer(lo)}
}

func noQuote() priceClaim {
	return priceClaim{ProofLevel: "no_price", Reason: stringPointer("unsupported_asset")}
}

func leg(id, direction string, asset events.Asset, amount string, price priceClaim) eventResponse {
	return eventResponse{ID: id, Direction: direction, Asset: asset, Amount: amount, InTotals: true, Price: price}
}

func transaction(signature, kind string, hours int, legs ...eventResponse) transactionResponse {
	return transactionResponse{Signature: signature, Slot: uint64(hours), BlockTime: hourAt(hours), Succeeded: true, Kind: kind, Events: legs}
}

// history is the example of docs/questions.md in FIFO: 10 units received
// (market 1 to 1.2), 5 bought at 2 and 12 sold at 3. The gain is [20, 32]
// while the receipt is open, [20, 22] if it was paid for and 32 if it was free.
// Only the token's leg of each trade is listed: the other leg is another asset,
// whose own lots this example does not build.
func history() []transactionResponse {
	return []transactionResponse{
		transaction("sigReceipt", "receipt", 1,
			leg("sigReceipt:0", "in", tokenAsset, "10.000000", quote("1", "1.2"))),
		transaction("sigBuy", "swap", 2,
			leg("sigBuy:0", "in", tokenAsset, "5.000000", quote("2", "2"))),
		transaction("sigSell", "swap", 3,
			leg("sigSell:0", "out", tokenAsset, "12.000000", quote("3", "3"))),
	}
}

// gainIs compares a range with the expected one as numbers, because the API
// keeps six fraction digits.
func gainIs(t *testing.T, got *struct {
	Lo string `json:"lo"`
	Hi string `json:"hi"`
}, lo, hi string) {
	t.Helper()
	if got == nil {
		t.Fatalf("gain is null, want [%s, %s]", lo, hi)
	}
	for _, pair := range [][2]string{{got.Lo, lo}, {got.Hi, hi}} {
		have, err := decimal.Parse(pair[0])
		if err != nil {
			t.Fatal(err)
		}
		want, err := decimal.Parse(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if !have.Equal(want) {
			t.Fatalf("gain = [%s, %s], want [%s, %s]", got.Lo, got.Hi, lo, hi)
		}
	}
}

// seal builds a chain of answers the way the device does, one record after
// the other.
func seal(t *testing.T, answers ...[2]string) []ledger.Record {
	t.Helper()
	var records []ledger.Record
	prev := ledger.GenesisHash
	for _, answer := range answers {
		draft, err := questions.AnswerDraft(prev, answer[0], answer[1], time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		record, err := ledger.Seal(prev, draft)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
		prev = record.RecordHash
	}
	return records
}

func postCosting(t *testing.T, handler http.Handler, body any) *httptest.ResponseRecorder {
	t.Helper()
	if typed, ok := body.(costingBody); ok && typed.Network == "" {
		typed.Network = solana.NetworkDevnet
		body = typed
	}
	encoded, ok := body.([]byte)
	if !ok {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/costing", bytes.NewReader(encoded))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

type costingBody struct {
	Method string `json:"method"`
	// Network defaults to devnet in postCosting; a test that wants none or
	// another sends raw bytes or names it.
	Network      string                `json:"network"`
	Transactions []transactionResponse `json:"transactions"`
	Records      []ledger.Record       `json:"records,omitempty"`
}

type costingReply struct {
	Method string `json:"method"`
	Total  struct {
		Gain *struct {
			Lo string `json:"lo"`
			Hi string `json:"hi"`
		} `json:"gain"`
		Sales    int      `json:"sales"`
		Known    int      `json:"known"`
		Unknown  []string `json:"unknown"`
		Complete bool     `json:"complete"`
	} `json:"total"`
	Assets []struct {
		Asset  string `json:"asset"`
		Symbol string `json:"symbol"`
		Ledger struct {
			Sales []struct {
				ID   string `json:"id"`
				Gain *struct {
					Lo string `json:"lo"`
					Hi string `json:"hi"`
				} `json:"gain"`
				Reason string `json:"reason"`
			} `json:"sales"`
		} `json:"ledger"`
	} `json:"assets"`
	Questions []struct {
		ID      string  `json:"id"`
		EventID string  `json:"event_id"`
		Asset   string  `json:"asset"`
		State   string  `json:"state"`
		Answer  string  `json:"answer"`
		VOI     *string `json:"voi"`
	} `json:"questions"`
	Skipped []struct {
		EventID string `json:"event_id"`
		Reason  string `json:"reason"`
	} `json:"skipped"`
	Events int `json:"events"`
}

func decodeCosting(t *testing.T, recorder *httptest.ResponseRecorder) costingReply {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var reply costingReply
	if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
		t.Fatalf("decode: %v: %s", err, recorder.Body.String())
	}
	return reply
}

func costingServer(t *testing.T) http.Handler {
	t.Helper()
	return newTestServer(t, &fakeReader{})
}

func TestCostingOpenQuestionGivesARangeAndAQueue(t *testing.T) {
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: history()}))

	gainIs(t, reply.Total.Gain, "20", "32")
	if !reply.Total.Complete || reply.Total.Sales != 1 || reply.Total.Known != 1 {
		t.Fatalf("total = %+v", reply.Total)
	}
	if len(reply.Questions) != 1 {
		t.Fatalf("questions = %+v", reply.Questions)
	}
	question := reply.Questions[0]
	if question.ID != "q:sigReceipt:0" || question.State != "open" || question.Asset != tokenMint {
		t.Fatalf("question = %+v", question)
	}
	if question.VOI == nil {
		t.Fatal("voi is null, want 10 (12 wide now, 2 if paid for)")
	}
	voi, err := decimal.Parse(*question.VOI)
	ten, _ := decimal.Parse("10")
	if err != nil || !voi.Equal(ten) {
		t.Fatalf("voi = %s, want 10 (12 wide now, 2 if paid for)", *question.VOI)
	}
}

func TestCostingAnAnswerNarrowsTheRange(t *testing.T) {
	cases := map[string]struct{ lo, hi string }{
		questions.NoCost:      {"32", "32"},
		questions.MarketValue: {"20", "22"},
		questions.DontKnow:    {"20", "32"},
	}
	for answer, want := range cases {
		t.Run(answer, func(t *testing.T) {
			body := costingBody{Method: "fifo", Transactions: history(), Records: seal(t, [2]string{"sigReceipt:0", answer})}
			reply := decodeCosting(t, postCosting(t, costingServer(t), body))
			gainIs(t, reply.Total.Gain, want.lo, want.hi)
			state := "answered"
			if answer == questions.DontKnow {
				state = "dont_know"
			}
			if reply.Questions[0].State != state {
				t.Fatalf("question = %+v", reply.Questions[0])
			}
		})
	}
}

func TestCostingLaterAnswerReplacesTheEarlierOne(t *testing.T) {
	records := seal(t, [2]string{"sigReceipt:0", questions.MarketValue}, [2]string{"sigReceipt:0", questions.NoCost})
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: history(), Records: records}))
	gainIs(t, reply.Total.Gain, "32", "32")
	if reply.Questions[0].Answer != questions.NoCost {
		t.Fatalf("question = %+v", reply.Questions[0])
	}
}

func TestCostingBothMethodsRun(t *testing.T) {
	for _, method := range []string{"fifo", "average_cost"} {
		reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: method, Transactions: history()}))
		if reply.Method != method || reply.Total.Gain == nil {
			t.Fatalf("%s: %+v", method, reply)
		}
	}
}

func TestCostingTheCostOfASaleNeverComesFromAnotherAsset(t *testing.T) {
	// Selling SOL says nothing about the token: the sale of SOL has no lot.
	transactions := []transactionResponse{
		transaction("sigSellSol", "swap", 1,
			leg("sigSellSol:0", "out", solAsset, "1.000000000", quote("100", "110")),
			leg("sigSellSol:1", "in", usdcAsset, "100.000000", quote("1", "1"))),
	}
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: transactions}))
	var sol *struct {
		ID   string `json:"id"`
		Gain *struct {
			Lo string `json:"lo"`
			Hi string `json:"hi"`
		} `json:"gain"`
		Reason string `json:"reason"`
	}
	for i := range reply.Assets {
		if reply.Assets[i].Symbol == "SOL" && len(reply.Assets[i].Ledger.Sales) == 1 {
			sol = &reply.Assets[i].Ledger.Sales[0]
		}
	}
	if sol == nil || sol.Gain != nil || sol.Reason != "insufficient_lots" {
		t.Fatalf("the sale of SOL = %+v", sol)
	}
	if reply.Total.Complete || len(reply.Total.Unknown) != 1 || reply.Total.Unknown[0] != "sigSellSol:0" {
		t.Fatalf("total = %+v", reply.Total)
	}
}

func TestCostingLeavesOutWhatIsNotInTheTotals(t *testing.T) {
	excluded := leg("sigRent:0", "out", solAsset, "0.002039280", quote("100", "110"))
	excluded.InTotals = false
	excluded.ExcludedReason = stringPointer("account_rent")
	unclassified := transaction("sigOdd", "unclassified", 4,
		eventResponse{ID: "sigOdd:0", Direction: "in", Asset: tokenAsset, Amount: "9.000000", InTotals: false, ExcludedReason: stringPointer("unclassified"), Price: quote("1", "1")})
	transactions := append(history(), transaction("sigRent", "fee", 4, excluded), unclassified)

	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: transactions}))
	gainIs(t, reply.Total.Gain, "20", "32")
	if len(reply.Questions) != 1 {
		t.Fatalf("an excluded event changed the queue: %+v", reply.Questions)
	}
	if reply.Events != 3 {
		t.Fatalf("events counted = %d, want the 3 that are in the totals", reply.Events)
	}
}

func TestCostingAnEventWithoutATimeIsReportedNotGuessed(t *testing.T) {
	transactions := history()
	transactions[1].BlockTime = nil
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: transactions}))
	if len(reply.Skipped) != 1 || reply.Skipped[0].EventID != "sigBuy:0" || reply.Skipped[0].Reason != "missing_block_time" {
		t.Fatalf("skipped = %+v", reply.Skipped)
	}
}

func TestCostingAReceiptWithoutAPriceIsStillAsked(t *testing.T) {
	transactions := history()
	transactions[0].Events[0].Price = noQuote()
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: transactions}))
	if len(reply.Questions) != 1 || reply.Questions[0].VOI != nil {
		t.Fatalf("questions = %+v", reply.Questions)
	}
}

func TestCostingFeesAreNotModelled(t *testing.T) {
	transactions := history()
	transactions[2].Fee = &feeResponse{PaidByOwner: true, Amount: "0.000005000", Price: quote("100", "110")}
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: transactions}))
	gainIs(t, reply.Total.Gain, "20", "32")
	if reply.Total.Sales != 1 || len(reply.Assets) != 1 {
		t.Fatalf("a fee changed the result: %+v", reply)
	}
}

func TestCostingRefusesWhatItCannotUse(t *testing.T) {
	broken := history()
	broken[0].Events[0].Price = quote("2", "1")
	duplicated := append(history(), history()[0])
	chain := seal(t, [2]string{"sigReceipt:0", questions.NoCost})
	chain[0].Payload = json.RawMessage(`{"event_id":"sigReceipt:0","question_id":"q:sigReceipt:0","value":"market_value"}`)

	cases := map[string]struct {
		body any
		code string
	}{
		"no method":                    {costingBody{Transactions: history()}, "invalid_request"},
		"unknown method":               {costingBody{Method: "lifo", Transactions: history()}, "invalid_request"},
		"not json":                     {[]byte("nope"), "invalid_request"},
		"no network":                   {[]byte(`{"method":"fifo","transactions":[]}`), "invalid_request"},
		"unknown field":                {[]byte(`{"method":"fifo","network":"devnet","transactions":[],"extra":1}`), "invalid_request"},
		"an inverted price range":      {costingBody{Method: "fifo", Transactions: broken}, "invalid_request"},
		"the same event twice":         {costingBody{Method: "fifo", Transactions: duplicated}, "invalid_request"},
		"an edited answer record":      {costingBody{Method: "fifo", Transactions: history(), Records: chain}, "invalid_ledger"},
		"an amount that is no decimal": {costingBody{Method: "fifo", Transactions: []transactionResponse{transaction("s", "receipt", 1, leg("s:0", "in", tokenAsset, "ten", quote("1", "1")))}}, "invalid_request"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			recorder := postCosting(t, costingServer(t), tc.body)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			if code, _ := decodeError(t, recorder); code != tc.code {
				t.Fatalf("code = %q, want %q", code, tc.code)
			}
		})
	}
}

func TestCostingBoundsWhatItReads(t *testing.T) {
	many := make([]transactionResponse, maxCostingTransactions+1)
	for i := range many {
		many[i] = transaction("s", "receipt", 1)
	}
	if recorder := postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: many}); recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
	big := []byte(`{"method":"fifo","network":"devnet","transactions":[],"pad":"` + strings.Repeat("x", maxCostingBody) + `"}`)
	if recorder := postCosting(t, costingServer(t), big); recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestCostingOnlyAcceptsPost(t *testing.T) {
	recorder := get(t, costingServer(t), "/v1/costing")
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("status = %d, allow = %q", recorder.Code, recorder.Header().Get("Allow"))
	}
}

func TestCostingAnEmptyHistoryIsAnEmptyResult(t *testing.T) {
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: []transactionResponse{}}))
	if reply.Total.Gain != nil || reply.Total.Sales != 0 || !reply.Total.Complete || len(reply.Questions) != 0 {
		t.Fatalf("reply = %+v", reply)
	}
}

func TestCostingNeverReturnsNullLists(t *testing.T) {
	recorder := postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: []transactionResponse{}})
	for _, field := range []string{`"assets":[]`, `"questions":[]`, `"skipped":[]`} {
		if !strings.Contains(recorder.Body.String(), field) {
			t.Fatalf("%s is missing from %s", field, recorder.Body.String())
		}
	}
}

func TestCostingTotalsAddUpAcrossAssetsInAFixedOrder(t *testing.T) {
	other := events.Asset{Kind: "token", Mint: stringPointer("So11111111111111111111111111111111111111112"), Decimals: 9}
	transactions := []transactionResponse{
		transaction("sigA", "swap", 1, leg("sigA:0", "in", tokenAsset, "1.000000", quote("2", "2"))),
		transaction("sigB", "swap", 2, leg("sigB:0", "in", other, "2.000000000", quote("5", "5"))),
		transaction("sigC", "swap", 3, leg("sigC:0", "out", tokenAsset, "1.000000", quote("3", "3"))),
		transaction("sigD", "swap", 4, leg("sigD:0", "out", other, "2.000000000", quote("6", "6"))),
	}
	// Map order is random, so one run could be sorted by luck.
	for run := 0; run < 30; run++ {
		reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: transactions}))

		gainIs(t, reply.Total.Gain, "3", "3")
		if reply.Total.Sales != 2 || reply.Total.Known != 2 || !reply.Total.Complete || len(reply.Total.Unknown) != 0 {
			t.Fatalf("total = %+v", reply.Total)
		}
		if len(reply.Assets) != 2 || reply.Assets[0].Asset > reply.Assets[1].Asset {
			t.Fatalf("assets are not in a fixed order: %+v", reply.Assets)
		}
	}
}

func TestCostingAClaimWithoutAReferenceIsNotAPrice(t *testing.T) {
	transactions := history()
	stray := quote("2", "2")
	stray.ProofLevel = "no_price"
	transactions[1].Events[0].Price = stray
	reply := decodeCosting(t, postCosting(t, costingServer(t), costingBody{Method: "fifo", Transactions: transactions}))
	// The 5 bought units are unpriced; 12 sold take the receipt's 10 first and
	// then those 5, so the sale has no known cost.
	if reply.Total.Gain != nil || reply.Total.Complete {
		t.Fatalf("a no_price claim was used as a price: %+v", reply.Total)
	}
}

func TestCostingTheSameRequestGivesTheSameBody(t *testing.T) {
	body := costingBody{Method: "average_cost", Transactions: history(), Records: seal(t, [2]string{"sigReceipt:0", questions.DontKnow})}
	first := postCosting(t, costingServer(t), body).Body.String()
	for i := 0; i < 5; i++ {
		if again := postCosting(t, costingServer(t), body).Body.String(); again != first {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, again)
		}
	}
}

// A server reads one network, and the pages it priced say which. Costing pages
// of another network would mix data that must never be mixed, with no sign of
// it in the numbers.
func TestCostingRefusesPagesOfAnotherNetwork(t *testing.T) {
	for _, network := range []string{solana.NetworkMainnet, "testnet"} {
		recorder := postCosting(t, costingServer(t), costingBody{Method: "fifo", Network: network, Transactions: history()})
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, body = %s", network, recorder.Code, recorder.Body.String())
		}
		if code, _ := decodeError(t, recorder); code != codeWrongNetwork {
			t.Fatalf("%s: code = %q, want %q", network, code, codeWrongNetwork)
		}
	}
	if recorder := postCosting(t, costingServer(t), costingBody{Method: "fifo", Network: solana.NetworkDevnet, Transactions: history()}); recorder.Code != http.StatusOK {
		t.Fatalf("own network: status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestCostingOnAMainnetServerNeedsMainnetPages(t *testing.T) {
	handler := newTestServer(t, &fakeReader{}, onNetwork(solana.NetworkMainnet))
	if recorder := postCosting(t, handler, costingBody{Method: "fifo", Network: solana.NetworkDevnet, Transactions: history()}); recorder.Code != http.StatusBadRequest {
		t.Fatalf("devnet pages on a mainnet server: status = %d", recorder.Code)
	}
	if recorder := postCosting(t, handler, costingBody{Method: "fifo", Network: solana.NetworkMainnet, Transactions: history()}); recorder.Code != http.StatusOK {
		t.Fatalf("mainnet pages on a mainnet server: status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}
