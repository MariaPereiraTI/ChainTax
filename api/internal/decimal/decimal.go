// Package decimal implements an immutable arbitrary-precision decimal used
// for money and token amounts. It performs no division and no rounding:
// operations either stay exact or fail.
package decimal

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

const (
	// MaxScale is the maximum number of decimal places supported.
	MaxScale = 36
	// MaxLiteralLength is the maximum length in bytes of a decimal literal.
	MaxLiteralLength = 128
)

var (
	// ErrInvalidDecimal reports a malformed literal or value.
	ErrInvalidDecimal = errors.New("invalid decimal")
	// ErrScaleTooLarge reports a scale above MaxScale.
	ErrScaleTooLarge = errors.New("decimal scale too large")
	// ErrLiteralTooLong reports a literal above MaxLiteralLength bytes.
	ErrLiteralTooLong = errors.New("decimal literal too long")
	// ErrPrecisionLoss reports a conversion that would need rounding.
	ErrPrecisionLoss = errors.New("decimal precision loss")
)

// Decimal is an immutable decimal number stored as unscaled * 10^-scale.
// The zero value is valid and represents zero.
type Decimal struct {
	unscaled *big.Int
	scale    int
}

// FromUnits returns the decimal unscaled * 10^-scale.
// The input is copied and never retained. A nil unscaled is treated as zero.
func FromUnits(unscaled *big.Int, scale int) (Decimal, error) {
	if scale < 0 {
		return Decimal{}, fmt.Errorf("%w: negative scale %d", ErrInvalidDecimal, scale)
	}
	if scale > MaxScale {
		return Decimal{}, fmt.Errorf("%w: scale %d exceeds %d", ErrScaleTooLarge, scale, MaxScale)
	}
	var u *big.Int
	if unscaled != nil {
		u = new(big.Int).Set(unscaled)
	}
	return Decimal{unscaled: u, scale: scale}, nil
}

// Parse parses a plain decimal literal such as "-12.345".
// It accepts an optional leading minus, digits and at most one decimal point;
// exponents, signs other than minus and whitespace are rejected.
func Parse(s string) (Decimal, error) {
	if len(s) > MaxLiteralLength {
		return Decimal{}, fmt.Errorf("%w: length %d exceeds %d", ErrLiteralTooLong, len(s), MaxLiteralLength)
	}
	if s == "" {
		return Decimal{}, fmt.Errorf("%w: empty literal", ErrInvalidDecimal)
	}

	literal := s
	negative := false
	if s[0] == '-' {
		negative = true
		s = s[1:]
		if s == "" {
			return Decimal{}, fmt.Errorf("%w: %q", ErrInvalidDecimal, literal)
		}
	}

	intPart, fracPart := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		intPart, fracPart = s[:dot], s[dot+1:]
		if intPart == "" || fracPart == "" {
			return Decimal{}, fmt.Errorf("%w: %q", ErrInvalidDecimal, literal)
		}
	}
	if intPart == "" || !isDigits(intPart) || !isDigits(fracPart) {
		return Decimal{}, fmt.Errorf("%w: %q", ErrInvalidDecimal, literal)
	}
	if len(fracPart) > MaxScale {
		return Decimal{}, fmt.Errorf("%w: scale %d exceeds %d", ErrScaleTooLarge, len(fracPart), MaxScale)
	}

	unscaled, ok := new(big.Int).SetString(intPart+fracPart, 10)
	if !ok {
		return Decimal{}, fmt.Errorf("%w: %q", ErrInvalidDecimal, literal)
	}
	if negative {
		unscaled.Neg(unscaled)
	}
	return Decimal{unscaled: unscaled, scale: len(fracPart)}, nil
}

// ToUnits converts the decimal to integer units at the given scale.
// It fails with ErrPrecisionLoss when the conversion would need rounding.
func (d Decimal) ToUnits(scale int) (*big.Int, error) {
	if scale < 0 {
		return nil, fmt.Errorf("%w: negative scale %d", ErrInvalidDecimal, scale)
	}
	if scale > MaxScale {
		return nil, fmt.Errorf("%w: scale %d exceeds %d", ErrScaleTooLarge, scale, MaxScale)
	}

	u := d.value()
	switch {
	case scale == d.scale:
		return u, nil
	case scale > d.scale:
		return u.Mul(u, pow10(scale-d.scale)), nil
	default:
		quotient, remainder := new(big.Int), new(big.Int)
		quotient.QuoRem(u, pow10(d.scale-scale), remainder)
		if remainder.Sign() != 0 {
			return nil, fmt.Errorf("%w: %s at scale %d", ErrPrecisionLoss, d.String(), scale)
		}
		return quotient, nil
	}
}

// Add returns d + other, aligned to the larger scale.
func (d Decimal) Add(other Decimal) Decimal {
	scale := max(d.scale, other.scale)
	sum := new(big.Int).Add(d.scaledUnits(scale), other.scaledUnits(scale))
	return Decimal{unscaled: sum, scale: scale}
}

// Sub returns d - other, aligned to the larger scale.
func (d Decimal) Sub(other Decimal) Decimal {
	scale := max(d.scale, other.scale)
	diff := new(big.Int).Sub(d.scaledUnits(scale), other.scaledUnits(scale))
	return Decimal{unscaled: diff, scale: scale}
}

// Mul returns d * other. It fails with ErrScaleTooLarge when the exact
// result would need more than MaxScale decimal places.
func (d Decimal) Mul(other Decimal) (Decimal, error) {
	scale := d.scale + other.scale
	if scale > MaxScale {
		return Decimal{}, fmt.Errorf("%w: product scale %d exceeds %d", ErrScaleTooLarge, scale, MaxScale)
	}
	product := new(big.Int).Mul(d.value(), other.value())
	return Decimal{unscaled: product, scale: scale}, nil
}

// Neg returns -d.
func (d Decimal) Neg() Decimal {
	return Decimal{unscaled: new(big.Int).Neg(d.value()), scale: d.scale}
}

// Cmp compares d and other and returns -1, 0 or +1.
func (d Decimal) Cmp(other Decimal) int {
	scale := max(d.scale, other.scale)
	return d.scaledUnits(scale).Cmp(other.scaledUnits(scale))
}

// Equal reports whether d and other represent the same value.
func (d Decimal) Equal(other Decimal) bool {
	return d.Cmp(other) == 0
}

// IsZero reports whether d represents zero.
func (d Decimal) IsZero() bool {
	return d.value().Sign() == 0
}

// Sign returns -1 for a negative value, 0 for zero and +1 for a positive value.
func (d Decimal) Sign() int {
	return d.value().Sign()
}

// String returns the plain decimal representation, without exponent.
func (d Decimal) String() string {
	return formatUnits(d.value(), d.scale)
}

// StringFixed returns the plain decimal representation with exactly scale
// fraction digits, padding with zeros. It fails with ErrPrecisionLoss when the
// value has more than scale fraction digits.
func (d Decimal) StringFixed(scale int) (string, error) {
	if scale < 0 {
		return "", fmt.Errorf("%w: negative scale %d", ErrInvalidDecimal, scale)
	}
	if scale > MaxScale {
		return "", fmt.Errorf("%w: scale %d exceeds %d", ErrScaleTooLarge, scale, MaxScale)
	}
	units, err := d.ToUnits(scale)
	if err != nil {
		return "", err
	}
	return formatUnits(units, scale), nil
}

// MarshalJSON encodes the decimal as a JSON string.
func (d Decimal) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// UnmarshalJSON accepts only a JSON string holding a decimal literal.
func (d *Decimal) UnmarshalJSON(data []byte) error {
	var literal string
	if err := json.Unmarshal(data, &literal); err != nil {
		return fmt.Errorf("%w: JSON value must be a string", ErrInvalidDecimal)
	}
	parsed, err := Parse(literal)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// MarshalText encodes the decimal as a plain decimal literal.
func (d Decimal) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalText parses a plain decimal literal.
func (d *Decimal) UnmarshalText(text []byte) error {
	parsed, err := Parse(string(text))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// value returns a fresh copy of the unscaled value, treating a nil as zero.
func (d Decimal) value() *big.Int {
	if d.unscaled == nil {
		return new(big.Int)
	}
	return new(big.Int).Set(d.unscaled)
}

// scaledUnits returns a fresh unscaled value represented at target scale.
// target must be at least d.scale and at most MaxScale.
func (d Decimal) scaledUnits(target int) *big.Int {
	u := d.value()
	if target == d.scale {
		return u
	}
	return u.Mul(u, pow10(target-d.scale))
}

// formatUnits renders a signed unscaled value at the given scale without
// trimming trailing zeros.
func formatUnits(units *big.Int, scale int) string {
	value := new(big.Int).Set(units)
	negative := value.Sign() < 0
	if negative {
		value.Abs(value)
	}
	digits := value.String()
	if scale > 0 {
		if len(digits) <= scale {
			digits = strings.Repeat("0", scale-len(digits)+1) + digits
		}
		split := len(digits) - scale
		digits = digits[:split] + "." + digits[split:]
	}
	if negative {
		return "-" + digits
	}
	return digits
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}
