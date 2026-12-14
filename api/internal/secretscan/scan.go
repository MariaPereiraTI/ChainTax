// Package secretscan looks for secrets in a repository and in its history.
// A finding names where and which rule matched, never the secret itself.
package secretscan

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
)

const (
	// minLiteralLength keeps a short value, such as "dev", from matching
	// everywhere.
	minLiteralLength = 8
	// defaultMaxLine bounds what is held in memory for one line; a longer line
	// is read in pieces that overlap, so a secret on the seam is still found.
	// A secret inside the overlap can be reported twice.
	defaultMaxLine = 8 << 20
	// defaultOverlap is longer than any secret the rules look for.
	defaultOverlap = 512
	// defaultBuffer is the size of each read.
	defaultBuffer = 64 << 10
	// binarySniffBytes is how much of a file is read to tell it is binary.
	binarySniffBytes = 8000

	literalRule = "value from the environment"
)

// rule is one kind of secret.
type rule struct {
	name    string
	pattern *regexp.Regexp
	// placeholder, when set, excuses a match that is only an example.
	placeholder *regexp.Regexp
}

// reservedHost matches the hosts that RFC 2606 and RFC 6761 set aside for
// examples and tests, so a URL with credentials on one is not a real login.
var reservedHost = regexp.MustCompile(`@(?:[^/\s]*\.)?(?:example(?:\.(?:com|org|net))?|invalid|test|localhost)(?:[:/]|$)`)

var rules = []rule{
	{name: "coingecko key", pattern: regexp.MustCompile(`\bCG-[A-Za-z0-9]{20,}`)},
	{name: "private key block", pattern: regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{name: "github token", pattern: regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{30,}|\bgithub_pat_[A-Za-z0-9_]{40,}`)},
	{name: "key in a url", pattern: regexp.MustCompile(`(?i)[?&](?:api[-_]?key|x[-_]cg[-_]pro[-_]api[-_]key|access[-_]?token|token|secret|key)=[A-Za-z0-9._~+/%-]{16,}`)},
	{name: "rpc provider key", pattern: regexp.MustCompile(`alchemy\.com/v2/[A-Za-z0-9_-]{20,}|quiknode\.pro/[0-9a-f]{20,}|ankr\.com/solana/[0-9a-f]{32,}|rpcpool\.com/[0-9a-f-]{30,}`)},
	{name: "keypair", pattern: regexp.MustCompile(`\[\s*(?:\d{1,3}\s*,\s*){63}\d{1,3}\s*\]`)},
	{
		name:        "credentials in a url",
		pattern:     regexp.MustCompile(`[a-z][a-z0-9+.-]{1,15}://[^\s/:@"']+:[^\s/@"']{6,}@[^\s/"']+`),
		placeholder: reservedHost,
	},
}

// Finding is a place where a secret seems to be.
type Finding struct {
	// Source is a file path or, for history, the commit and file.
	Source string
	// Line is 1-based; 0 when the source has no useful line number.
	Line int
	// Rule names the kind of secret.
	Rule string
}

// String never includes the matched text.
func (f Finding) String() string {
	if f.Line == 0 {
		return fmt.Sprintf("%s: %s", f.Source, f.Rule)
	}
	return fmt.Sprintf("%s:%d: %s", f.Source, f.Line, f.Rule)
}

// Scanner applies the rules and any literal values it was given.
type Scanner struct {
	literals [][]byte
	// buffer, maxLine and overlap are fields so tests can use small values.
	buffer, maxLine, overlap int
}

// New returns a Scanner. literals are exact values, such as the real API key,
// that must appear nowhere; those shorter than minLiteralLength are ignored.
func New(literals []string) *Scanner {
	scanner := &Scanner{buffer: defaultBuffer, maxLine: defaultMaxLine, overlap: defaultOverlap}
	for _, literal := range literals {
		if len(literal) >= minLiteralLength {
			scanner.literals = append(scanner.literals, []byte(literal))
		}
	}
	return scanner
}

// SecretParts returns the parts of a URL that carry a secret: query values
// and long path segments. The host and a plain path are public.
func SecretParts(rawURL string) []string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	var parts []string
	for _, values := range parsed.Query() {
		parts = append(parts, values...)
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if len(segment) >= 16 {
			parts = append(parts, segment)
		}
	}
	return parts
}

// LooksBinary reports whether content is not text.
func LooksBinary(content []byte) bool {
	if len(content) > binarySniffBytes {
		content = content[:binarySniffBytes]
	}
	return bytes.IndexByte(content, 0) >= 0
}

// Scan reads text line by line and reports each line once per rule.
func (s *Scanner) Scan(source string, r io.Reader) ([]Finding, error) {
	return s.scanLines(r, nil, func() string { return source })
}

// ScanHistory reads the output of `git log -p` and names the commit and file
// of each finding.
func (s *Scanner) ScanHistory(r io.Reader) ([]Finding, error) {
	var commit, file string
	track := func(line []byte) {
		switch {
		case bytes.HasPrefix(line, []byte("commit ")) && len(line) >= 47:
			commit, file = string(line[7:14]), ""
		case bytes.HasPrefix(line, []byte("diff --git ")):
			if _, after, found := strings.Cut(string(line), " b/"); found {
				file = after
			}
		}
	}
	return s.scanLines(r, track, func() string {
		return strings.TrimSpace("commit " + commit + " " + file)
	})
}

// scanLines matches every line of r. observe, when set, sees each full line
// before it is matched; source names where the current line came from.
func (s *Scanner) scanLines(r io.Reader, observe func([]byte), source func() string) ([]Finding, error) {
	reader := bufio.NewReaderSize(r, s.buffer)
	var findings []Finding
	var line []byte
	number := 1
	for {
		chunk, isPrefix, err := reader.ReadLine()
		if err == io.EOF {
			break
		}
		if err != nil {
			return findings, fmt.Errorf("read: %w", err)
		}
		line = append(line, chunk...)
		if isPrefix {
			if len(line) >= s.maxLine {
				// Keep the tail so a secret across the cut is still whole.
				findings = append(findings, s.match(source(), number, line)...)
				line = append(line[:0], line[len(line)-s.overlap:]...)
			}
			continue
		}
		if observe != nil {
			observe(line)
		}
		findings = append(findings, s.match(source(), number, line)...)
		line = line[:0]
		number++
	}
	if len(line) > 0 {
		findings = append(findings, s.match(source(), number, line)...)
	}
	return findings, nil
}

func (s *Scanner) match(source string, line int, text []byte) []Finding {
	var findings []Finding
	for _, rule := range rules {
		if rule.matches(text) {
			findings = append(findings, Finding{Source: source, Line: line, Rule: rule.name})
		}
	}
	for _, literal := range s.literals {
		if bytes.Contains(text, literal) {
			findings = append(findings, Finding{Source: source, Line: line, Rule: literalRule})
			break
		}
	}
	return findings
}

// matches reports whether text holds a match that is not a placeholder.
func (r rule) matches(text []byte) bool {
	if r.placeholder == nil {
		return r.pattern.Match(text)
	}
	for _, found := range r.pattern.FindAll(text, -1) {
		if !r.placeholder.Match(found) {
			return true
		}
	}
	return false
}
