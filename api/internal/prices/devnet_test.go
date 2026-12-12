package prices

import (
	"context"
	"net/http"
	"testing"

	"chaintax/api/internal/events"
	"chaintax/api/internal/solana"
)

// devnetUSDC is the USDC that Circle's faucet mints on devnet. It is not the
// mainnet USDC: CoinGecko lists only the mainnet one.
const devnetUSDC = "4zMMC9srt5Ri5X14GAgXhaHii3GnPAEERYPJgZJDncDU"

func onDevnet(c *Config) { c.Network = solana.NetworkDevnet }

func TestDevnetPricesTheUSDCOfDevnetAsMainnetUSDC(t *testing.T) {
	h := newHarness(t, serveFile(t, usdcFixture), onDevnet)

	quote := requireQuote(t, h.service.Price(context.Background(), ptr(devnetUSDC), &tradeTime))

	if quote.Endpoint != "/coins/usd-coin/ohlc/range" || quote.Point.String() != "0.9998064145625499" {
		t.Fatalf("endpoint = %s, point = %s", quote.Endpoint, quote.Point)
	}
}

func TestDevnetPricesSOLAndWrappedSOL(t *testing.T) {
	h := newHarness(t, serveFile(t, solFixture), onDevnet)
	for name, mint := range map[string]*string{"native": nil, "wrapped": &wsolMint} {
		if quote := requireQuote(t, h.service.Price(context.Background(), mint, &tradeTime)); quote.Endpoint != "/coins/solana/ohlc/range" {
			t.Fatalf("%s: endpoint = %s", name, quote.Endpoint)
		}
	}
}

// What devnet does not know it does not ask CoinGecko about: a token made on
// devnet has no mainnet price, and the mainnet USDC mint is not a devnet asset.
func TestDevnetNeverLooksUpOrPoolPricesAMint(t *testing.T) {
	for _, pools := range []bool{false, true} {
		h := newHarness(t, serveText(http.StatusOK, `{}`), onDevnet, func(c *Config) { c.PoolPrices = pools })
		for name, mint := range map[string]string{"own token": otherMint, "listed on mainnet": bonkMint, "mainnet USDC": usdcMint} {
			claim := h.service.Price(context.Background(), &mint, &tradeTime)
			if claim.Quote != nil || claim.Reason != ReasonUnsupportedAsset {
				t.Fatalf("pools=%v %s: claim = %+v, want unsupported_asset", pools, name, claim)
			}
		}
		if calls := h.calls.Load(); calls != 0 {
			t.Fatalf("pools=%v: %d calls to the source, want none", pools, calls)
		}
	}
}

func TestMainnetDoesNotKnowTheDevnetUSDC(t *testing.T) {
	h := newHarness(t, serveText(http.StatusNotFound, `{}`))
	claim := h.service.Price(context.Background(), ptr(devnetUSDC), &tradeTime)
	if claim.Quote != nil || claim.Reason != ReasonUnsupportedAsset {
		t.Fatalf("claim = %+v", claim)
	}
	if h.calls.Load() == 0 {
		t.Fatal("mainnet must ask the source about a mint it does not know")
	}
}

func TestAnUnknownNetworkIsRefused(t *testing.T) {
	store, err := solana.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A service never guesses its network: a price for the wrong one looks right.
	for _, network := range []string{"", "testnet", "Devnet"} {
		if _, err := New(Config{Store: store, Network: network}); err == nil {
			t.Fatalf("New accepted network %q", network)
		}
	}
	for _, network := range []string{solana.NetworkMainnet, solana.NetworkDevnet} {
		if _, err := New(Config{Store: store, Network: network}); err != nil {
			t.Fatalf("New refused network %q: %v", network, err)
		}
	}
}

func TestKnownCoinFollowsTheNetwork(t *testing.T) {
	cases := []struct {
		network string
		mint    *string
		coin    string
		known   bool
	}{
		{solana.NetworkMainnet, nil, "solana", true},
		{solana.NetworkMainnet, &usdcMint, "usd-coin", true},
		{solana.NetworkMainnet, ptr(devnetUSDC), "", false},
		{solana.NetworkDevnet, nil, "solana", true},
		{solana.NetworkDevnet, &wsolMint, "solana", true},
		{solana.NetworkDevnet, ptr(devnetUSDC), "usd-coin", true},
		{solana.NetworkDevnet, &usdcMint, "", false},
		// An unnamed network has no market: it never gets a mainnet coin.
		{"", &usdcMint, "", false},
	}
	for _, tc := range cases {
		coin, known := KnownCoin(tc.network, tc.mint)
		if coin != tc.coin || known != tc.known {
			t.Errorf("KnownCoin(%q, %v) = %q, %v", tc.network, tc.mint, coin, known)
		}
	}
}

func TestValuationSaysWhatTheDevnetPriceIsOf(t *testing.T) {
	cases := []struct {
		name    string
		network string
		mint    *string
		want    Valuation
	}{
		{"mainnet is its own price", solana.NetworkMainnet, &usdcMint, Valuation{}},
		{"an unnamed network is never presented as a market", "", nil, Valuation{Network: solana.NetworkMainnet}},
		{"devnet SOL", solana.NetworkDevnet, nil, Valuation{Network: solana.NetworkMainnet}},
		{"devnet wrapped SOL has the same mint", solana.NetworkDevnet, &wsolMint, Valuation{Network: solana.NetworkMainnet}},
		{"devnet USDC is valued as mainnet USDC", solana.NetworkDevnet, ptr(devnetUSDC), Valuation{Network: solana.NetworkMainnet, Mint: events.USDCMint}},
	}
	for _, tc := range cases {
		if got := ValuationOf(tc.network, tc.mint); got != tc.want {
			t.Errorf("%s: ValuationOf = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func ptr(s string) *string { return &s }
