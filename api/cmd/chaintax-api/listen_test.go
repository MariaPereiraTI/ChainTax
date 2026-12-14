package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	mainnetGenesis = "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d"
	devnetGenesis  = "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG"
)

// nodeWithGenesis is a Solana node that answers only its genesis hash.
func nodeWithGenesis(t *testing.T, genesis string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		if request.Method != "getGenesisHash" {
			t.Errorf("startup asked the node for %q", request.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": genesis})
	}))
	t.Cleanup(server.Close)
	return server
}

func clearSolanaEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"CHAINTAX_SOLANA_RPC_URL", "SOLANA_RPC_URL", "CHAINTAX_SOLANA_NETWORK",
		"CHAINTAX_SOLANA_DEVNET_RPC_URL", "SOLANA_DEVNET_RPC_URL", "CHAINTAX_ALLOW_MAINNET",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("CHAINTAX_RAW_STORE_DIR", t.TempDir())
	t.Setenv("COINGECKO_API_KEY", "")
}

func TestRunDoesNotSayItIsListeningWhenThePortCannotBeOpened(t *testing.T) {
	clearSolanaEnv(t)
	t.Setenv("CHAINTAX_SOLANA_DEVNET_RPC_URL", nodeWithGenesis(t, devnetGenesis).URL)
	t.Setenv("PORT", "not-a-port")
	logs := &bytes.Buffer{}

	err := run(slog.New(slog.NewJSONHandler(logs, nil)))

	// The port is what stops it: the node was fine.
	if err == nil || strings.Contains(err.Error(), "RPC endpoint") {
		t.Fatalf("error = %v, want the invalid port to stop the server", err)
	}
	// A host reads this log to decide whether the service is up.
	if bytes.Contains(logs.Bytes(), []byte("listening")) {
		t.Fatalf("the log claims the server is listening: %s", logs.String())
	}
}

func TestRunRefusesAnEndpointOnAnotherNetwork(t *testing.T) {
	cases := map[string]struct {
		network, urlVariable, genesis string
	}{
		"a mainnet endpoint set as devnet":     {"devnet", "CHAINTAX_SOLANA_DEVNET_RPC_URL", mainnetGenesis},
		"a mainnet endpoint under the default": {"", "CHAINTAX_SOLANA_DEVNET_RPC_URL", mainnetGenesis},
		"a devnet endpoint set as mainnet":     {"mainnet-beta", "CHAINTAX_SOLANA_RPC_URL", devnetGenesis},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			clearSolanaEnv(t)
			t.Setenv("CHAINTAX_SOLANA_NETWORK", tc.network)
			t.Setenv("CHAINTAX_ALLOW_MAINNET", "true")
			t.Setenv(tc.urlVariable, nodeWithGenesis(t, tc.genesis).URL)
			t.Setenv("PORT", "0")
			logs := &bytes.Buffer{}

			err := run(slog.New(slog.NewJSONHandler(logs, nil)))

			if err == nil || !strings.Contains(err.Error(), "RPC endpoint") {
				t.Fatalf("error = %v, want the endpoint to be refused", err)
			}
			if bytes.Contains(logs.Bytes(), []byte("listening")) {
				t.Fatalf("the log claims the server is listening: %s", logs.String())
			}
		})
	}
}

func TestRunDoesNotStartWhenTheNetworkCannotBeChecked(t *testing.T) {
	clearSolanaEnv(t)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusBadRequest)
	}))
	t.Cleanup(down.Close)
	t.Setenv("CHAINTAX_SOLANA_DEVNET_RPC_URL", down.URL)
	t.Setenv("PORT", "0")
	logs := &bytes.Buffer{}

	if err := run(slog.New(slog.NewJSONHandler(logs, nil))); err == nil || bytes.Contains(logs.Bytes(), []byte("listening")) {
		t.Fatalf("error = %v, logs = %s: a start that cannot tell its network must not say it is up", err, logs.String())
	}
}

func TestRunOnDevnetSaysThePricesAreMainnetPrices(t *testing.T) {
	clearSolanaEnv(t)
	t.Setenv("CHAINTAX_SOLANA_NETWORK", "devnet")
	t.Setenv("CHAINTAX_SOLANA_DEVNET_RPC_URL", nodeWithGenesis(t, devnetGenesis).URL)
	t.Setenv("PORT", "not-a-port")
	logs := &bytes.Buffer{}

	err := run(slog.New(slog.NewJSONHandler(logs, nil)))

	// The port stops it, after the server and the prices agreed on the network.
	if err == nil || strings.Contains(err.Error(), "httpapi") {
		t.Fatalf("error = %v, want the invalid port to be the reason", err)
	}
	if !bytes.Contains(logs.Bytes(), []byte("mainnet prices")) {
		t.Fatalf("the log does not say what a devnet price is: %s", logs.String())
	}
}

func TestRunRefusesMainnetWithoutTheSecondConfirmation(t *testing.T) {
	clearSolanaEnv(t)
	t.Setenv("CHAINTAX_SOLANA_NETWORK", "mainnet-beta")
	node := nodeWithGenesis(t, mainnetGenesis)
	t.Setenv("CHAINTAX_SOLANA_RPC_URL", node.URL)
	t.Setenv("PORT", "0")
	logs := &bytes.Buffer{}

	err := run(slog.New(slog.NewJSONHandler(logs, nil)))

	if err == nil || !strings.Contains(err.Error(), "CHAINTAX_ALLOW_MAINNET") {
		t.Fatalf("error = %v, want mainnet to need CHAINTAX_ALLOW_MAINNET", err)
	}
	if bytes.Contains(logs.Bytes(), []byte("listening")) {
		t.Fatalf("the log claims the server is listening: %s", logs.String())
	}
}

func TestRunOnMainnetSaysItReadsRealData(t *testing.T) {
	clearSolanaEnv(t)
	t.Setenv("CHAINTAX_SOLANA_NETWORK", "mainnet-beta")
	t.Setenv("CHAINTAX_ALLOW_MAINNET", "true")
	t.Setenv("CHAINTAX_SOLANA_RPC_URL", nodeWithGenesis(t, mainnetGenesis).URL)
	t.Setenv("PORT", "not-a-port")
	logs := &bytes.Buffer{}

	_ = run(slog.New(slog.NewJSONHandler(logs, nil)))

	if !bytes.Contains(logs.Bytes(), []byte("real data")) {
		t.Fatalf("a mainnet start must say it reads real data: %s", logs.String())
	}
	if bytes.Contains(logs.Bytes(), []byte("mainnet prices")) {
		t.Fatalf("mainnet prices are its own, not a devnet valuation: %s", logs.String())
	}
}

func TestRunNamesTheOtherNetworkVariablesItIgnoredButNeverTheirValues(t *testing.T) {
	clearSolanaEnv(t)
	t.Setenv("CHAINTAX_SOLANA_DEVNET_RPC_URL", nodeWithGenesis(t, devnetGenesis).URL)
	t.Setenv("SOLANA_RPC_URL", "https://main.invalid/?api-key=do-not-log-me")
	t.Setenv("PORT", "not-a-port")
	logs := &bytes.Buffer{}

	_ = run(slog.New(slog.NewJSONHandler(logs, nil)))

	if !bytes.Contains(logs.Bytes(), []byte("SOLANA_RPC_URL")) {
		t.Fatalf("the log does not name the ignored mainnet variable: %s", logs.String())
	}
	if bytes.Contains(logs.Bytes(), []byte("do-not-log-me")) {
		t.Fatalf("the log holds a secret: %s", logs.String())
	}
}
