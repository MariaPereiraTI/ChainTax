package costing

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"chaintax/api/internal/decimal"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func d(t testing.TB, literal string) decimal.Decimal {
	t.Helper()
	value, err := decimal.Parse(literal)
	if err != nil {
		t.Fatalf("parse %q: %v", literal, err)
	}
	return value
}

func iv(t testing.TB, lo, hi string) *Interval {
	t.Helper()
	return &Interval{Lo: d(t, lo), Hi: d(t, hi)}
}

func at(seconds int) time.Time { return t0.Add(time.Duration(seconds) * time.Second) }

func buy(t testing.TB, id string, seconds int, quantity string, price *Interval) Movement {
	t.Helper()
	return Movement{ID: id, At: at(seconds), Direction: In, Quantity: d(t, quantity), UnitPrice: price}
}

func sell(t testing.TB, id string, seconds int, quantity string, price *Interval) Movement {
	t.Helper()
	return Movement{ID: id, At: at(seconds), Direction: Out, Quantity: d(t, quantity), UnitPrice: price}
}

func requireInterval(t *testing.T, name string, got *Interval, lo, hi string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is unknown, want [%s, %s]", name, lo, hi)
	}
	if !got.Lo.Equal(d(t, lo)) || !got.Hi.Equal(d(t, hi)) {
		t.Fatalf("%s = [%s, %s], want [%s, %s]", name, got.Lo, got.Hi, lo, hi)
	}
}

func requireDecimal(t *testing.T, name string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(t, want)) {
		t.Fatalf("%s = %s, want %s", name, got, want)
	}
}

func run(t *testing.T, method Method, movements ...Movement) Ledger {
	t.Helper()
	ledger, err := Run(method, movements)
	if err != nil {
		t.Fatalf("Run(%s): %v", method, err)
	}
	return ledger
}

// The worked example of the README: two buys, one sale that spans both lots.
func twoBuysOneSale(t *testing.T) []Movement {
	return []Movement{
		buy(t, "b1", 10, "10", iv(t, "1.00", "1.10")),
		buy(t, "b2", 20, "10", iv(t, "2.00", "2.20")),
		sell(t, "s1", 30, "15", iv(t, "3.00", "3.30")),
	}
}

func TestIntervalArithmetic(t *testing.T) {
	a, b := Interval{d(t, "1"), d(t, "3")}, Interval{d(t, "0.5"), d(t, "0.75")}

	sum := a.Add(b)
	requireInterval(t, "sum", &sum, "1.5", "3.75")
	// [a,b] - [c,d] = [a-d, b-c]: the worst case on each side.
	difference := a.Sub(b)
	requireInterval(t, "difference", &difference, "0.25", "2.5")
	requireDecimal(t, "width", a.Width(), "2")
	if !a.Contains(d(t, "1")) || !a.Contains(d(t, "3")) || a.Contains(d(t, "3.000001")) || a.Contains(d(t, "0.9")) {
		t.Fatal("Contains must include both ends and nothing outside")
	}
}

func TestScaleRoundsOutwardToSixDecimals(t *testing.T) {
	// 3 x 0.3333333333 = 0.9999999999; 3 x 0.3333333334 = 1.0000000002.
	price := Interval{d(t, "0.3333333333"), d(t, "0.3333333334")}

	scaled, err := price.Scale(d(t, "3"))
	if err != nil {
		t.Fatal(err)
	}

	requireInterval(t, "scaled", &scaled, "0.999999", "1.000001")
}

func TestScaleHandlesAmountsAndPricesThatDoNotFitOneDecimal(t *testing.T) {
	// 18 digits of amount times 24 digits of price needs 42 fraction digits.
	price := Interval{d(t, "0.000000000000000000000001"), d(t, "0.000000000000000000000002")}

	scaled, err := price.Scale(d(t, "1.000000000000000001"))
	if err != nil {
		t.Fatal(err)
	}

	requireInterval(t, "scaled", &scaled, "0", "0.000001")
}

func TestFIFOSaleSpanningTwoLots(t *testing.T) {
	ledger := run(t, FIFO, twoBuysOneSale(t)...)

	sale := ledger.Sales[0]
	requireInterval(t, "proceeds", sale.Proceeds, "45", "49.5")
	// 10 x [1, 1.1] + 5 x [2, 2.2] = [20, 22]
	requireInterval(t, "cost", sale.Cost, "20", "22")
	// [45 - 22, 49.5 - 20]
	requireInterval(t, "gain", sale.Gain, "23", "29.5")
	if sale.Reason != "" || !sale.Shortfall.IsZero() {
		t.Fatalf("reason = %q shortfall = %s, want a clean sale", sale.Reason, sale.Shortfall)
	}
	if len(sale.Allocations) != 2 || sale.Allocations[0].LotID != "b1" || sale.Allocations[1].LotID != "b2" {
		t.Fatalf("allocations = %+v, want b1 then b2", sale.Allocations)
	}
	requireDecimal(t, "from b1", sale.Allocations[0].Quantity, "10")
	requireDecimal(t, "from b2", sale.Allocations[1].Quantity, "5")
	requireInterval(t, "cost of the slice from b2", sale.Allocations[1].Cost, "10", "11")

	if len(ledger.Remaining) != 1 || ledger.Remaining[0].ID != "b2" {
		t.Fatalf("remaining = %+v, want only b2", ledger.Remaining)
	}
	requireDecimal(t, "remaining of b2", ledger.Remaining[0].Remaining, "5")
	requireInterval(t, "total", ledger.Total.Gain, "23", "29.5")
	if !ledger.Total.Complete || ledger.Total.Known != 1 || ledger.Total.Sales != 1 {
		t.Fatalf("total = %+v", ledger.Total)
	}
}

func TestAverageCostSaleSpanningTwoLots(t *testing.T) {
	ledger := run(t, AverageCost, twoBuysOneSale(t)...)

	sale := ledger.Sales[0]
	requireInterval(t, "proceeds", sale.Proceeds, "45", "49.5")
	// The pool holds 20 units costing [30, 33]; 15 of them cost [22.5, 24.75].
	requireInterval(t, "cost", sale.Cost, "22.5", "24.75")
	requireInterval(t, "gain", sale.Gain, "20.25", "27")
	if ledger.Pool == nil {
		t.Fatal("average cost keeps a pool")
	}
	requireDecimal(t, "pool quantity", ledger.Pool.Quantity, "5")
	requireInterval(t, "pool cost", ledger.Pool.Cost, "7.5", "8.25")
	if len(ledger.Remaining) != 0 {
		t.Fatalf("average cost has no lots, got %+v", ledger.Remaining)
	}
}

func TestTheTwoMethodsShowTheSensitivityAsAFact(t *testing.T) {
	fifo := run(t, FIFO, twoBuysOneSale(t)...)
	average := run(t, AverageCost, twoBuysOneSale(t)...)

	// Same proceeds and same quantity left; only the cost differs.
	requireInterval(t, "fifo proceeds", fifo.Sales[0].Proceeds, "45", "49.5")
	requireInterval(t, "average proceeds", average.Sales[0].Proceeds, "45", "49.5")
	requireDecimal(t, "fifo left", totalRemaining(fifo), "5")
	requireDecimal(t, "average left", totalRemaining(average), "5")
	if fifo.Total.Gain.Lo.Equal(average.Total.Gain.Lo) {
		t.Fatal("the example is chosen so that the methods disagree")
	}
}

func totalRemaining(l Ledger) decimal.Decimal {
	var sum decimal.Decimal
	for _, lot := range l.Remaining {
		sum = sum.Add(lot.Remaining)
	}
	if l.Pool != nil {
		sum = sum.Add(l.Pool.Quantity)
	}
	return sum
}

func TestAnUnpricedLotMakesOnlyTheSalesThatUseItUnknown(t *testing.T) {
	movements := []Movement{
		buy(t, "b1", 10, "10", iv(t, "1.00", "1.10")),
		buy(t, "b2", 20, "10", nil),
		sell(t, "s1", 30, "8", iv(t, "3.00", "3.30")), // all from b1
		sell(t, "s2", 40, "5", iv(t, "3.00", "3.30")), // 2 from b1, 3 from b2
		sell(t, "s3", 50, "7", iv(t, "3.00", "3.30")), // rest of b2
	}

	ledger := run(t, FIFO, movements...)

	requireInterval(t, "s1 gain", ledger.Sales[0].Gain, "15.2", "18.4") // [24-8.8, 26.4-8]
	for _, sale := range ledger.Sales[1:] {
		if sale.Gain != nil || sale.Cost != nil || sale.Reason != ReasonLotUnpriced {
			t.Fatalf("%s = %+v, want unknown with %s", sale.ID, sale, ReasonLotUnpriced)
		}
		if sale.Proceeds == nil {
			t.Fatalf("%s: the proceeds are known and must stay", sale.ID)
		}
	}
	if ledger.Total.Complete || ledger.Total.Known != 1 || len(ledger.Total.Unknown) != 2 {
		t.Fatalf("total = %+v, want 1 known and 2 unknown", ledger.Total)
	}
	// The total covers only the known sale; it never guesses the others.
	requireInterval(t, "total", ledger.Total.Gain, "15.2", "18.4")
}

func TestAnUnpricedSaleStillConsumesItsLots(t *testing.T) {
	movements := []Movement{
		buy(t, "b1", 10, "10", iv(t, "1", "1")),
		sell(t, "s1", 20, "4", nil),
		sell(t, "s2", 30, "6", iv(t, "2", "2")),
	}

	ledger := run(t, FIFO, movements...)

	if ledger.Sales[0].Reason != ReasonSaleUnpriced || ledger.Sales[0].Gain != nil || ledger.Sales[0].Proceeds != nil {
		t.Fatalf("s1 = %+v", ledger.Sales[0])
	}
	// s1 still used 4 units, so s2 has exactly 6 left at cost 1.
	requireInterval(t, "s2 cost", ledger.Sales[1].Cost, "6", "6")
	requireInterval(t, "s2 gain", ledger.Sales[1].Gain, "6", "6")
	if len(ledger.Remaining) != 0 {
		t.Fatalf("remaining = %+v, want none", ledger.Remaining)
	}
}

func TestSellingMoreThanWasAcquiredIsAShortfallNotANegativeLot(t *testing.T) {
	movements := []Movement{
		buy(t, "b1", 10, "20", iv(t, "1", "1")),
		sell(t, "s1", 20, "25", iv(t, "2", "2")),
		buy(t, "b2", 30, "3", iv(t, "1", "1")),
	}

	ledger := run(t, FIFO, movements...)

	sale := ledger.Sales[0]
	requireDecimal(t, "shortfall", sale.Shortfall, "5")
	if sale.Reason != ReasonInsufficientLots || sale.Gain != nil || sale.Cost != nil {
		t.Fatalf("sale = %+v, want unknown with %s", sale, ReasonInsufficientLots)
	}
	requireInterval(t, "proceeds", sale.Proceeds, "50", "50")
	requireDecimal(t, "taken from the lot", sale.Allocations[0].Quantity, "20")
	// The uncovered 5 do not eat into the later buy.
	if len(ledger.Remaining) != 1 || ledger.Remaining[0].ID != "b2" {
		t.Fatalf("remaining = %+v", ledger.Remaining)
	}
	requireDecimal(t, "b2 left", ledger.Remaining[0].Remaining, "3")
}

func TestMovementsAreOrderedByExactTimeThenByInputOrder(t *testing.T) {
	shuffled := []Movement{
		sell(t, "s1", 30, "10", iv(t, "5", "5")),
		buy(t, "b2", 20, "10", iv(t, "2", "2")),
		buy(t, "b1", 10, "10", iv(t, "1", "1")),
	}

	ledger := run(t, FIFO, shuffled...)

	// b1 is the oldest lot, so the sale takes it, whatever the input order.
	if ledger.Sales[0].Allocations[0].LotID != "b1" {
		t.Fatalf("allocations = %+v, want b1", ledger.Sales[0].Allocations)
	}
	requireInterval(t, "gain", ledger.Sales[0].Gain, "40", "40")

	sameInstant := []Movement{
		buy(t, "first", 10, "5", iv(t, "1", "1")),
		buy(t, "second", 10, "5", iv(t, "9", "9")),
		sell(t, "s", 20, "5", iv(t, "10", "10")),
	}
	tied := run(t, FIFO, sameInstant...)
	if tied.Sales[0].Allocations[0].LotID != "first" {
		t.Fatalf("a tie must keep the input order, got %+v", tied.Sales[0].Allocations)
	}
}

func TestInvalidMovementsAreRejected(t *testing.T) {
	good := buy(t, "b", 1, "1", iv(t, "1", "1"))
	cases := map[string]Movement{
		"empty id":        {At: at(1), Direction: In, Quantity: d(t, "1")},
		"zero quantity":   buy(t, "z", 1, "0", nil),
		"negative amount": buy(t, "n", 1, "-1", nil),
		"unknown way":     {ID: "w", At: at(1), Direction: "sideways", Quantity: d(t, "1")},
		"no time":         {ID: "t", Direction: In, Quantity: d(t, "1")},
		"inverted range":  buy(t, "i", 1, "1", iv(t, "2", "1")),
		"negative price":  buy(t, "p", 1, "1", iv(t, "-1", "1")),
		"duplicate id":    buy(t, "b", 2, "1", nil),
	}
	for name, bad := range cases {
		if _, err := Run(FIFO, []Movement{good, bad}); !errors.Is(err, ErrInvalidMovement) {
			t.Errorf("%s: err = %v, want ErrInvalidMovement", name, err)
		}
	}
	if _, err := Run("lifo", []Movement{good}); !errors.Is(err, ErrUnknownMethod) {
		t.Fatalf("unknown method: err = %v", err)
	}
}

func TestAnUnpricedLotPoisonsTheAveragePoolUntilItIsEmpty(t *testing.T) {
	movements := []Movement{
		buy(t, "b1", 10, "10", iv(t, "1", "1")),
		buy(t, "b2", 20, "10", nil),
		sell(t, "s1", 30, "15", iv(t, "3", "3")),
		sell(t, "s2", 40, "5", iv(t, "3", "3")), // empties the pool
		buy(t, "b3", 50, "4", iv(t, "2", "2")),
		sell(t, "s3", 60, "4", iv(t, "3", "3")), // a fresh pool, priced
	}

	ledger := run(t, AverageCost, movements...)

	for _, sale := range ledger.Sales[:2] {
		if sale.Gain != nil || sale.Reason != ReasonLotUnpriced {
			t.Fatalf("%s = %+v, want unknown while an unpriced share is in the pool", sale.ID, sale)
		}
	}
	requireInterval(t, "s3 gain", ledger.Sales[2].Gain, "4", "4")
}

func TestRunIsDeterministic(t *testing.T) {
	first, err := json.Marshal(run(t, FIFO, twoBuysOneSale(t)...))
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		again, err := json.Marshal(run(t, FIFO, twoBuysOneSale(t)...))
		if err != nil {
			t.Fatal(err)
		}
		if string(again) != string(first) {
			t.Fatalf("two runs differ:\n%s\n%s", first, again)
		}
	}
}

func TestRunDoesNotChangeItsInput(t *testing.T) {
	movements := twoBuysOneSale(t)
	snapshot, _ := json.Marshal(movements)

	run(t, FIFO, movements...)
	run(t, AverageCost, movements...)

	after, _ := json.Marshal(movements)
	if string(after) != string(snapshot) {
		t.Fatalf("input changed:\n%s\n%s", snapshot, after)
	}
}

func TestPointPricesGiveAZeroWidthResult(t *testing.T) {
	movements := []Movement{
		buy(t, "b1", 10, "4", iv(t, "1.5", "1.5")),
		buy(t, "b2", 20, "4", iv(t, "2.5", "2.5")),
		sell(t, "s1", 30, "6", iv(t, "4", "4")),
	}

	for _, method := range []Method{FIFO, AverageCost} {
		ledger := run(t, method, movements...)
		if !ledger.Total.Gain.Width().IsZero() {
			t.Fatalf("%s: width = %s, exact inputs must give an exact result", method, ledger.Total.Gain.Width())
		}
	}
}
