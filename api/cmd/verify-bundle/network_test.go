package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaintax/api/internal/solana"
)

const (
	mainnetGenesis = "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d"
	devnetGenesis  = "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG"
)

func nodeWithGenesis(t *testing.T, genesis string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": genesis})
	}))
	t.Cleanup(server.Close)
	return server.URL
}

// Circuit Breaker anchors its memos on devnet, and the project runs on devnet.
// An endpoint of another network would report every anchor as missing, or
// worse, be believed: the network is measured before anything is fetched.
func TestTheAnchorEndpointMustBeDevnet(t *testing.T) {
	t.Setenv("CHAINTAX_RAW_STORE_DIR", t.TempDir())

	t.Setenv(envAnchorRPCURL, nodeWithGenesis(t, mainnetGenesis))
	if _, err := newFetcher(); !errors.Is(err, solana.ErrWrongNetwork) {
		t.Fatalf("a mainnet endpoint: error = %v, want ErrWrongNetwork", err)
	}

	t.Setenv(envAnchorRPCURL, nodeWithGenesis(t, devnetGenesis))
	if _, err := newFetcher(); err != nil {
		t.Fatalf("a devnet endpoint: %v", err)
	}
}
