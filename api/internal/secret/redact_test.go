package secret

import (
	"strings"
	"testing"
)

func TestRedactorReplacesEveryOccurrence(t *testing.T) {
	r := NewRedactor("tok-abcdef", "host.example")

	got := r.Apply("a tok-abcdef b host.example c tok-abcdef")

	if got != "a [redacted] b [redacted] c [redacted]" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactorReplacesTheLongestValueFirst(t *testing.T) {
	// "https://h/p?k=v" contains "h" and "v" parts; a short one must not leave
	// the rest of the longer one behind.
	r := NewRedactor("secret-token", "secret-token-with-suffix")

	got := r.Apply("x secret-token-with-suffix y")

	if strings.Contains(got, "suffix") || got != "x [redacted] y" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactorIgnoresValuesTooShortToBeSecret(t *testing.T) {
	r := NewRedactor("", "a", "ab", "abc")

	if got := r.Apply("abc abc ab a"); got != "abc abc ab a" {
		t.Fatalf("a short value would blank ordinary text: %q", got)
	}
}

func TestZeroRedactorChangesNothing(t *testing.T) {
	var r Redactor
	if got := r.Apply("unchanged"); got != "unchanged" {
		t.Fatalf("got %q", got)
	}
}

func TestURLPartsCoversWhatIdentifiesTheEndpoint(t *testing.T) {
	raw := "https://small-name.solana-mainnet.quiknode.pro:8443/v2/AbCdEfGhIjKl?api-key=queryvalue&x=1"
	r := NewRedactor(URLParts(raw)...)

	got := r.Apply(`Post "` + raw + `": dial tcp: lookup small-name.solana-mainnet.quiknode.pro: no such host; header AbCdEfGhIjKl; query queryvalue`)

	for _, leaked := range []string{"small-name", "quiknode", "AbCdEfGhIjKl", "queryvalue", "8443"} {
		if strings.Contains(got, leaked) {
			t.Errorf("%q survived in %q", leaked, got)
		}
	}
}

func TestURLPartsOfAnInvalidURLIsEmpty(t *testing.T) {
	if parts := URLParts("://bad"); len(parts) != 1 || parts[0] != "://bad" {
		t.Fatalf("parts = %v, want the raw text itself", parts)
	}
	if parts := URLParts(""); len(parts) != 0 {
		t.Fatalf("parts = %v", parts)
	}
}

func TestCleanKeepsUntrustedTextOnOneShortLine(t *testing.T) {
	got := Clean("line one\nline two\r\x1b[31mred\x00" + strings.Repeat("é", 400))

	if strings.ContainsAny(got, "\n\r\x1b\x00") {
		t.Fatalf("control characters survived: %q", got)
	}
	if n := len([]rune(got)); n > MaxCleanRunes+1 {
		t.Fatalf("%d runes, want at most %d plus an ellipsis", n, MaxCleanRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("a cut text must say so: %q", got[len(got)-10:])
	}
	if Clean("short and fine") != "short and fine" {
		t.Fatal("a clean text must not change")
	}
}
