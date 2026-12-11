package httpapi

import (
	"strings"
	"testing"

	"chaintax/api/internal/solana"
)

// tooManySources renders MaxCursorSources+1 distinct source pairs.
func tooManySources(t *testing.T) string {
	t.Helper()
	pairs := make([]string, 0, solana.MaxCursorSources+1)
	for i := range solana.MaxCursorSources + 1 {
		var address solana.Address
		address[0] = byte(i + 1)
		pairs = append(pairs, `["`+address.String()+`",""]`)
	}
	return strings.Join(pairs, ",")
}

func repeatedSignatures(count int) string {
	quoted := make([]string, count)
	for i := range quoted {
		quoted[i] = `"` + testSignature + `"`
	}
	return strings.Join(quoted, ",")
}
