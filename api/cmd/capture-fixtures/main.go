// Command capture-fixtures records the real Devnet history of the demo wallet
// as fixtures (#011, #012, #012b), through the local API.
//
//	capture-fixtures [-api URL] [-wallet ADDRESS] [-raw DIR] [-out DIR] [-require LIST] [-force]
//
// It reads every page of GET /v1/wallets/{address}/events from a running API,
// refuses anything that is not Devnet, checks that the history holds what the
// demo needs (a SOL/USDC swap, Circle's USDC, and a token the app does not
// list), replays every page from the raw bodies it cites and only then writes
// the fixtures: the pages as they were served, the raw bodies they cite, and a
// manifest that traces every transaction back to its signature.
//
// It never signs, never sends and never reads a key. It writes nothing when
// the history is missing something it was asked to require. Exit codes: 0
// written, 1 refused or failed, 2 the wallet does not have the history yet.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/httpapi"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

const (
	exitWritten  = 0
	exitRefused  = 1
	exitNotReady = 2

	defaultAPI     = "http://localhost:8080"
	defaultRawDir  = "data/raw"
	defaultOutDir  = "testdata/devnet-demo"
	maxPages       = 100
	manifestSchema = "chaintax-devnet-fixtures/1"
	maxBody        = 16 << 20
)

// The scenarios the demo needs. Each is proven by real transactions, whose
// signatures the manifest lists.
const (
	scenarioSwap     = "swap"
	scenarioUSDC     = "usdc"
	scenarioUnlisted = "unlisted"
	// scenarioPriced needs a price the app could rebuild: an hour that closed.
	scenarioPriced = "priced"
)

var allScenarios = []string{scenarioSwap, scenarioUSDC, scenarioUnlisted, scenarioPriced}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, time.Now)
	stop()
	os.Exit(code)
}

type config struct {
	api, wallet, rawDir, outDir string
	require                     []string
	force                       bool
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, now func() time.Time) int {
	flags := flag.NewFlagSet("capture-fixtures", flag.ContinueOnError)
	flags.SetOutput(stderr)
	cfg := config{}
	flags.StringVar(&cfg.api, "api", defaultAPI, "base URL of the running local API")
	flags.StringVar(&cfg.wallet, "wallet", "", "wallet address (default: docs/demo-wallet.json)")
	flags.StringVar(&cfg.rawDir, "raw", envOr("CHAINTAX_RAW_STORE_DIR", defaultRawDir), "directory where the API stores raw bodies")
	flags.StringVar(&cfg.outDir, "out", defaultOutDir, "directory to write the fixtures to")
	requireFlag := flags.String("require", "all", "scenarios the history must hold: all, none or a list of swap,usdc,unlisted,priced")
	flags.BoolVar(&cfg.force, "force", false, "replace an existing fixture directory")
	if err := flags.Parse(args); err != nil {
		return exitRefused
	}
	var err error
	if cfg.require, err = parseRequire(*requireFlag); err != nil {
		fmt.Fprintln(stderr, "capture-fixtures:", err)
		return exitRefused
	}
	if cfg.wallet == "" {
		if cfg.wallet, err = demoWalletFromFile(); err != nil {
			fmt.Fprintln(stderr, "capture-fixtures:", err)
			return exitRefused
		}
	}
	if _, err := solana.ParseAddress(cfg.wallet); err != nil {
		fmt.Fprintln(stderr, "capture-fixtures: the wallet is not a valid Solana address")
		return exitRefused
	}
	return capture(ctx, cfg, stdout, stderr, now)
}

func parseRequire(value string) ([]string, error) {
	switch value {
	case "all":
		return allScenarios, nil
	case "none", "":
		return nil, nil
	}
	var out []string
	for _, name := range strings.Split(value, ",") {
		name = strings.TrimSpace(name)
		valid := false
		for _, known := range allScenarios {
			valid = valid || name == known
		}
		if !valid {
			return nil, fmt.Errorf("-require: %q is not one of %s", name, strings.Join(allScenarios, ", "))
		}
		out = append(out, name)
	}
	return out, nil
}

// demoWalletFromFile reads the address registered in docs/demo-wallet.json,
// searching upwards from the working directory. The file must say devnet.
func demoWalletFromFile() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "docs", "demo-wallet.json"))
		if err == nil {
			var file struct {
				Network string `json:"network"`
				Address string `json:"address"`
			}
			if json.Unmarshal(data, &file) != nil || file.Network != solana.NetworkDevnet || file.Address == "" {
				return "", errors.New("docs/demo-wallet.json must name a devnet address")
			}
			return file.Address, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("docs/demo-wallet.json not found: pass -wallet")
		}
		dir = parent
	}
}

type recordedPage struct {
	body []byte
	page pageView
}

// pageView is the part of a page the tool reads. Everything else stays in the
// bytes, which are saved as they were served.
type pageView struct {
	Address      string            `json:"address"`
	Network      string            `json:"network"`
	NextCursor   *string           `json:"next_cursor"`
	Transactions []transactionView `json:"transactions"`
}

type transactionView struct {
	Signature string      `json:"signature"`
	Slot      uint64      `json:"slot"`
	BlockTime *string     `json:"block_time"`
	Succeeded bool        `json:"succeeded"`
	Kind      string      `json:"kind"`
	Events    []eventView `json:"events"`
	RawHash   string      `json:"raw_hash"`
}

type eventView struct {
	ID        string `json:"id"`
	Direction string `json:"direction"`
	Asset     struct {
		Kind   string  `json:"kind"`
		Mint   *string `json:"mint"`
		Symbol *string `json:"symbol"`
	} `json:"asset"`
	Amount string `json:"amount"`
	Price  struct {
		ProofLevel       string  `json:"proof_level"`
		Reason           *string `json:"reason"`
		ValuationNetwork *string `json:"valuation_network"`
		ValuationMint    *string `json:"valuation_mint"`
	} `json:"price"`
}

func capture(ctx context.Context, cfg config, stdout, stderr io.Writer, now func() time.Time) int {
	fail := func(code int, format string, args ...any) int {
		fmt.Fprintf(stderr, "capture-fixtures: "+format+"\n", args...)
		return code
	}
	client := &http.Client{Timeout: 60 * time.Second}

	// Devnet only, asked of the API itself and again of every page.
	var health struct {
		Network string `json:"network"`
	}
	if body, status, err := get(ctx, client, cfg.api+"/v1/health"); err != nil || status != http.StatusOK || json.Unmarshal(body, &health) != nil {
		return fail(exitRefused, "the API at %s did not answer /v1/health", cfg.api)
	}
	if health.Network != solana.NetworkDevnet {
		return fail(exitRefused, "the API reads %q: fixtures are recorded from devnet only", health.Network)
	}

	pages, err := readPages(ctx, client, cfg)
	if err != nil {
		return fail(exitRefused, "%v", err)
	}
	transactions := 0
	for _, recorded := range pages {
		transactions += len(recorded.page.Transactions)
	}
	if transactions == 0 {
		return fail(exitNotReady, "the wallet has no transactions on devnet yet: nothing to record")
	}

	found := findScenarios(pages)
	var missing []string
	for _, name := range cfg.require {
		if len(found[name]) == 0 {
			missing = append(missing, name)
		}
	}
	for _, name := range allScenarios {
		fmt.Fprintf(stdout, "scenario %-8s %d transaction(s)\n", name, len(found[name]))
	}
	if len(missing) > 0 {
		return fail(exitNotReady, "the wallet does not hold %s yet; nothing was written (see docs/demo-wallet-runbook.md)", strings.Join(missing, ", "))
	}

	store, err := solana.OpenFileStore(cfg.rawDir)
	if err != nil {
		return fail(exitRefused, "cannot open the raw store: %v", err)
	}
	reader := &recordingReader{inner: store, bodies: map[string][]byte{}}
	engine := events.NewEngine()
	for index, recorded := range pages {
		report := httpapi.ReplayPage(ctx, recorded.body, reader, engine)
		fmt.Fprintf(stdout, "replay page %d: %s (%d transactions, %d prices rebuilt, %d without price)\n",
			index+1, report.Outcome(), report.Transactions, report.PricesRebuilt, report.NoPrice)
		if report.Outcome() != httpapi.OutcomeMatches {
			for _, finding := range report.Findings {
				fmt.Fprintf(stderr, "  %s: %s: %s\n", finding.Outcome, finding.Where, finding.Message)
			}
			return fail(exitRefused, "page %d does not replay from its raw bodies: nothing was written", index+1)
		}
	}
	if err := writeFixtures(cfg, pages, reader.bodies, found, now()); err != nil {
		return fail(exitRefused, "%v", err)
	}
	fmt.Fprintf(stdout, "wrote %d page(s), %d raw bodies and the manifest to %s\n", len(pages), len(reader.bodies), cfg.outDir)
	return exitWritten
}

func get(ctx context.Context, client *http.Client, target string) ([]byte, int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	return body, response.StatusCode, err
}

func readPages(ctx context.Context, client *http.Client, cfg config) ([]recordedPage, error) {
	var pages []recordedPage
	cursor := ""
	for len(pages) < maxPages {
		target := cfg.api + "/v1/wallets/" + cfg.wallet + "/events?limit=20"
		if cursor != "" {
			target += "&cursor=" + url.QueryEscape(cursor)
		}
		body, status, err := get(ctx, client, target)
		if err != nil {
			return nil, errors.New("the API could not be reached")
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("the API answered HTTP %d for the wallet", status)
		}
		var page pageView
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, errors.New("the API answered something that is not a page")
		}
		if page.Network != solana.NetworkDevnet {
			return nil, fmt.Errorf("a page says %q: fixtures are recorded from devnet only", page.Network)
		}
		if page.Address != cfg.wallet {
			return nil, errors.New("a page is for another wallet than the one asked")
		}
		pages = append(pages, recordedPage{body: body, page: page})
		if page.NextCursor == nil {
			return pages, nil
		}
		cursor = *page.NextCursor
	}
	return nil, fmt.Errorf("more than %d pages: refusing to record a history this long", maxPages)
}

// findScenarios returns, per scenario, the signatures of the transactions that
// show it. A scenario is shown by what the API reported, not by what was sent.
func findScenarios(pages []recordedPage) map[string][]string {
	found := map[string][]string{}
	add := func(name, signature string) {
		for _, existing := range found[name] {
			if existing == signature {
				return
			}
		}
		found[name] = append(found[name], signature)
	}
	for _, recorded := range pages {
		for _, tx := range recorded.page.Transactions {
			if !tx.Succeeded {
				continue
			}
			in, out := 0, 0
			for _, event := range tx.Events {
				switch event.Direction {
				case events.DirectionIn:
					in++
				case events.DirectionOut:
					out++
				}
				mint := ""
				if event.Asset.Mint != nil {
					mint = *event.Asset.Mint
				}
				// Recognized: the app calls it USDC and does not call it unsupported.
				if event.Asset.Kind == events.KindToken && mint == events.DevnetUSDCMint && event.Direction == events.DirectionIn &&
					event.Asset.Symbol != nil && *event.Asset.Symbol == "USDC" && !isUnsupported(event) {
					add(scenarioUSDC, tx.Signature)
				}
				// Priced: a reference price valued on another network, as devnet requires.
				if event.Price.ProofLevel == "reference" && event.Price.ValuationNetwork != nil &&
					*event.Price.ValuationNetwork == solana.NetworkMainnet {
					add(scenarioPriced, tx.Signature)
				}
				if event.Asset.Kind == events.KindToken && mint != "" && !listed(mint) &&
					event.Price.ProofLevel == "no_price" && event.Price.Reason != nil && *event.Price.Reason == string(prices.ReasonUnsupportedAsset) {
					add(scenarioUnlisted, tx.Signature)
				}
			}
			if tx.Kind == events.KindSwap && in >= 1 && out >= 1 && swapsSOLAndUSDC(tx) {
				add(scenarioSwap, tx.Signature)
			}
		}
	}
	for name := range found {
		sort.Strings(found[name])
	}
	return found
}

func isUnsupported(event eventView) bool {
	return event.Price.ProofLevel == "no_price" && event.Price.Reason != nil && *event.Price.Reason == string(prices.ReasonUnsupportedAsset)
}

// listed reports whether the app knows the mint on devnet.
func listed(mint string) bool {
	_, known := prices.KnownCoin(solana.NetworkDevnet, &mint)
	return known
}

// swapsSOLAndUSDC is true when one side of the swap is SOL and the other is
// Circle's USDC, in either direction.
func swapsSOLAndUSDC(tx transactionView) bool {
	sol, usdc := false, false
	for _, event := range tx.Events {
		if event.Asset.Kind == events.KindNative {
			sol = true
		}
		if event.Asset.Mint != nil && *event.Asset.Mint == events.DevnetUSDCMint {
			usdc = true
		}
	}
	return sol && usdc
}

// recordingReader reads from the raw store and remembers every body it served,
// so the fixtures hold exactly the bodies the replay needed.
type recordingReader struct {
	inner  httpapi.RawReader
	bodies map[string][]byte
}

func (r *recordingReader) Get(ctx context.Context, key string) ([]byte, error) {
	data, err := r.inner.Get(ctx, key)
	if err == nil {
		r.bodies[key] = data
	}
	return data, err
}

type manifest struct {
	Schema       string                `json:"schema"`
	Network      string                `json:"network"`
	Wallet       string                `json:"wallet"`
	CapturedAt   string                `json:"captured_at"`
	Source       string                `json:"source"`
	Replay       string                `json:"replay"`
	Scenarios    map[string][]string   `json:"scenarios"`
	Pages        []manifestFile        `json:"pages"`
	Raw          []manifestFile        `json:"raw"`
	Transactions []manifestTransaction `json:"transactions"`
}

type manifestFile struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

type manifestTransaction struct {
	Signature string  `json:"signature"`
	Slot      uint64  `json:"slot"`
	BlockTime *string `json:"block_time"`
	Kind      string  `json:"kind"`
	Page      string  `json:"page"`
	RawHash   string  `json:"raw_hash"`
	Explorer  string  `json:"explorer"`
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writeFixtures(cfg config, pages []recordedPage, raw map[string][]byte, found map[string][]string, at time.Time) error {
	if info, err := os.Stat(cfg.outDir); err == nil {
		entries, _ := os.ReadDir(cfg.outDir)
		if info.IsDir() && len(entries) > 0 && !cfg.force {
			return fmt.Errorf("%s already holds fixtures: fixtures are not rewritten silently, use -force", cfg.outDir)
		}
	}
	for _, recorded := range pages {
		if err := rejectSecrets(recorded.body); err != nil {
			return err
		}
	}
	for _, body := range raw {
		if err := rejectSecrets(body); err != nil {
			return err
		}
	}
	if cfg.force {
		if err := os.RemoveAll(cfg.outDir); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(cfg.outDir, "pages"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(cfg.outDir, "raw"), 0o755); err != nil {
		return err
	}
	m := manifest{
		Schema: manifestSchema, Network: solana.NetworkDevnet, Wallet: cfg.wallet,
		CapturedAt: at.UTC().Format(time.RFC3339),
		Source:     "GET /v1/wallets/{address}/events on the local ChainTax API, read from Solana devnet",
		Replay:     "cd api && go run ./cmd/replay -raw testdata/devnet-demo/raw testdata/devnet-demo/pages/*.json",
		Scenarios:  found,
	}
	for index, recorded := range pages {
		name := fmt.Sprintf("pages/page-%03d.json", index+1)
		if err := os.WriteFile(filepath.Join(cfg.outDir, name), recorded.body, 0o644); err != nil {
			return err
		}
		m.Pages = append(m.Pages, manifestFile{File: name, SHA256: sha(recorded.body)})
		for _, tx := range recorded.page.Transactions {
			m.Transactions = append(m.Transactions, manifestTransaction{
				Signature: tx.Signature, Slot: tx.Slot, BlockTime: tx.BlockTime, Kind: tx.Kind, Page: name, RawHash: tx.RawHash,
				Explorer: "https://explorer.solana.com/tx/" + tx.Signature + "?cluster=devnet",
			})
		}
	}
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		name := "raw/" + key + ".json"
		if err := os.WriteFile(filepath.Join(cfg.outDir, name), raw[key], 0o644); err != nil {
			return err
		}
		m.Raw = append(m.Raw, manifestFile{File: name, SHA256: sha(raw[key])})
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(cfg.outDir, "manifest.json"), append(data, '\n'), 0o644)
}

// rejectSecrets stops a fixture that carries what must never be committed.
func rejectSecrets(data []byte) error {
	for _, needle := range []string{"api-key", "api_key", "x-cg-pro-api-key", "x_cg_pro_api_key", "secret key", "private key", "seed phrase"} {
		if bytes.Contains(bytes.ToLower(data), []byte(needle)) {
			return fmt.Errorf("a body mentions %q: nothing was written", needle)
		}
	}
	return nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
