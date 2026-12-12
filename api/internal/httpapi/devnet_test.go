package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

// onNetwork reads a network with a pricer for the same network.
func onNetwork(network string) func(*Config) {
	return func(c *Config) {
		c.Network = network
		c.Prices = keylessPricesOn(nil, network)
	}
}

// keylessPricesOn is the real price service without a key, for a network. It
// has no testing.T because a test config may be built where none is at hand.
func keylessPricesOn(_ testing.TB, network string) Pricer {
	service, err := prices.New(prices.Config{Store: discardStore{}, Network: network})
	if err != nil {
		panic(err)
	}
	return service
}

func TestTheNetworkOfAPageIsTheOneTheServerReads(t *testing.T) {
	cases := map[string]string{solana.NetworkMainnet: "mainnet-beta", solana.NetworkDevnet: "devnet"}
	for configured, want := range cases {
		reader := &fakeReader{result: paymentQuery(t, testOwner)}
		handler := newTestServer(t, reader, onNetwork(configured))
		recorder := get(t, handler, "/v1/wallets/"+testOwner+"/events")
		if recorder.Code != http.StatusOK {
			t.Fatalf("%q: status = %d", configured, recorder.Code)
		}
		if got := decodeResponse(t, recorder).Network; got != want {
			t.Errorf("configured %q: network = %q, want %q", configured, got, want)
		}
	}
}

func TestAnUnknownNetworkIsRefusedByTheServer(t *testing.T) {
	_, err := New(Config{
		Reader: &fakeReader{}, Engine: events.NewEngine(), Prices: keylessPrices(t), Network: "testnet",
	})
	if err == nil {
		t.Fatal("New accepted an unknown network")
	}
}

func devnetPricer(t *testing.T) Pricer {
	t.Helper()
	return pricerFunc(func(context.Context, *string, *time.Time) prices.Claim { return solQuote(t) })
}

func TestADevnetPriceSaysItIsAMainnetPrice(t *testing.T) {
	reader := &fakeReader{result: paymentQuery(t, testOwner)}
	handler := newTestServer(t, reader, onNetwork(solana.NetworkDevnet), withPricer(devnetPricer(t)))

	body := get(t, handler, "/v1/wallets/"+testOwner+"/events").Body.String()

	// The payment has a SOL movement and a fee: both are priced.
	if count := strings.Count(body, `"valuation_network":"mainnet-beta"`); count != 2 {
		t.Fatalf("%d claims say they are valued on mainnet, want 2:\n%s", count, body)
	}
	if strings.Contains(body, "valuation_mint") {
		t.Fatalf("SOL has the same mint on both networks, so no valuation_mint:\n%s", body)
	}
}

func TestAMainnetPriceKeepsTheFieldsOfV1(t *testing.T) {
	reader := &fakeReader{result: paymentQuery(t, testOwner)}
	handler := newTestServer(t, reader, onNetwork(solana.NetworkMainnet), withPricer(devnetPricer(t)))

	body := get(t, handler, "/v1/wallets/"+testOwner+"/events").Body.String()

	if !strings.Contains(body, `"proof_level":"reference"`) || strings.Contains(body, "valuation_") {
		t.Fatalf("a mainnet price must not carry valuation fields:\n%s", body)
	}
}

func TestADevnetTokenIsValuedAsItsMainnetMint(t *testing.T) {
	server, err := New(Config{
		Reader: &fakeReader{}, Engine: events.NewEngine(), Prices: devnetPricer(t), Network: solana.NetworkDevnet,
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(replayBlockTime, 0).UTC()
	mint := events.DevnetUSDCMint
	asset := events.Asset{Kind: events.KindToken, Mint: &mint, Decimals: 6}

	claim := server.claim(context.Background(), asset, "10", &at)

	if claim.ValuationNetwork == nil || *claim.ValuationNetwork != "mainnet-beta" ||
		claim.ValuationMint == nil || *claim.ValuationMint != events.USDCMint {
		t.Fatalf("claim = %+v", claim)
	}
}

func TestAClaimWithoutAPriceHasNoValuation(t *testing.T) {
	server, err := New(Config{
		Reader: &fakeReader{}, Engine: events.NewEngine(), Prices: keylessPricesOn(t, solana.NetworkDevnet), Network: solana.NetworkDevnet,
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(replayBlockTime, 0).UTC()
	mint := "HN7cABqLq46Es1jh92dQQisAq662SmxELLLsHHe4YWrH"

	claim := server.claim(context.Background(), events.Asset{Kind: events.KindToken, Mint: &mint, Decimals: 6}, "1", &at)

	if claim.ProofLevel != prices.ProofNone || claim.ValuationNetwork != nil || claim.ValuationMint != nil {
		t.Fatalf("claim = %+v", claim)
	}
}

func TestReplayOfADevnetPageMatches(t *testing.T) {
	rig := newReplayRigOn(t, true, solana.NetworkDevnet)

	report := rig.replay(rig.page)

	requireOutcome(t, report, OutcomeMatches, "")
	if report.PricesRebuilt != 2 || !strings.Contains(string(rig.page), `"network":"devnet"`) {
		t.Fatalf("report = %+v", report)
	}
}

func TestReplayCatchesAValuationThatWasEdited(t *testing.T) {
	rig := newReplayRigOn(t, true, solana.NetworkDevnet)
	cases := map[string]func(page map[string]any){
		"dropped from a devnet price": func(p map[string]any) { delete(eventPrice(p), "valuation_network") },
		"changed":                     func(p map[string]any) { eventPrice(p)["valuation_network"] = "devnet" },
		"a mint invented":             func(p map[string]any) { eventPrice(p)["valuation_mint"] = events.USDCMint },
		"page relabelled as mainnet":  func(p map[string]any) { p["network"] = "mainnet-beta" },
		"page of an unknown network":  func(p map[string]any) { p["network"] = "testnet" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			requireOutcome(t, rig.replay(edit(t, rig.page, change)), OutcomeDiverges, "")
		})
	}
}

func TestReplayCatchesAValuationOnAMainnetPage(t *testing.T) {
	rig := newReplayRigOn(t, true, solana.NetworkMainnet)
	cases := map[string]func(page map[string]any){
		"a valuation added": func(p map[string]any) { eventPrice(p)["valuation_network"] = "mainnet-beta" },
		"relabelled devnet": func(p map[string]any) { p["network"] = "devnet" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			requireOutcome(t, rig.replay(edit(t, rig.page, change)), OutcomeDiverges, "")
		})
	}
}

// The coin a devnet token is priced as depends on the network: the USDC of
// devnet is USDC, and the claim that cites another coin's candle is false.
func TestReplayChecksTheCoinOfAKnownDevnetMint(t *testing.T) {
	rig := newReplayRig(t, true)
	var page walletResponse
	if err := json.Unmarshal(rig.page, &page); err != nil {
		t.Fatal(err)
	}
	saved := page.Transactions[0].Events[0].Price
	if saved.Source == nil || saved.Source.Endpoint != replayCandleAt {
		t.Fatalf("the rig must cite the SOL candle: %+v", saved.Source)
	}
	at := time.Unix(replayBlockTime, 0).UTC()
	usdc := events.DevnetUSDCMint

	devnet := Replay{network: solana.NetworkDevnet}
	devnet.rebuildPrice(context.Background(), rig.store, "x", saved, &at, "1", &usdc, false)
	requireOutcome(t, devnet, OutcomeDiverges, "another coin")

	mainnet := Replay{network: solana.NetworkMainnet}
	mainnet.rebuildPrice(context.Background(), rig.store, "x", saved, &at, "1", &usdc, false)
	for _, finding := range mainnet.Findings {
		if strings.Contains(finding.Message, "another coin") {
			t.Fatalf("mainnet does not know the devnet USDC, yet: %+v", finding)
		}
	}
}

func TestTheServerAndItsPricesMustReadTheSameNetwork(t *testing.T) {
	priced := func(network string) Pricer {
		service, err := prices.New(prices.Config{Store: discardStore{}, Network: network})
		if err != nil {
			t.Fatal(err)
		}
		return service
	}
	cases := []struct {
		server, prices string
		ok             bool
	}{
		{solana.NetworkMainnet, solana.NetworkMainnet, true},
		{solana.NetworkDevnet, solana.NetworkDevnet, true},
		{solana.NetworkDevnet, solana.NetworkMainnet, false},
		{solana.NetworkMainnet, solana.NetworkDevnet, false},
	}
	for _, tc := range cases {
		_, err := New(Config{Reader: &fakeReader{}, Engine: events.NewEngine(), Prices: priced(tc.prices), Network: tc.server})
		if (err == nil) != tc.ok {
			t.Errorf("server %q, prices %q: error = %v, want ok = %v", tc.server, tc.prices, err, tc.ok)
		}
	}
}

// A server never guesses its network: a page labelled by a default would be
// wrong with no sign of it.
func TestTheServerNeverGuessesItsNetwork(t *testing.T) {
	_, err := New(Config{Reader: &fakeReader{}, Engine: events.NewEngine(), Prices: keylessPrices(t)})
	if err == nil {
		t.Fatal("New accepted a server with no network")
	}
}

func TestHealthSaysTheNetworkItReads(t *testing.T) {
	for _, network := range []string{solana.NetworkMainnet, solana.NetworkDevnet} {
		recorder := get(t, newTestServer(t, &fakeReader{}, onNetwork(network)), "/v1/health")
		var body struct {
			Status  string `json:"status"`
			Network string `json:"network"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Status != "ok" || body.Network != network {
			t.Fatalf("%s: health = %+v", network, body)
		}
	}
}
