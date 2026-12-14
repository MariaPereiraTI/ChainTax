package secret

import (
	"net/url"
	"sort"
	"strings"
	"unicode"
)

const (
	// minRedactLength keeps a short value, such as "v2", from blanking
	// ordinary text.
	minRedactLength = 4
	// MaxCleanRunes bounds text that came from outside before it is logged.
	MaxCleanRunes = 300
)

// Redactor replaces known secret values in text that is about to be logged or
// returned, such as an error that an upstream filled with the request it got.
type Redactor struct {
	// values are ordered longest first, so that a value that contains another
	// is replaced whole.
	values []string
}

// NewRedactor returns a Redactor for values; those shorter than
// minRedactLength are ignored.
func NewRedactor(values ...string) Redactor {
	var kept []string
	seen := map[string]bool{}
	for _, value := range values {
		if len(value) >= minRedactLength && !seen[value] {
			seen[value] = true
			kept = append(kept, value)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return len(kept[i]) > len(kept[j]) })
	return Redactor{values: kept}
}

// Apply returns text with every known value replaced by Redacted.
func (r Redactor) Apply(text string) string {
	for _, value := range r.values {
		text = strings.ReplaceAll(text, value, Redacted)
	}
	return text
}

// URLParts returns what identifies an endpoint and must stay out of logs: the
// whole URL, its host with and without the port, query values and path
// segments.
func URLParts(rawURL string) []string {
	if rawURL == "" {
		return nil
	}
	parts := []string{rawURL}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return parts
	}
	parts = append(parts, parsed.Host, parsed.Hostname(), parsed.Port())
	for _, values := range parsed.Query() {
		parts = append(parts, values...)
	}
	for _, segment := range strings.Split(parsed.EscapedPath(), "/") {
		parts = append(parts, segment)
		if unescaped, err := url.PathUnescape(segment); err == nil {
			parts = append(parts, unescaped)
		}
	}
	return parts
}

// Clean makes text from outside safe to put in one log line: control
// characters become spaces and a long text is cut.
func Clean(text string) string {
	runes := make([]rune, 0, len(text))
	for _, r := range text {
		if unicode.IsControl(r) {
			r = ' '
		}
		runes = append(runes, r)
		if len(runes) > MaxCleanRunes {
			return string(runes[:MaxCleanRunes]) + "…"
		}
	}
	return string(runes)
}
