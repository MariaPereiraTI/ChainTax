package prices

import (
	"testing"

	"chaintax/api/internal/decimal"
)

func mustDecimal(t *testing.T, literal string) decimal.Decimal {
	t.Helper()
	value, err := decimal.Parse(literal)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestQuoteValue(t *testing.T) {
	cases := []struct {
		name                      string
		amount, point, lo, hi     string
		wantPoint, wantLo, wantHi string
	}{
		{name: "contract example", amount: "1.500000000", point: "142.10", lo: "141.80", hi: "142.90",
			wantPoint: "213.150000", wantLo: "212.700000", wantHi: "214.350000"},
		{name: "half goes down to even", amount: "0.000001", point: "0.5", lo: "0.5", hi: "0.5",
			wantPoint: "0.000000", wantLo: "0.000000", wantHi: "0.000001"},
		{name: "half goes up to even", amount: "0.000001", point: "1.5", lo: "1.5", hi: "1.5",
			wantPoint: "0.000002", wantLo: "0.000001", wantHi: "0.000002"},
		{name: "above half goes up", amount: "0.000001", point: "2.500001", lo: "2.500001", hi: "2.500001",
			wantPoint: "0.000003", wantLo: "0.000002", wantHi: "0.000003"},
		{name: "the range never narrows", amount: "0.000005000", point: "60.2", lo: "59.69", hi: "60.53",
			wantPoint: "0.000301", wantLo: "0.000298", wantHi: "0.000303"},
		{name: "large amount stays exact", amount: "123456789012.345678", point: "0.999806", lo: "0.999771", hi: "0.999887",
			wantPoint: "123432838395.277283", wantLo: "123428517407.661850", wantHi: "123442838395.187283"},
		{name: "zero", amount: "0", point: "60.2", lo: "59.69", hi: "60.53",
			wantPoint: "0.000000", wantLo: "0.000000", wantHi: "0.000000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			quote := &Quote{Point: mustDecimal(t, tc.point), Lo: mustDecimal(t, tc.lo), Hi: mustDecimal(t, tc.hi)}

			got, err := quote.Value(mustDecimal(t, tc.amount))
			if err != nil {
				t.Fatal(err)
			}

			if got.Point.String() != tc.wantPoint || got.Lo.String() != tc.wantLo || got.Hi.String() != tc.wantHi {
				t.Fatalf("value = %s [%s, %s], want %s [%s, %s]",
					got.Point, got.Lo, got.Hi, tc.wantPoint, tc.wantLo, tc.wantHi)
			}
		})
	}
}

func TestQuoteValueRejectsWhatItCannotRender(t *testing.T) {
	quote := &Quote{Point: mustDecimal(t, "0.0000000001"), Lo: mustDecimal(t, "0.0000000001"), Hi: mustDecimal(t, "0.0000000001")}
	cases := map[string]string{
		"negative amount":          "-1",
		"product beyond max scale": "0.000000000000000000000000000001",
	}
	for name, amount := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := quote.Value(mustDecimal(t, amount)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
