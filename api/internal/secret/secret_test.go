package secret

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const value = "CG-this-must-never-be-printed"

// holder keeps a secret the ways the code does: in an exported field, in an
// unexported one and behind a pointer.
type holder struct {
	Public  Secret
	private Secret
	Pointer *Secret
	Name    string
}

func newHolder() holder {
	pointed := New(value)
	return holder{Public: New(value), private: New(value), Pointer: &pointed, Name: "ok"}
}

func TestSecretIsRedactedWhateverThePrinter(t *testing.T) {
	s := New(value)
	h := newHolder()
	var buffer bytes.Buffer
	slog.New(slog.NewJSONHandler(&buffer, nil)).Info("config", "secret", s, "holder", h, "group", slog.GroupValue(slog.Any("inner", s)))
	slog.New(slog.NewTextHandler(&buffer, nil)).Info("config", "secret", s, "holder", h)
	marshaled, err := json.Marshal(map[string]any{"direct": s, "holder": h, "slice": []Secret{s}})
	if err != nil {
		t.Fatal(err)
	}

	outputs := map[string]string{
		"String":        s.String(),
		"GoString":      s.GoString(),
		"%v":            fmt.Sprintf("%v", s),
		"%+v":           fmt.Sprintf("%+v", s),
		"%#v":           fmt.Sprintf("%#v", s),
		"%s":            fmt.Sprintf("%s", s),
		"%q":            fmt.Sprintf("%q", s),
		"%x":            fmt.Sprintf("%x", s),
		"%d":            fmt.Sprintf("%d", s),
		"%T value":      fmt.Sprintf("%v", &s),
		"holder %v":     fmt.Sprintf("%v", h),
		"holder %+v":    fmt.Sprintf("%+v", h),
		"holder %#v":    fmt.Sprintf("%#v", h),
		"pointer %+v":   fmt.Sprintf("%+v", &h),
		"Println":       fmt.Sprintln(s, h),
		"error":         fmt.Errorf("could not call: %v: %w", s, errors.New("boom")).Error(),
		"slog":          buffer.String(),
		"json":          string(marshaled),
		"holder in map": fmt.Sprint(map[string]holder{"a": h}),
	}
	for name, output := range outputs {
		if strings.Contains(output, value) || strings.Contains(strings.ToLower(output), "cg-this") {
			t.Errorf("%s leaked the secret: %q", name, output)
		}
	}
	if got := fmt.Sprintf("%v|%s|%q", s, s, s); got != "[redacted]|[redacted]|[redacted]" {
		t.Fatalf("formatted = %q", got)
	}
}

func TestSecretHidesWhetherItIsSet(t *testing.T) {
	var unset Secret
	if unset.String() != Redacted || New("").String() != Redacted {
		t.Fatal("an empty secret must print like any other")
	}
	if !unset.IsZero() || !New("").IsZero() || New("x").IsZero() {
		t.Fatal("IsZero must report only whether there is a value")
	}
}

func TestRevealReturnsTheValue(t *testing.T) {
	if got := New(value).Reveal(); got != value {
		t.Fatalf("Reveal = %q", got)
	}
	if got := (Secret{}).Reveal(); got != "" {
		t.Fatalf("zero Reveal = %q", got)
	}
}

func TestSecretsAreIndependentCopies(t *testing.T) {
	a, b := New("a"), New("b")
	c := a
	if c.Reveal() != "a" || b.Reveal() != "b" {
		t.Fatal("copies must keep their own value")
	}
}

func TestSecretCannotBeDecodedFromJSON(t *testing.T) {
	var target struct{ Key Secret }
	if err := json.Unmarshal([]byte(`{"Key":"abc"}`), &target); err == nil {
		t.Fatalf("a secret must not be filled from untrusted JSON, got %q", target.Key.Reveal())
	}
}
