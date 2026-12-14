// Package secret holds values that must never reach a log, an error or a
// response, such as the CoinGecko key or the RPC URL.
package secret

import (
	"fmt"
	"io"
	"log/slog"
)

// Redacted is what every printer shows in place of the value.
const Redacted = "[redacted]"

// Secret wraps a string and prints Redacted through fmt, encoding/json,
// encoding.TextMarshaler and log/slog. The only way to read it is Reveal.
//
// The value sits behind a pointer on purpose. fmt does not call methods on
// unexported struct fields and prints them by reflection, which would show a
// plain string; a pointer is printed as an address instead.
//
// A Secret cannot be filled from JSON or text: a key must come from the
// environment, never from a request.
type Secret struct {
	value *string
}

// New wraps value.
func New(value string) Secret {
	return Secret{value: &value}
}

// Reveal returns the value. Call it only where it is sent to its service.
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

// IsZero reports whether there is no value. It is the only thing that can be
// known without Reveal.
func (s Secret) IsZero() bool {
	return s.Reveal() == ""
}

// String implements fmt.Stringer.
func (Secret) String() string { return Redacted }

// GoString implements fmt.GoStringer, used by %#v.
func (Secret) GoString() string { return Redacted }

// Format implements fmt.Formatter so that no verb prints the value.
func (Secret) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, Redacted)
}

// MarshalText implements encoding.TextMarshaler.
func (Secret) MarshalText() ([]byte, error) { return []byte(Redacted), nil }

// MarshalJSON implements json.Marshaler.
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + Redacted + `"`), nil }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue(Redacted) }
