package costing

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"testing"

	"chaintax/api/internal/decimal"
)

// The properties below run the engine on thousands of random ledgers and
// compare it with an oracle written separately, in exact rational arithmetic.

const propertyCases = 1500

func rat(t testing.TB, value decimal.Decimal) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(value.String())
	if !ok {
		t.Fatalf("not a number: %s", value)
	}
	return r
}

// randomLedger builds movements at increasing, sometimes equal, times.
func randomLedger(t testing.TB, random *rand.Rand) []Movement {
	t.Helper()
	count := 1 + random.Intn(14)
	movements := make([]Movement, 0, count)
	seconds := 0
	for i := range count {
		if random.Intn(4) != 0 {
			seconds += 1 + random.Intn(100)
		}
		direction := In
		if random.Intn(100) < 40 {
			direction = Out
		}
		movements = append(movements, Movement{
			ID:        fmt.Sprintf("m%02d", i),
			At:        at(seconds),
			Direction: direction,
			Quantity:  randomQuantity(t, random),
			UnitPrice: randomPrice(t, random),
		})
	}
	return movements
}

func randomQuantity(t testing.TB, random *rand.Rand) decimal.Decimal {
	t.Helper()
	switch random.Intn(3) {
	case 0: // whole units
		return d(t, fmt.Sprint(1+random.Intn(40)))
	case 1: // three decimals
		return d(t, fmt.Sprintf("%d.%03d", random.Intn(60), 1+random.Intn(999)))
	default: // lamports: nine decimals
		return d(t, fmt.Sprintf("%d.%09d", random.Intn(30), 1+random.Intn(999_999_999)))
	}
}

// randomPrice returns nil about one time in five, a point sometimes, and a
// range otherwise. Prices go from dollars to 18 decimals, like a cheap token.
func randomPrice(t testing.TB, random *rand.Rand) *Interval {
	t.Helper()
	if random.Intn(5) == 0 {
		return nil
	}
	var lo, spread *big.Int
	var scale int
	if random.Intn(3) == 0 {
		scale = 18
		lo = big.NewInt(1 + random.Int63n(1_000_000_000_000))
	} else {
		scale = 6
		lo = big.NewInt(1 + random.Int63n(500_000_000))
	}
	spread = new(big.Int)
	if random.Intn(5) != 0 {
		spread = big.NewInt(random.Int63n(lo.Int64()/20 + 1))
	}
	hi := new(big.Int).Add(lo, spread)
	low, err := decimal.FromUnits(lo, scale)
	if err != nil {
		t.Fatal(err)
	}
	high, err := decimal.FromUnits(hi, scale)
	if err != nil {
		t.Fatal(err)
	}
	return &Interval{Lo: low, Hi: high}
}

type oracleSale struct {
	known bool
	gain  *big.Rat
}

// oracle replays the ledger with one exact point price per movement.
func oracle(t testing.TB, method Method, movements []Movement, price map[string]*big.Rat) []oracleSale {
	t.Helper()
	ordered := append([]Movement(nil), movements...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].At.Before(ordered[j].At) })

	type lot struct {
		remaining *big.Rat
		price     *big.Rat
	}
	var lots []*lot
	poolQuantity, poolCost, poolUnpriced := new(big.Rat), new(big.Rat), new(big.Rat)
	var sales []oracleSale

	for _, m := range ordered {
		quantity := rat(t, m.Quantity)
		unit := price[m.ID]
		if m.Direction == In {
			if method == FIFO {
				lots = append(lots, &lot{remaining: new(big.Rat).Set(quantity), price: unit})
				continue
			}
			if unit == nil {
				poolUnpriced.Add(poolUnpriced, quantity)
			} else {
				poolCost.Add(poolCost, new(big.Rat).Mul(quantity, unit))
			}
			poolQuantity.Add(poolQuantity, quantity)
			continue
		}

		known := unit != nil
		cost := new(big.Rat)
		if method == FIFO {
			need := new(big.Rat).Set(quantity)
			for _, l := range lots {
				if need.Sign() == 0 {
					break
				}
				if l.remaining.Sign() == 0 {
					continue
				}
				take := l.remaining
				if need.Cmp(take) < 0 {
					take = need
				}
				if l.price == nil {
					known = false
				} else {
					cost.Add(cost, new(big.Rat).Mul(take, l.price))
				}
				l.remaining = new(big.Rat).Sub(l.remaining, take)
				need = new(big.Rat).Sub(need, take)
			}
			if need.Sign() > 0 {
				known = false
			}
		} else {
			take := new(big.Rat).Set(quantity)
			if poolQuantity.Cmp(take) < 0 {
				take = new(big.Rat).Set(poolQuantity)
			}
			if take.Cmp(quantity) < 0 || poolUnpriced.Sign() > 0 {
				known = false
			}
			if poolQuantity.Sign() > 0 {
				fraction := new(big.Rat).Quo(take, poolQuantity)
				share := new(big.Rat).Mul(poolCost, fraction)
				cost = share
				poolCost.Sub(poolCost, share)
				poolUnpriced.Sub(poolUnpriced, new(big.Rat).Mul(poolUnpriced, fraction))
				poolQuantity.Sub(poolQuantity, take)
				if poolQuantity.Sign() == 0 {
					poolCost, poolUnpriced = new(big.Rat), new(big.Rat)
				}
			}
		}
		result := oracleSale{known: known}
		if known {
			result.gain = new(big.Rat).Sub(new(big.Rat).Mul(quantity, unit), cost)
		}
		sales = append(sales, result)
	}
	return sales
}

// pointPrices picks one exact price inside every claimed range. The mode
// "low" and "high" are the extremes; "random" is any point in between.
func pointPrices(t testing.TB, random *rand.Rand, movements []Movement, mode string) map[string]*big.Rat {
	t.Helper()
	prices := map[string]*big.Rat{}
	for _, m := range movements {
		if m.UnitPrice == nil {
			continue
		}
		lo, hi := rat(t, m.UnitPrice.Lo), rat(t, m.UnitPrice.Hi)
		switch mode {
		case "low":
			prices[m.ID] = lo
		case "high":
			prices[m.ID] = hi
		default:
			step := new(big.Rat).Mul(new(big.Rat).Sub(hi, lo), big.NewRat(int64(random.Intn(11)), 10))
			prices[m.ID] = new(big.Rat).Add(lo, step)
		}
	}
	return prices
}

func within(t testing.TB, value *big.Rat, interval *Interval) bool {
	t.Helper()
	return value.Cmp(rat(t, interval.Lo)) >= 0 && value.Cmp(rat(t, interval.Hi)) <= 0
}

func TestPropertyTheResultAlwaysContainsTheExactResult(t *testing.T) {
	random := rand.New(rand.NewSource(20261211))
	for c := range propertyCases {
		movements := randomLedger(t, random)
		for _, method := range []Method{FIFO, AverageCost} {
			ledger, err := Run(method, movements)
			if err != nil {
				t.Fatalf("case %d %s: %v", c, method, err)
			}
			for _, mode := range []string{"low", "high", "random", "random"} {
				exact := oracle(t, method, movements, pointPrices(t, random, movements, mode))
				if len(exact) != len(ledger.Sales) {
					t.Fatalf("case %d %s: %d sales, oracle has %d", c, method, len(ledger.Sales), len(exact))
				}
				for i, sale := range ledger.Sales {
					if (sale.Gain != nil) != exact[i].known {
						t.Fatalf("case %d %s sale %s: known = %v, oracle says %v (%s)", c, method, sale.ID, sale.Gain != nil, exact[i].known, sale.Reason)
					}
					if sale.Gain != nil && !within(t, exact[i].gain, sale.Gain) {
						t.Fatalf("case %d %s sale %s (%s prices): exact gain %s is outside [%s, %s]",
							c, method, sale.ID, mode, exact[i].gain.FloatString(12), sale.Gain.Lo, sale.Gain.Hi)
					}
				}
			}
		}
	}
}

func TestPropertyQuantityIsConservedAndNoLotGoesNegative(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	for c := range propertyCases {
		movements := randomLedger(t, random)
		var bought, sold decimal.Decimal
		for _, m := range movements {
			if m.Direction == In {
				bought = bought.Add(m.Quantity)
			} else {
				sold = sold.Add(m.Quantity)
			}
		}
		for _, method := range []Method{FIFO, AverageCost} {
			ledger, err := Run(method, movements)
			if err != nil {
				t.Fatal(err)
			}

			var shortfall, remaining decimal.Decimal
			for _, sale := range ledger.Sales {
				if sale.Shortfall.Sign() < 0 {
					t.Fatalf("case %d %s: negative shortfall", c, method)
				}
				shortfall = shortfall.Add(sale.Shortfall)
				var allocated decimal.Decimal
				for _, a := range sale.Allocations {
					if a.Quantity.Sign() <= 0 {
						t.Fatalf("case %d %s: allocation of %s", c, method, a.Quantity)
					}
					allocated = allocated.Add(a.Quantity)
				}
				if method == FIFO && !allocated.Add(sale.Shortfall).Equal(sale.Quantity) {
					t.Fatalf("case %d fifo sale %s: allocated %s + shortfall %s != %s", c, sale.ID, allocated, sale.Shortfall, sale.Quantity)
				}
			}
			for _, lot := range ledger.Remaining {
				if lot.Remaining.Sign() <= 0 {
					t.Fatalf("case %d %s: lot %s left with %s", c, method, lot.ID, lot.Remaining)
				}
				remaining = remaining.Add(lot.Remaining)
			}
			if ledger.Pool != nil {
				if ledger.Pool.Quantity.Sign() < 0 {
					t.Fatalf("case %d %s: negative pool", c, method)
				}
				remaining = remaining.Add(ledger.Pool.Quantity)
			}
			// bought = (sold - shortfall) + remaining
			if !bought.Equal(sold.Sub(shortfall).Add(remaining)) {
				t.Fatalf("case %d %s: bought %s != sold %s - shortfall %s + remaining %s", c, method, bought, sold, shortfall, remaining)
			}
		}
	}
}

func TestPropertyTheOrderOfLotsDoesNotDependOnPrices(t *testing.T) {
	random := rand.New(rand.NewSource(99))
	for c := range propertyCases {
		movements := randomLedger(t, random)
		stripped := make([]Movement, len(movements))
		for i, m := range movements {
			m.UnitPrice = nil
			stripped[i] = m
		}
		for _, method := range []Method{FIFO, AverageCost} {
			priced, err := Run(method, movements)
			if err != nil {
				t.Fatal(err)
			}
			bare, err := Run(method, stripped)
			if err != nil {
				t.Fatal(err)
			}
			for i := range priced.Sales {
				a, b := priced.Sales[i], bare.Sales[i]
				if len(a.Allocations) != len(b.Allocations) || !a.Shortfall.Equal(b.Shortfall) {
					t.Fatalf("case %d %s sale %s: prices changed which lots were used", c, method, a.ID)
				}
				for j := range a.Allocations {
					if a.Allocations[j].LotID != b.Allocations[j].LotID || !a.Allocations[j].Quantity.Equal(b.Allocations[j].Quantity) {
						t.Fatalf("case %d %s sale %s: allocation %d differs", c, method, a.ID, j)
					}
				}
			}
			if !totalRemaining(priced).Equal(totalRemaining(bare)) {
				t.Fatalf("case %d %s: prices changed what is left", c, method)
			}
		}
	}
}

// The range must also be tight: it may exceed the exact extremes only by the
// rounding of each product, a millionth of a dollar.
func TestPropertyFIFOIsNoWiderThanRoundingRequires(t *testing.T) {
	random := rand.New(rand.NewSource(31))
	micro := big.NewRat(1, 1_000_000)
	for c := range propertyCases {
		movements := randomLedger(t, random)
		ledger, err := Run(FIFO, movements)
		if err != nil {
			t.Fatal(err)
		}
		// Gain is lowest when the sale is cheap and the lots are dear, and highest in reverse.
		worst := oracleExtremes(t, movements, true)
		best := oracleExtremes(t, movements, false)
		for i, sale := range ledger.Sales {
			if sale.Gain == nil {
				continue
			}
			products := int64(2 + 2*len(sale.Allocations))
			slack := new(big.Rat).Mul(micro, big.NewRat(products, 1))
			low := new(big.Rat).Sub(worst[i], rat(t, sale.Gain.Lo))
			high := new(big.Rat).Sub(rat(t, sale.Gain.Hi), best[i])
			if low.Sign() < 0 || high.Sign() < 0 {
				t.Fatalf("case %d sale %s: the range misses an extreme", c, sale.ID)
			}
			if low.Cmp(slack) > 0 || high.Cmp(slack) > 0 {
				t.Fatalf("case %d sale %s: range is %s / %s wider than the extremes, rounding explains at most %s",
					c, sale.ID, low.FloatString(9), high.FloatString(9), slack.FloatString(9))
			}
		}
	}
}

// oracleExtremes gives, per sale, the gain with the sale priced low and every
// lot high (lowestGain) or the sale high and every lot low.
func oracleExtremes(t testing.TB, movements []Movement, lowestGain bool) []*big.Rat {
	t.Helper()
	ordered := append([]Movement(nil), movements...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].At.Before(ordered[j].At) })

	type lot struct {
		remaining *big.Rat
		price     *big.Rat
	}
	var lots []*lot
	var gains []*big.Rat
	for _, m := range ordered {
		quantity := rat(t, m.Quantity)
		if m.Direction == In {
			var price *big.Rat
			if m.UnitPrice != nil {
				price = rat(t, m.UnitPrice.Hi)
				if !lowestGain {
					price = rat(t, m.UnitPrice.Lo)
				}
			}
			lots = append(lots, &lot{remaining: new(big.Rat).Set(quantity), price: price})
			continue
		}
		var unit *big.Rat
		if m.UnitPrice != nil {
			unit = rat(t, m.UnitPrice.Lo)
			if !lowestGain {
				unit = rat(t, m.UnitPrice.Hi)
			}
		}
		need, cost, known := new(big.Rat).Set(quantity), new(big.Rat), unit != nil
		for _, l := range lots {
			if need.Sign() == 0 {
				break
			}
			take := l.remaining
			if take.Sign() == 0 {
				continue
			}
			if need.Cmp(take) < 0 {
				take = need
			}
			if l.price == nil {
				known = false
			} else {
				cost.Add(cost, new(big.Rat).Mul(take, l.price))
			}
			l.remaining = new(big.Rat).Sub(l.remaining, take)
			need = new(big.Rat).Sub(need, take)
		}
		if need.Sign() > 0 {
			known = false
		}
		if known {
			gains = append(gains, new(big.Rat).Sub(new(big.Rat).Mul(quantity, unit), cost))
		} else {
			gains = append(gains, new(big.Rat))
		}
	}
	return gains
}

func TestPropertyTotalIsTheSumOfTheKnownSales(t *testing.T) {
	random := rand.New(rand.NewSource(5))
	for c := range propertyCases {
		movements := randomLedger(t, random)
		for _, method := range []Method{FIFO, AverageCost} {
			ledger, err := Run(method, movements)
			if err != nil {
				t.Fatal(err)
			}
			low, high := new(big.Rat), new(big.Rat)
			known := 0
			for _, sale := range ledger.Sales {
				if sale.Gain == nil {
					continue
				}
				known++
				low.Add(low, rat(t, sale.Gain.Lo))
				high.Add(high, rat(t, sale.Gain.Hi))
			}
			if ledger.Total.Sales != len(ledger.Sales) || ledger.Total.Known != known || len(ledger.Total.Unknown) != len(ledger.Sales)-known {
				t.Fatalf("case %d %s: counts %+v", c, method, ledger.Total)
			}
			if ledger.Total.Complete != (known == len(ledger.Sales)) {
				t.Fatalf("case %d %s: Complete = %v", c, method, ledger.Total.Complete)
			}
			switch {
			case known == 0 && ledger.Total.Gain != nil:
				t.Fatalf("case %d %s: a total with no known sale must be unknown", c, method)
			case known > 0 && (ledger.Total.Gain == nil || rat(t, ledger.Total.Gain.Lo).Cmp(low) != 0 || rat(t, ledger.Total.Gain.Hi).Cmp(high) != 0):
				t.Fatalf("case %d %s: total != sum of the sales", c, method)
			}
		}
	}
}
