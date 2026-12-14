// Package costing is the cost engine: it turns a wallet's movements of one
// asset into lots and sales, and reports each sale's gain as a closed range.
//
// Money is a closed interval of exact decimals, so uncertainty in the prices
// carries through every step without invented probabilities. The order in
// which lots are used depends only on exact on-chain times, never on prices.
// A sale whose cost or proceeds cannot be known is reported as unknown, with
// the reason; the engine never fills the gap with a guess.
//
// FIFO and average cost run over the same movements so the caller can show how
// much the method changes the result. That is a comparison of facts, not advice.
package costing

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"

	"chaintax/api/internal/decimal"
)

// Method is the cost basis method.
type Method string

const (
	// FIFO consumes the oldest lot first.
	FIFO Method = "fifo"
	// AverageCost prices every unit at the weighted average of the pool.
	AverageCost Method = "average_cost"
)

// Direction says whether a movement adds to or takes from the holding.
type Direction string

const (
	In  Direction = "in"
	Out Direction = "out"
)

// Reasons a sale has no gain. A sale has at most one, in this order of priority.
const (
	// ReasonInsufficientLots: the sale is larger than what the movements acquired.
	ReasonInsufficientLots = "insufficient_lots"
	// ReasonLotUnpriced: the sale used a lot that has no price.
	ReasonLotUnpriced = "lot_unpriced"
	// ReasonSaleUnpriced: the sale itself has no price.
	ReasonSaleUnpriced = "sale_unpriced"
)

var (
	// ErrInvalidMovement reports a movement the engine cannot use.
	ErrInvalidMovement = errors.New("invalid movement")
	// ErrUnknownMethod reports a method other than FIFO or AverageCost.
	ErrUnknownMethod = errors.New("unknown cost method")
)

// roundingScale is the number of decimals money is rounded to. Products and
// ratios round outward: the lower end down, the upper end up.
const roundingScale = 6

// Interval is a closed range [Lo, Hi] of exact decimals.
type Interval struct {
	Lo decimal.Decimal `json:"lo"`
	Hi decimal.Decimal `json:"hi"`
}

// Add returns [a+c, b+d].
func (i Interval) Add(other Interval) Interval {
	return Interval{Lo: i.Lo.Add(other.Lo), Hi: i.Hi.Add(other.Hi)}
}

// Sub returns [a-d, b-c]: the worst case on each side.
func (i Interval) Sub(other Interval) Interval {
	return Interval{Lo: i.Lo.Sub(other.Hi), Hi: i.Hi.Sub(other.Lo)}
}

// Width returns Hi - Lo.
func (i Interval) Width() decimal.Decimal { return i.Hi.Sub(i.Lo) }

// Contains reports whether v lies in the range, ends included.
func (i Interval) Contains(v decimal.Decimal) bool {
	return v.Cmp(i.Lo) >= 0 && v.Cmp(i.Hi) <= 0
}

// Scale multiplies the range by a non-negative quantity and rounds outward to
// six decimals.
func (i Interval) Scale(quantity decimal.Decimal) (Interval, error) {
	if quantity.Sign() < 0 {
		return Interval{}, fmt.Errorf("%w: negative quantity %s", ErrInvalidMovement, quantity)
	}
	return i.mulRatio(quantity, decimal.Decimal{}, false)
}

// mulRatio returns the range times num, or times num/den when divide is set,
// rounded outward to six decimals. den must be positive.
func (i Interval) mulRatio(num, den decimal.Decimal, divide bool) (Interval, error) {
	factor, err := toRat(num)
	if err != nil {
		return Interval{}, err
	}
	if divide {
		d, err := toRat(den)
		if err != nil {
			return Interval{}, err
		}
		if d.Sign() <= 0 {
			return Interval{}, fmt.Errorf("%w: ratio denominator %s", decimal.ErrInvalidDecimal, den)
		}
		factor.Quo(factor, d)
	}
	lo, err := toRat(i.Lo)
	if err != nil {
		return Interval{}, err
	}
	hi, err := toRat(i.Hi)
	if err != nil {
		return Interval{}, err
	}
	low, err := roundRat(lo.Mul(lo, factor), false)
	if err != nil {
		return Interval{}, err
	}
	high, err := roundRat(hi.Mul(hi, factor), true)
	if err != nil {
		return Interval{}, err
	}
	return Interval{Lo: low, Hi: high}, nil
}

func toRat(v decimal.Decimal) (*big.Rat, error) {
	r, ok := new(big.Rat).SetString(v.String())
	if !ok {
		return nil, fmt.Errorf("%w: %q", decimal.ErrInvalidDecimal, v.String())
	}
	return r, nil
}

// roundRat rounds r to six decimals, up when up is set and down otherwise.
func roundRat(r *big.Rat, up bool) (decimal.Decimal, error) {
	scaled := new(big.Int).Mul(r.Num(), pow10(roundingScale))
	units, remainder := new(big.Int).DivMod(scaled, r.Denom(), new(big.Int)) // denominators are positive: floor
	if up && remainder.Sign() != 0 {
		units.Add(units, big.NewInt(1))
	}
	return decimal.FromUnits(units, roundingScale)
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// Movement is one change of the holding. UnitPrice is the price of one unit at
// the moment of the movement, or nil when no price could be established.
type Movement struct {
	ID        string          `json:"id"`
	At        time.Time       `json:"at"`
	Direction Direction       `json:"direction"`
	Quantity  decimal.Decimal `json:"quantity"`
	UnitPrice *Interval       `json:"unit_price"`
}

// Allocation is the part of a sale taken from one lot.
type Allocation struct {
	LotID    string          `json:"lot_id"`
	Quantity decimal.Decimal `json:"quantity"`
	// Cost is nil when the lot has no price.
	Cost *Interval `json:"cost"`
}

// Sale is the result of one outgoing movement.
type Sale struct {
	ID       string          `json:"id"`
	At       time.Time       `json:"at"`
	Quantity decimal.Decimal `json:"quantity"`
	// Proceeds is nil when the sale has no price.
	Proceeds *Interval `json:"proceeds"`
	// Cost is nil when the sale used an unpriced lot or was larger than the holding.
	Cost *Interval `json:"cost"`
	// Gain is Proceeds - Cost, nil whenever either is unknown. Reason then says why.
	Gain   *Interval `json:"gain"`
	Reason string    `json:"reason,omitempty"`
	// Shortfall is the part of the sale that no earlier movement acquired.
	Shortfall decimal.Decimal `json:"shortfall"`
	// Allocations lists the lots used, in order. Average cost has no lots.
	Allocations []Allocation `json:"allocations"`
}

// Lot is a purchase that still has units left (FIFO only).
type Lot struct {
	ID        string          `json:"id"`
	At        time.Time       `json:"at"`
	Quantity  decimal.Decimal `json:"quantity"`
	Remaining decimal.Decimal `json:"remaining"`
	UnitPrice *Interval       `json:"unit_price"`
}

// Pool is what average cost holds after the last movement.
type Pool struct {
	Quantity decimal.Decimal `json:"quantity"`
	// Cost is the cost of the whole pool, nil while it holds an unpriced share.
	Cost *Interval `json:"cost"`
}

// Total sums the sales whose gain is known.
type Total struct {
	// Gain is nil when no sale has a known gain.
	Gain  *Interval `json:"gain"`
	Sales int       `json:"sales"`
	Known int       `json:"known"`
	// Unknown lists the ids of the sales left out of Gain.
	Unknown []string `json:"unknown"`
	// Complete is true when every sale is in Gain.
	Complete bool `json:"complete"`
}

// Ledger is the full result of one run.
type Ledger struct {
	Method    Method `json:"method"`
	Sales     []Sale `json:"sales"`
	Remaining []Lot  `json:"remaining"`
	Pool      *Pool  `json:"pool"`
	Total     Total  `json:"total"`
}

// Run replays the movements in order of time and returns the ledger. Movements
// at the same instant keep the order they were given in. The input is not changed.
func Run(method Method, movements []Movement) (Ledger, error) {
	if method != FIFO && method != AverageCost {
		return Ledger{}, fmt.Errorf("%w: %q", ErrUnknownMethod, string(method))
	}
	ordered, err := prepare(movements)
	if err != nil {
		return Ledger{}, err
	}

	var book book
	if method == FIFO {
		book = &fifoBook{}
	} else {
		book = &poolBook{}
	}

	ledger := Ledger{Method: method, Sales: []Sale{}, Remaining: []Lot{}}
	for _, m := range ordered {
		if m.Direction == In {
			if err := book.buy(m); err != nil {
				return Ledger{}, err
			}
			continue
		}
		used, err := book.sell(m)
		if err != nil {
			return Ledger{}, err
		}
		sale, err := settle(m, used)
		if err != nil {
			return Ledger{}, err
		}
		ledger.Sales = append(ledger.Sales, sale)
	}
	book.finish(&ledger)
	ledger.Total = total(ledger.Sales)
	return ledger, nil
}

func prepare(movements []Movement) ([]Movement, error) {
	seen := make(map[string]struct{}, len(movements))
	ordered := make([]Movement, 0, len(movements))
	for _, m := range movements {
		if err := validate(m); err != nil {
			return nil, err
		}
		if _, dup := seen[m.ID]; dup {
			return nil, fmt.Errorf("%w: duplicate id %q", ErrInvalidMovement, m.ID)
		}
		seen[m.ID] = struct{}{}
		if m.UnitPrice != nil {
			price := *m.UnitPrice
			m.UnitPrice = &price
		}
		ordered = append(ordered, m)
	}
	slices.SortStableFunc(ordered, func(a, b Movement) int { return a.At.Compare(b.At) })
	return ordered, nil
}

func validate(m Movement) error {
	switch {
	case m.ID == "":
		return fmt.Errorf("%w: empty id", ErrInvalidMovement)
	case m.Direction != In && m.Direction != Out:
		return fmt.Errorf("%w: %s has direction %q", ErrInvalidMovement, m.ID, string(m.Direction))
	case m.At.IsZero():
		return fmt.Errorf("%w: %s has no time", ErrInvalidMovement, m.ID)
	case m.Quantity.Sign() <= 0:
		return fmt.Errorf("%w: %s has quantity %s", ErrInvalidMovement, m.ID, m.Quantity)
	}
	if p := m.UnitPrice; p != nil {
		if p.Lo.Sign() < 0 || p.Lo.Cmp(p.Hi) > 0 {
			return fmt.Errorf("%w: %s has price range [%s, %s]", ErrInvalidMovement, m.ID, p.Lo, p.Hi)
		}
	}
	return nil
}

// consumption is what a sale took from the book.
type consumption struct {
	allocations []Allocation
	shortfall   decimal.Decimal
	// unpriced is set when any unit taken had no price.
	unpriced bool
	// cost is set only when the sale is fully covered and fully priced.
	cost *Interval
}

type book interface {
	buy(Movement) error
	sell(Movement) (consumption, error)
	finish(*Ledger)
}

func settle(m Movement, used consumption) (Sale, error) {
	sale := Sale{
		ID:          m.ID,
		At:          m.At,
		Quantity:    m.Quantity,
		Shortfall:   used.shortfall,
		Allocations: used.allocations,
		Cost:        used.cost,
	}
	if sale.Allocations == nil {
		sale.Allocations = []Allocation{}
	}
	if m.UnitPrice != nil {
		proceeds, err := m.UnitPrice.Scale(m.Quantity)
		if err != nil {
			return Sale{}, err
		}
		sale.Proceeds = &proceeds
	}
	switch {
	case !used.shortfall.IsZero():
		sale.Reason = ReasonInsufficientLots
	case used.unpriced:
		sale.Reason = ReasonLotUnpriced
	case sale.Proceeds == nil:
		sale.Reason = ReasonSaleUnpriced
	default:
		gain := sale.Proceeds.Sub(*used.cost)
		sale.Gain = &gain
	}
	return sale, nil
}

func total(sales []Sale) Total {
	t := Total{Sales: len(sales), Unknown: []string{}}
	var sum Interval
	for _, sale := range sales {
		if sale.Gain == nil {
			t.Unknown = append(t.Unknown, sale.ID)
			continue
		}
		sum = sum.Add(*sale.Gain)
		t.Known++
	}
	if t.Known > 0 {
		t.Gain = &sum
	}
	t.Complete = t.Known == t.Sales
	return t
}

// fifoBook keeps one lot per purchase.
type fifoBook struct {
	lots []*fifoLot
	head int // lots before head are used up
}

type fifoLot struct {
	id        string
	at        time.Time
	quantity  decimal.Decimal
	remaining decimal.Decimal
	price     *Interval
}

func (b *fifoBook) buy(m Movement) error {
	b.lots = append(b.lots, &fifoLot{id: m.ID, at: m.At, quantity: m.Quantity, remaining: m.Quantity, price: m.UnitPrice})
	return nil
}

func (b *fifoBook) sell(m Movement) (consumption, error) {
	need := m.Quantity
	var used consumption
	var cost Interval
	for ; b.head < len(b.lots) && !need.IsZero(); b.head++ {
		lot := b.lots[b.head]
		take := lot.remaining
		if need.Cmp(take) < 0 {
			take = need
		}
		allocation := Allocation{LotID: lot.id, Quantity: take}
		if lot.price == nil {
			used.unpriced = true
		} else {
			part, err := lot.price.Scale(take)
			if err != nil {
				return consumption{}, err
			}
			allocation.Cost = &part
			cost = cost.Add(part)
		}
		used.allocations = append(used.allocations, allocation)
		lot.remaining = lot.remaining.Sub(take)
		need = need.Sub(take)
		if !lot.remaining.IsZero() {
			// The sale is covered and this lot has units left: stay on it.
			break
		}
	}
	used.shortfall = need
	if !used.unpriced && need.IsZero() {
		used.cost = &cost
	}
	return used, nil
}

func (b *fifoBook) finish(l *Ledger) {
	for _, lot := range b.lots[b.head:] {
		if lot.remaining.IsZero() {
			continue
		}
		l.Remaining = append(l.Remaining, Lot{ID: lot.id, At: lot.at, Quantity: lot.quantity, Remaining: lot.remaining, UnitPrice: lot.price})
	}
}

// poolBook keeps one pool at the average cost. cost covers only the priced
// share; once an unpriced purchase enters, the pool is tainted until it empties.
type poolBook struct {
	quantity decimal.Decimal
	cost     Interval
	tainted  bool
}

func (b *poolBook) buy(m Movement) error {
	b.quantity = b.quantity.Add(m.Quantity)
	if m.UnitPrice == nil {
		b.tainted = true
		return nil
	}
	part, err := m.UnitPrice.Scale(m.Quantity)
	if err != nil {
		return err
	}
	b.cost = b.cost.Add(part)
	return nil
}

func (b *poolBook) sell(m Movement) (consumption, error) {
	take := m.Quantity
	if b.quantity.Cmp(take) < 0 {
		take = b.quantity
	}
	used := consumption{shortfall: m.Quantity.Sub(take), unpriced: b.tainted}
	if take.IsZero() {
		return used, nil
	}
	sold, err := b.cost.mulRatio(take, b.quantity, true)
	if err != nil {
		return consumption{}, err
	}
	left, err := b.cost.mulRatio(b.quantity.Sub(take), b.quantity, true)
	if err != nil {
		return consumption{}, err
	}
	b.quantity = b.quantity.Sub(take)
	b.cost = left
	if b.quantity.IsZero() {
		b.cost, b.tainted = Interval{}, false
	}
	if !used.unpriced && used.shortfall.IsZero() {
		used.cost = &sold
	}
	return used, nil
}

func (b *poolBook) finish(l *Ledger) {
	pool := &Pool{Quantity: b.quantity}
	if !b.tainted {
		cost := b.cost
		pool.Cost = &cost
	}
	l.Pool = pool
}
