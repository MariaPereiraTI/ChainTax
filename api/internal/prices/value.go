package prices

import (
	"errors"
	"math/big"

	"chaintax/api/internal/decimal"
)

// ValueDecimals is the number of fraction digits of every USD value.
const ValueDecimals = 6

// Value is what an amount was worth in USD.
type Value struct {
	Point decimal.Decimal
	Lo    decimal.Decimal
	Hi    decimal.Decimal
}

type rounding int

const (
	roundHalfEven rounding = iota
	roundDown
	roundUp
)

// Value multiplies an amount by the quote. Point is rounded half to even, Lo
// down and Hi up, so rounding never narrows the range. The amount is a
// quantity and must not be negative.
func (q *Quote) Value(amount decimal.Decimal) (Value, error) {
	if amount.Sign() < 0 {
		return Value{}, errors.New("prices: negative amount")
	}
	point, err := times(amount, q.Point, roundHalfEven)
	if err != nil {
		return Value{}, err
	}
	lo, err := times(amount, q.Lo, roundDown)
	if err != nil {
		return Value{}, err
	}
	hi, err := times(amount, q.Hi, roundUp)
	if err != nil {
		return Value{}, err
	}
	return Value{Point: point, Lo: lo, Hi: hi}, nil
}

// times returns amount x price at ValueDecimals fraction digits. Both are
// non-negative.
func times(amount, price decimal.Decimal, mode rounding) (decimal.Decimal, error) {
	product, err := amount.Mul(price)
	if err != nil {
		return decimal.Decimal{}, err
	}
	units, err := product.ToUnits(decimal.MaxScale)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return decimal.FromUnits(divide(units, pow10(decimal.MaxScale-ValueDecimals), mode), ValueDecimals)
}

// divide returns units / step rounded by mode. Both are non-negative.
func divide(units, step *big.Int, mode rounding) *big.Int {
	quotient, remainder := new(big.Int).QuoRem(units, step, new(big.Int))

	up := false
	switch mode {
	case roundUp:
		up = remainder.Sign() > 0
	case roundHalfEven:
		half := new(big.Int).Lsh(remainder, 1).Cmp(step)
		up = half > 0 || (half == 0 && quotient.Bit(0) == 1)
	}
	if up {
		quotient.Add(quotient, big.NewInt(1))
	}
	return quotient
}
