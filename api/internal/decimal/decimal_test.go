package decimal

import (
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"
)

func mustParse(t *testing.T, s string) Decimal {
	t.Helper()
	d, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return d
}

func TestParseValid(t *testing.T) {
	cases := []struct {
		literal string
		want    string
		sign    int
	}{
		{"0", "0", 0},
		{"-0", "0", 0},
		{"-0.000", "0.000", 0},
		{"1", "1", 1},
		{"-1", "-1", -1},
		{"1.5", "1.5", 1},
		{"-1.5", "-1.5", -1},
		{"007.10", "7.10", 1},
		{"0.000000001", "0.000000001", 1},
		{"18446744073709551615", "18446744073709551615", 1},
		{"18446744073709551616", "18446744073709551616", 1},
		{"0." + strings.Repeat("1", MaxScale), "0." + strings.Repeat("1", MaxScale), 1},
	}
	for _, tc := range cases {
		t.Run(tc.literal, func(t *testing.T) {
			d := mustParse(t, tc.literal)
			if got := d.String(); got != tc.want {
				t.Fatalf("String() = %q, want %q", got, tc.want)
			}
			if got := d.Sign(); got != tc.sign {
				t.Fatalf("Sign() = %d, want %d", got, tc.sign)
			}
			if got := d.IsZero(); got != (tc.sign == 0) {
				t.Fatalf("IsZero() = %t, want %t", got, tc.sign == 0)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	literals := []string{
		"", "-", ".", "+", "+1", "-+1", "--1", "-.", ".5", "5.",
		" 1", "1 ", "1.0 ", "1 0", "1,5", "1..2", "1.", "1e9", "1E9",
		"NaN", "Inf", "-Inf", "0x10", "abc", "1_000", "１",
	}
	for _, literal := range literals {
		t.Run(literal, func(t *testing.T) {
			if _, err := Parse(literal); !errors.Is(err, ErrInvalidDecimal) {
				t.Fatalf("Parse(%q) error = %v, want ErrInvalidDecimal", literal, err)
			}
		})
	}
}

func TestParseLimits(t *testing.T) {
	long := strings.Repeat("1", MaxLiteralLength+1)
	if _, err := Parse(long); !errors.Is(err, ErrLiteralTooLong) {
		t.Fatalf("long literal error = %v, want ErrLiteralTooLong", err)
	}
	if _, err := Parse(strings.Repeat("1", MaxLiteralLength)); err != nil {
		t.Fatalf("literal at limit: %v", err)
	}

	tooManyDecimals := "0." + strings.Repeat("1", MaxScale+1)
	if _, err := Parse(tooManyDecimals); !errors.Is(err, ErrScaleTooLarge) {
		t.Fatalf("scale error = %v, want ErrScaleTooLarge", err)
	}
}

func TestFromUnits(t *testing.T) {
	one, err := FromUnits(big.NewInt(1), 9)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := one.String(), "0.000000001"; got != want {
		t.Fatalf("1 lamport = %q, want %q", got, want)
	}

	maxU64 := new(big.Int).SetUint64(^uint64(0))
	d, err := FromUnits(maxU64, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.String(), "18446744073709551615"; got != want {
		t.Fatalf("max u64 = %q, want %q", got, want)
	}
	units, err := d.ToUnits(0)
	if err != nil {
		t.Fatal(err)
	}
	if units.Cmp(maxU64) != 0 {
		t.Fatalf("max u64 round trip = %s, want %s", units, maxU64)
	}

	aboveU64 := new(big.Int).Add(maxU64, big.NewInt(1))
	d, err = FromUnits(aboveU64, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.String(), "18446744073709551616"; got != want {
		t.Fatalf("above u64 = %q, want %q", got, want)
	}

	if _, err := FromUnits(nil, 0); err != nil {
		t.Fatalf("nil units: %v", err)
	}
	if _, err := FromUnits(nil, -1); !errors.Is(err, ErrInvalidDecimal) {
		t.Fatalf("negative scale error = %v, want ErrInvalidDecimal", err)
	}
	if _, err := FromUnits(nil, MaxScale+1); !errors.Is(err, ErrScaleTooLarge) {
		t.Fatalf("large scale error = %v, want ErrScaleTooLarge", err)
	}
}

func TestFromUnitsCopiesInput(t *testing.T) {
	source := big.NewInt(123)
	d, err := FromUnits(source, 2)
	if err != nil {
		t.Fatal(err)
	}
	source.SetInt64(999)
	if got, want := d.String(), "1.23"; got != want {
		t.Fatalf("decimal changed after source mutation: got %q, want %q", got, want)
	}
}

func TestAddSub(t *testing.T) {
	a := mustParse(t, "1.23")
	b := mustParse(t, "4.5678")

	sum := a.Add(b)
	if got, want := sum.String(), "5.7978"; got != want {
		t.Fatalf("a+b = %q, want %q", got, want)
	}
	if got := sum.Sub(b); !got.Equal(a) {
		t.Fatalf("a+b-b = %s, want %s", got, a)
	}
	if got := a.Sub(b); got.String() != "-3.3378" {
		t.Fatalf("a-b = %q, want %q", got, "-3.3378")
	}

	if got := mustParse(t, "0.1").Add(mustParse(t, "0.2")); got.String() != "0.3" {
		t.Fatalf("0.1+0.2 = %q, want 0.3", got)
	}
}

func TestMul(t *testing.T) {
	product, err := mustParse(t, "1.5").Mul(mustParse(t, "2.25"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := product.String(), "3.375"; got != want {
		t.Fatalf("1.5*2.25 = %q, want %q", got, want)
	}

	largest := mustParse(t, "0."+strings.Repeat("1", MaxScale))
	if _, err := largest.Mul(mustParse(t, "0.1")); !errors.Is(err, ErrScaleTooLarge) {
		t.Fatalf("mul scale overflow error = %v, want ErrScaleTooLarge", err)
	}
}

func TestNegCmpEqual(t *testing.T) {
	d := mustParse(t, "1.50")
	if got := d.Neg().String(); got != "-1.50" {
		t.Fatalf("Neg() = %q, want %q", got, "-1.50")
	}
	if !d.Equal(mustParse(t, "1.5")) {
		t.Fatal("1.50 should equal 1.5")
	}
	if d.Cmp(mustParse(t, "1.4")) != 1 {
		t.Fatal("1.50 should be greater than 1.4")
	}
	if d.Cmp(mustParse(t, "1.6")) != -1 {
		t.Fatal("1.50 should be less than 1.6")
	}
	if d.Cmp(d) != 0 {
		t.Fatal("value should compare equal to itself")
	}
}

func TestToUnits(t *testing.T) {
	d := mustParse(t, "1.234")

	exact, err := d.ToUnits(3)
	if err != nil {
		t.Fatal(err)
	}
	if exact.Cmp(big.NewInt(1234)) != 0 {
		t.Fatalf("ToUnits(3) = %s, want 1234", exact)
	}

	scaled, err := d.ToUnits(5)
	if err != nil {
		t.Fatal(err)
	}
	if scaled.Cmp(big.NewInt(123400)) != 0 {
		t.Fatalf("ToUnits(5) = %s, want 123400", scaled)
	}

	if _, err := d.ToUnits(2); !errors.Is(err, ErrPrecisionLoss) {
		t.Fatalf("ToUnits(2) error = %v, want ErrPrecisionLoss", err)
	}
	if _, err := d.ToUnits(-1); !errors.Is(err, ErrInvalidDecimal) {
		t.Fatalf("ToUnits(-1) error = %v, want ErrInvalidDecimal", err)
	}
	if _, err := d.ToUnits(MaxScale + 1); !errors.Is(err, ErrScaleTooLarge) {
		t.Fatalf("ToUnits(MaxScale+1) error = %v, want ErrScaleTooLarge", err)
	}

	zero := mustParse(t, "-0.00")
	units, err := zero.ToUnits(2)
	if err != nil {
		t.Fatal(err)
	}
	if units.Sign() != 0 {
		t.Fatalf("ToUnits of -0.00 = %s, want 0", units)
	}
}

func TestStringFixed(t *testing.T) {
	cases := []struct {
		units int64
		scale int
		fixed int
		want  string
	}{
		{1500000000, 9, 9, "1.500000000"},
		{0, 9, 9, "0.000000000"},
		{-1, 9, 9, "-0.000000001"},
		{123, 2, 4, "1.2300"},
		{5, 0, 9, "5.000000000"},
	}
	for _, c := range cases {
		value, err := FromUnits(big.NewInt(c.units), c.scale)
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.StringFixed(c.fixed)
		if err != nil {
			t.Fatalf("%d@%d: %v", c.units, c.scale, err)
		}
		if got != c.want {
			t.Fatalf("%d@%d fixed %d = %q, want %q", c.units, c.scale, c.fixed, got, c.want)
		}
	}

	if _, err := mustParse(t, "1.234").StringFixed(2); !errors.Is(err, ErrPrecisionLoss) {
		t.Fatalf("error = %v, want ErrPrecisionLoss", err)
	}
	if _, err := mustParse(t, "1").StringFixed(-1); !errors.Is(err, ErrInvalidDecimal) {
		t.Fatalf("error = %v, want ErrInvalidDecimal", err)
	}
	if _, err := mustParse(t, "1").StringFixed(MaxScale + 1); !errors.Is(err, ErrScaleTooLarge) {
		t.Fatalf("error = %v, want ErrScaleTooLarge", err)
	}
}

func TestZeroValue(t *testing.T) {
	var d Decimal
	if !d.IsZero() || d.Sign() != 0 {
		t.Fatal("zero value should be zero")
	}
	if got, want := d.String(), "0"; got != want {
		t.Fatalf("zero value String() = %q, want %q", got, want)
	}
	if got, want := d.Add(mustParse(t, "1.5")).String(), "1.5"; got != want {
		t.Fatalf("zero + 1.5 = %q, want %q", got, want)
	}
	units, err := d.ToUnits(0)
	if err != nil {
		t.Fatal(err)
	}
	if units.Sign() != 0 {
		t.Fatalf("zero ToUnits() = %s, want 0", units)
	}
}

func TestImmutability(t *testing.T) {
	d := mustParse(t, "2.50")
	before := d.String()

	_ = d.Add(mustParse(t, "1"))
	_ = d.Sub(mustParse(t, "1"))
	_ = d.Neg()
	_ = d.Cmp(mustParse(t, "99"))
	_ = d.Equal(mustParse(t, "2.5"))
	if got := d.String(); got != before {
		t.Fatalf("receiver mutated: got %q, want %q", got, before)
	}

	units, err := d.ToUnits(2)
	if err != nil {
		t.Fatal(err)
	}
	units.SetInt64(0)
	if got := d.String(); got != before {
		t.Fatalf("decimal changed after ToUnits result mutation: got %q, want %q", got, before)
	}
}

func TestJSON(t *testing.T) {
	type payload struct {
		Amount Decimal `json:"amount"`
	}

	encoded, err := json.Marshal(payload{Amount: mustParse(t, "12.500000")})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(encoded), `{"amount":"12.500000"}`; got != want {
		t.Fatalf("Marshal = %s, want %s", got, want)
	}

	var decoded payload
	if err := json.Unmarshal([]byte(`{"amount":"-0.25"}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if got, want := decoded.Amount.String(), "-0.25"; got != want {
		t.Fatalf("Unmarshal = %q, want %q", got, want)
	}

	var zeroDec payload
	if err := json.Unmarshal([]byte(`{"amount":"-0"}`), &zeroDec); err != nil {
		t.Fatal(err)
	}
	if !zeroDec.Amount.IsZero() {
		t.Fatal("-0 should decode as zero")
	}

	for _, bad := range []string{
		`{"amount":1.5}`,
		`{"amount":null}`,
		`{"amount":true}`,
		`{"amount":{"value":"1"}}`,
		`{"amount":"1e9"}`,
	} {
		var target payload
		if err := json.Unmarshal([]byte(bad), &target); !errors.Is(err, ErrInvalidDecimal) {
			t.Fatalf("Unmarshal(%s) error = %v, want ErrInvalidDecimal", bad, err)
		}
	}
}

func TestText(t *testing.T) {
	d := mustParse(t, "-3.140")
	text, err := d.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(text), "-3.140"; got != want {
		t.Fatalf("MarshalText = %q, want %q", got, want)
	}

	var decoded Decimal
	if err := decoded.UnmarshalText(text); err != nil {
		t.Fatal(err)
	}
	if !decoded.Equal(d) {
		t.Fatalf("UnmarshalText = %s, want %s", decoded, d)
	}

	if err := decoded.UnmarshalText([]byte("1e9")); !errors.Is(err, ErrInvalidDecimal) {
		t.Fatalf("UnmarshalText error = %v, want ErrInvalidDecimal", err)
	}
}

func FuzzParse(f *testing.F) {
	seeds := []string{
		"0", "-0", "1", "-1", "1.5", "0.000000001", "-12.345",
		"18446744073709551615", "0." + strings.Repeat("9", MaxScale),
		"", "-", ".", "+1", "1e9", "NaN", strings.Repeat("1", MaxLiteralLength+1),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, literal string) {
		d, err := Parse(literal)
		if err != nil {
			return
		}
		reparsed, err := Parse(d.String())
		if err != nil {
			t.Fatalf("String() %q does not parse: %v", d.String(), err)
		}
		if !reparsed.Equal(d) {
			t.Fatalf("round trip changed value: %s != %s", reparsed, d)
		}
	})
}
