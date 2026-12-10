package solana

import (
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestAddressRoundTrip(t *testing.T) {
	literals := []string{
		"11111111111111111111111111111111",
		"So11111111111111111111111111111111111111112",
		"TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA",
		"7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU",
	}
	for _, literal := range literals {
		t.Run(literal, func(t *testing.T) {
			address, err := ParseAddress(literal)
			if err != nil {
				t.Fatalf("ParseAddress(%q): %v", literal, err)
			}
			if got := address.String(); got != literal {
				t.Fatalf("String() = %q, want %q", got, literal)
			}
		})
	}
}

func TestAddressZeroValue(t *testing.T) {
	var address Address
	if got, want := address.String(), "11111111111111111111111111111111"; got != want {
		t.Fatalf("zero String() = %q, want %q", got, want)
	}
	parsed, err := ParseAddress(address.String())
	if err != nil {
		t.Fatal(err)
	}
	if parsed != address {
		t.Fatal("zero address round trip changed value")
	}
}

func TestAddressInvalid(t *testing.T) {
	cases := []string{
		"",
		"0",
		"O0Il",
		"abc",
		"z",
		strings.Repeat("1", 31),
		strings.Repeat("1", 33),
		strings.Repeat("1", MaxAddressLength+1),
		"So1111111111111111111111111111111111111111!",
	}
	for _, literal := range cases {
		t.Run(literal, func(t *testing.T) {
			if _, err := ParseAddress(literal); !errors.Is(err, ErrInvalidAddress) {
				t.Fatalf("ParseAddress(%q) error = %v, want ErrInvalidAddress", literal, err)
			}
		})
	}
}

func TestAddressRandomRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	for i := 0; i < 100; i++ {
		var address Address
		for j := range address {
			address[j] = byte(rng.UintN(256))
		}
		parsed, err := ParseAddress(address.String())
		if err != nil {
			t.Fatalf("round trip %x: %v", address, err)
		}
		if parsed != address {
			t.Fatalf("round trip %x changed value to %x", address, parsed)
		}
	}
}
