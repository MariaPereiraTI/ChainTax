// Command verify-bundle checks a Circuit Breaker evidence bundle, the file
// `cbctl export` writes, on its own (technical document §10.1, RF-18) and
// prints one result per operation as JSON.
//
// A bundle names its own gateway key, so who signed it is checked against the
// key you trust, given with -gateway or CHAINTAX_GATEWAY_PUBKEY. Without it
// nothing verifies.
//
// Exit codes match cbctl verify: 0 every operation verified, 1 some operation
// does not verify, 2 some could not be verified (or the file has none). With
// -online it also fetches the anchor transaction from the RPC in
// CHAINTAX_ANCHOR_RPC_URL (anchors live on devnet). The URL is never printed.
// Offline, the records only prove they agree with each other: who wrote them
// is only shown by the anchor on the network.
//
// With -page FILE, a page of GET /v1/wallets/{address}/events saved from the
// API, it also says which transfers reached that wallet and reports each
// operation's proof level, "proven" or "reference". An operation is proven only
// when it verified online, its transfer was confirmed, and that transfer is a
// successful transaction of the page, on the same network. Nothing else ever
// is: the level is not taken from the bundle or from the page's own claims.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"chaintax/api/internal/bundle"
	"chaintax/api/internal/config"
	"chaintax/api/internal/secret"
	"chaintax/api/internal/solana"
)

// networkCheckTimeout bounds the genesis check of the anchor endpoint.
const networkCheckTimeout = 15 * time.Second

const (
	exitVerified      = 0
	exitDoesNotVerify = 1
	exitUnverifiable  = 2

	// envAnchorRPCURL is the RPC that holds the Memo anchors.
	envAnchorRPCURL = "CHAINTAX_ANCHOR_RPC_URL"
	// envGatewayPubkey is the public key of the gateway whose bundles are
	// trusted. The flag -gateway wins over it.
	envGatewayPubkey = "CHAINTAX_GATEWAY_PUBKEY"
	// envRawStoreDir is where fetched anchor transactions are kept by hash.
	envRawStoreDir     = "CHAINTAX_RAW_STORE_DIR"
	defaultRawStoreDir = "data/raw"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, newFetcher)
	stop()
	os.Exit(code)
}

// fetcherFactory builds the online fetcher; tests replace it.
type fetcherFactory func() (bundle.Fetcher, error)

func run(ctx context.Context, args []string, stdout, stderr io.Writer, fetcher fetcherFactory) int {
	flags := flag.NewFlagSet("verify-bundle", flag.ContinueOnError)
	flags.SetOutput(stderr)
	online := flags.Bool("online", false, "also look the anchor up on chain")
	gateway := flags.String("gateway", os.Getenv(envGatewayPubkey), "public key of the trusted gateway ("+envGatewayPubkey+")")
	pagePath := flags.String("page", "", "a saved page of the wallet's events: also report each transfer's proof level")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: verify-bundle [-online] [-gateway <public key>] [-page <events page>] <bundle file>")
		return exitUnverifiable
	}
	var history *walletHistory
	if *pagePath != "" {
		loaded, err := readHistory(*pagePath)
		if err != nil {
			fmt.Fprintln(stderr, "verify-bundle:", err)
			return exitUnverifiable
		}
		history = loaded
	}

	raw, err := readBundle(flags.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, "verify-bundle:", err)
		return exitUnverifiable
	}
	parsed, err := bundle.Parse(raw)
	if err != nil {
		fmt.Fprintln(stderr, "verify-bundle:", err)
		return exitUnverifiable
	}

	var report bundle.Report
	if *online {
		source, err := fetcher()
		if err != nil {
			fmt.Fprintln(stderr, "verify-bundle:", err)
			return exitUnverifiable
		}
		report = bundle.VerifyFileOnline(ctx, parsed, source, *gateway)
	} else {
		report = bundle.VerifyFile(parsed, *gateway)
	}

	var output any = report
	if history != nil {
		output = pagedReport{Report: report, Wallet: history.address, Network: history.network, Proof: proofLevels(report, history)}
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintln(stderr, "verify-bundle: write result:", err)
		return exitUnverifiable
	}
	return exitCode(report)
}

func readBundle(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open bundle: %w", err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, bundle.MaxBundleBytes+1))
	if closeErr := file.Close(); closeErr != nil && readErr == nil {
		readErr = closeErr
	}
	if readErr != nil {
		return nil, fmt.Errorf("read bundle: %w", readErr)
	}
	return raw, nil
}

// exitCode is the worst outcome of the report: an operation that does not
// verify outranks one that could not be verified, and a file with no
// operation verified nothing.
func exitCode(report bundle.Report) int {
	if len(report.Results) == 0 {
		return exitUnverifiable
	}
	code := exitVerified
	for _, result := range report.Results {
		switch result.Status {
		case bundle.StatusVerified:
		case bundle.StatusDoesNotVerify:
			return exitDoesNotVerify
		default:
			code = exitUnverifiable
		}
	}
	return code
}

func newFetcher() (bundle.Fetcher, error) {
	for _, path := range []string{".env", "../.env"} {
		if err := config.LoadDotEnv(path); err != nil {
			return nil, fmt.Errorf("load %s: %w", path, err)
		}
	}
	rpcURL := strings.TrimSpace(os.Getenv(envAnchorRPCURL))
	if rpcURL == "" {
		return nil, fmt.Errorf("%s is required with -online", envAnchorRPCURL)
	}
	client, err := solana.NewRPCClient(solana.RPCClientConfig{URL: secret.New(rpcURL)})
	if err != nil {
		return nil, fmt.Errorf("anchor rpc: %w", err)
	}
	// The anchors live on devnet: measure the endpoint instead of trusting its name.
	ctx, cancel := context.WithTimeout(context.Background(), networkCheckTimeout)
	defer cancel()
	if err := client.CheckNetwork(ctx, solana.NetworkDevnet); err != nil {
		return nil, fmt.Errorf("anchor rpc: %w", err)
	}
	dir := strings.TrimSpace(os.Getenv(envRawStoreDir))
	if dir == "" {
		dir = defaultRawStoreDir
	}
	store, err := solana.NewFileStore(dir)
	if err != nil {
		return nil, err
	}
	return solana.NewReader(solana.ReaderConfig{Client: client, Store: store})
}

// walletHistory is what a saved page says the wallet received: the signatures
// of its successful transactions.
type walletHistory struct {
	address, network string
	signatures       map[string]bool
}

// pagedReport is the report plus, for each operation, how far the wallet's own
// history backs it.
type pagedReport struct {
	bundle.Report
	Wallet  string       `json:"wallet"`
	Network string       `json:"network"`
	Proof   []proofEntry `json:"proof"`
}

type proofEntry struct {
	DecisionID        string `json:"decision_id"`
	TransferSignature string `json:"transfer_signature"`
	ProofLevel        string `json:"proof_level"`
}

// maxPageBytes bounds a page read from disk.
const maxPageBytes = 16 << 20

func readHistory(path string) (*walletHistory, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open page: %w", err)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxPageBytes+1))
	if err != nil || len(raw) > maxPageBytes {
		return nil, fmt.Errorf("read page: not a page")
	}
	var page struct {
		Address      string `json:"address"`
		Network      string `json:"network"`
		Transactions []struct {
			Signature string `json:"signature"`
			Succeeded bool   `json:"succeeded"`
		} `json:"transactions"`
	}
	if err := json.Unmarshal(raw, &page); err != nil || page.Address == "" || page.Network == "" {
		return nil, fmt.Errorf("read page: not a page of wallet events")
	}
	history := &walletHistory{address: page.Address, network: page.Network, signatures: map[string]bool{}}
	for _, tx := range page.Transactions {
		if tx.Succeeded && tx.Signature != "" {
			history.signatures[tx.Signature] = true
		}
	}
	return history, nil
}

// proofLevels decides the level of each result. A transfer sent on another
// network than the page's is never in its history, whatever the signatures say.
func proofLevels(report bundle.Report, history *walletHistory) []proofEntry {
	entries := make([]proofEntry, 0, len(report.Results))
	for _, result := range report.Results {
		known := history.signatures
		if result.Cluster != history.network {
			known = map[string]bool{}
		}
		entries = append(entries, proofEntry{
			DecisionID: result.DecisionID, TransferSignature: result.TransferSignature,
			ProofLevel: bundle.ProofLevel(result, known),
		})
	}
	return entries
}
