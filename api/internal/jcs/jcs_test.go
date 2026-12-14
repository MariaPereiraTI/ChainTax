package jcs

import (
	"errors"
	"testing"
)

func TestCanonicalizeSortsKeysByUTF16CodeUnits(t *testing.T) {
	// Vector from RFC 8785, section 3.2.3.
	input := `{
	  "\u20ac": "Euro Sign",
	  "\r": "Carriage Return",
	  "\ufb33": "Hebrew Letter Dalet With Dagesh",
	  "1": "One",
	  "\ud83d\ude00": "Emoji: Grinning Face",
	  "\u0080": "Control",
	  "\u00f6": "Latin Small Letter O With Diaeresis"
	}`
	want := "{\"\\r\":\"Carriage Return\",\"1\":\"One\",\"\u0080\":\"Control\",\"\u00f6\":\"Latin Small Letter O With Diaeresis\"," +
		"\"\u20ac\":\"Euro Sign\",\"\U0001F600\":\"Emoji: Grinning Face\",\"\ufb33\":\"Hebrew Letter Dalet With Dagesh\"}"
	assertCanonical(t, input, want)
}

func TestCanonicalizeEscapesOnlyWhatRFC8785Requires(t *testing.T) {
	input := `["\u0000\u001f\u007f", "\"\\\/\b\f\n\r\t", "\u00e9\u2028€"]`
	want := "[\"\\u0000\\u001f\u007f\",\"\\\"\\\\/\\b\\f\\n\\r\\t\",\"é\u2028€\"]"
	assertCanonical(t, input, want)
}

func TestCanonicalizeNestedValuesAndWhitespace(t *testing.T) {
	input := " { \"b\" : [ 1 , { \"z\" : null , \"a\" : true } ] , \"a\" : { } , \"c\" : [ ] , \"d\" : false } "
	want := `{"a":{},"b":[1,{"a":true,"z":null}],"c":[],"d":false}`
	assertCanonical(t, input, want)
}

func TestCanonicalizeSafeIntegers(t *testing.T) {
	cases := map[string]string{
		"0":                 "0",
		"-0":                "0",
		"42":                "42",
		"-17":               "-17",
		"9007199254740991":  "9007199254740991",
		"-9007199254740991": "-9007199254740991",
	}
	for input, want := range cases {
		assertCanonical(t, input, want)
	}
}

func TestCanonicalizeRejectsNumbersThatNeedFloatingPoint(t *testing.T) {
	for _, input := range []string{"1.5", "1e3", "1E-2", "0.0", "9007199254740992", "-9007199254740992", "123456789012345678901234567890"} {
		t.Run(input, func(t *testing.T) {
			if _, err := Canonicalize([]byte(input)); !errors.Is(err, ErrUnsupportedNumber) {
				t.Fatalf("error = %v, want ErrUnsupportedNumber", err)
			}
		})
	}
}

func TestCanonicalizeRejectsDuplicateKeys(t *testing.T) {
	for _, input := range []string{`{"a":1,"a":2}`, `{"x":{"a":1,"a":1}}`} {
		if _, err := Canonicalize([]byte(input)); !errors.Is(err, ErrDuplicateKey) {
			t.Fatalf("%s: error = %v, want ErrDuplicateKey", input, err)
		}
	}
}

func TestCanonicalizeRejectsInvalidInput(t *testing.T) {
	cases := map[string]string{
		"empty":          "",
		"trailing value": `{} {}`,
		"trailing comma": `[1,]`,
		"missing comma":  `[1 2]`,
		"bare word":      `nope`,
		"unclosed":       `{"a":1`,
		"single quotes":  `{'a':1}`,
		"not utf8":       "\"\xff\"",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Canonicalize([]byte(input)); !errors.Is(err, ErrInvalidJSON) {
				t.Fatalf("error = %v, want ErrInvalidJSON", err)
			}
		})
	}
}

func TestCanonicalizeIsIdempotent(t *testing.T) {
	input := `{"amount":"12.500000","tags":["b","a"],"n":3,"nested":{"y":"\u00e9","x":null}}`
	first, err := Canonicalize([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Canonicalize(first)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("not idempotent:\n%s\n%s", first, second)
	}
}

func TestMarshalCanonicalizesGoValues(t *testing.T) {
	value := struct {
		Zeta  string            `json:"zeta"`
		Alpha map[string]string `json:"alpha"`
		Count int               `json:"count"`
	}{Zeta: "<&>", Alpha: map[string]string{"b": "2", "a": "1"}, Count: 7}
	got, err := Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	// encoding/json escapes <, & and > as \u003c; JCS writes them as is.
	if want := `{"alpha":{"a":"1","b":"2"},"count":7,"zeta":"<&>"}`; string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestMarshalRejectsFloats(t *testing.T) {
	if _, err := Marshal(map[string]float64{"price": 1.25}); !errors.Is(err, ErrUnsupportedNumber) {
		t.Fatalf("error = %v, want ErrUnsupportedNumber", err)
	}
}

func FuzzCanonicalize(f *testing.F) {
	for _, seed := range []string{`{"b":1,"a":[true,null,"x"]}`, `"\u0001é"`, `[]`, `-0`, `{"a":{"a":{}}}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		first, err := Canonicalize([]byte(input))
		if err != nil {
			return
		}
		second, err := Canonicalize(first)
		if err != nil {
			t.Fatalf("canonical output does not parse: %s: %v", first, err)
		}
		if string(first) != string(second) {
			t.Fatalf("not idempotent: %s -> %s", first, second)
		}
	})
}

func assertCanonical(t *testing.T, input, want string) {
	t.Helper()
	got, err := Canonicalize([]byte(input))
	if err != nil {
		t.Fatalf("Canonicalize(%s): %v", input, err)
	}
	if string(got) != want {
		t.Fatalf("Canonicalize(%s)\n got %s\nwant %s", input, got, want)
	}
}
