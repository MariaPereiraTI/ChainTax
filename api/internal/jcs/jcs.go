// Package jcs serializes JSON in the JSON Canonicalization Scheme (RFC 8785),
// the form ChainTax hashes before sealing a record.
//
// RFC 8785 writes numbers the way ECMAScript formats an IEEE 754 double. The
// project never uses floating point, and every amount travels as a decimal
// string, so this package accepts only integers in the range where a double is
// exact. Their canonical form is plain decimal digits, which needs no float.
package jcs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// MaxSafeInteger is the largest integer a double holds exactly (2^53 - 1).
const MaxSafeInteger = 1<<53 - 1

var (
	// ErrInvalidJSON reports input that is not one well-formed JSON value.
	ErrInvalidJSON = errors.New("jcs: invalid JSON")
	// ErrDuplicateKey reports an object with the same key twice, which
	// RFC 8785 (through I-JSON) forbids.
	ErrDuplicateKey = errors.New("jcs: duplicate object key")
	// ErrUnsupportedNumber reports a number with a fraction, an exponent or a
	// magnitude above MaxSafeInteger. Such values must travel as strings.
	ErrUnsupportedNumber = errors.New("jcs: number is not a safe integer")
)

// safeIntegerPattern is the JSON integer grammar without leading zeros.
var safeIntegerPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

// Canonicalize returns the RFC 8785 form of one JSON value.
func Canonicalize(raw []byte) ([]byte, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%w: not UTF-8", ErrInvalidJSON)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	var out bytes.Buffer
	if err := writeValue(&out, decoder); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: data after the value", ErrInvalidJSON)
	}
	return out.Bytes(), nil
}

// Marshal encodes value with encoding/json and canonicalizes the result.
func Marshal(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("jcs: marshal: %w", err)
	}
	return Canonicalize(raw)
}

func writeValue(out *bytes.Buffer, decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	switch value := token.(type) {
	case json.Delim:
		switch value {
		case '{':
			return writeObject(out, decoder)
		case '[':
			return writeArray(out, decoder)
		default:
			return fmt.Errorf("%w: unexpected %q", ErrInvalidJSON, value)
		}
	case string:
		writeString(out, value)
	case json.Number:
		return writeNumber(out, value)
	case bool:
		out.WriteString(strconv.FormatBool(value))
	case nil:
		out.WriteString("null")
	default:
		return fmt.Errorf("%w: unexpected token %T", ErrInvalidJSON, token)
	}
	return nil
}

type member struct {
	key   string
	order []uint16
	value []byte
}

// writeObject sorts members by the UTF-16 code units of their keys, as
// RFC 8785 section 3.2.3 requires.
func writeObject(out *bytes.Buffer, decoder *json.Decoder) error {
	var members []member
	seen := map[string]struct{}{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidJSON, err)
		}
		key, ok := token.(string)
		if !ok {
			return fmt.Errorf("%w: object key is not a string", ErrInvalidJSON)
		}
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("%w: %q", ErrDuplicateKey, key)
		}
		seen[key] = struct{}{}

		var value bytes.Buffer
		if err := writeValue(&value, decoder); err != nil {
			return err
		}
		members = append(members, member{key: key, order: utf16.Encode([]rune(key)), value: value.Bytes()})
	}
	if _, err := decoder.Token(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}

	slices.SortFunc(members, func(a, b member) int { return slices.Compare(a.order, b.order) })
	out.WriteByte('{')
	for i, m := range members {
		if i > 0 {
			out.WriteByte(',')
		}
		writeString(out, m.key)
		out.WriteByte(':')
		out.Write(m.value)
	}
	out.WriteByte('}')
	return nil
}

func writeArray(out *bytes.Buffer, decoder *json.Decoder) error {
	out.WriteByte('[')
	for first := true; decoder.More(); first = false {
		if !first {
			out.WriteByte(',')
		}
		if err := writeValue(out, decoder); err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	out.WriteByte(']')
	return nil
}

func writeNumber(out *bytes.Buffer, number json.Number) error {
	text := number.String()
	if !safeIntegerPattern.MatchString(text) {
		return fmt.Errorf("%w: %s", ErrUnsupportedNumber, text)
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value > MaxSafeInteger || value < -MaxSafeInteger {
		return fmt.Errorf("%w: %s", ErrUnsupportedNumber, text)
	}
	// FormatInt drops the sign of -0, as ECMAScript does.
	out.WriteString(strconv.FormatInt(value, 10))
	return nil
}

// shortEscapes are the two-character escapes ECMAScript JSON.stringify uses.
var shortEscapes = map[rune]string{
	'"':  `\"`,
	'\\': `\\`,
	'\b': `\b`,
	'\f': `\f`,
	'\n': `\n`,
	'\r': `\r`,
	'\t': `\t`,
}

// firstPrintable is the first code point written without an escape.
const firstPrintable = 0x20

// writeString escapes only what RFC 8785 section 3.2.2.2 requires and writes
// every other character as UTF-8, including "/" and non-ASCII.
func writeString(out *bytes.Buffer, value string) {
	var text strings.Builder
	text.WriteByte('"')
	for _, r := range value {
		if escape, ok := shortEscapes[r]; ok {
			text.WriteString(escape)
			continue
		}
		if r < firstPrintable {
			fmt.Fprintf(&text, `\u%04x`, r)
			continue
		}
		text.WriteRune(r)
	}
	text.WriteByte('"')
	out.WriteString(text.String())
}
