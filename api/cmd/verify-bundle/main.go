// Command verify-bundle checks a Circuit Breaker evidence bundle on its own
// (technical document §10.1, RF-18) and prints the result as JSON.
//
// A bundle names its own gateway key, so who signed it is checked against the
// key you trust, given with -gateway or CHAINTAX_GATEWAY_PUBKEY. Without it
// nothing verifies.
//
// Exit codes match cbctl verify: 0 verified, 1 does not verify, 2 could not
// be verified. With -online it also fetches the anchor transaction from the
// RPC in CHAINTAX_ANCHOR_RPC_URL (anchors live on devnet). The URL is never
// printed.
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

	"chaintax/api/internal/bundle"
	"chaintax/api/internal/config"
	"chaintax/api/internal/secret"
	"chaintax/api/internal/solana"
)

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
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: verify-bundle [-online] [-gateway <public key>] <bundle file>")
		return exitUnverifiable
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

	var result bundle.Result
	if *online {
		source, err := fetcher()
		if err != nil {
			fmt.Fprintln(stderr, "verify-bundle:", err)
			return exitUnverifiable
		}
		result = bundle.VerifyOnline(ctx, parsed, source, *gateway)
	} else {
		result = bundle.Verify(parsed, *gateway)
	}

	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(stderr, "verify-bundle: write result:", err)
		return exitUnverifiable
	}
	return exitCode(result.Status)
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

func exitCode(status string) int {
	switch status {
	case bundle.StatusVerified:
		return exitVerified
	case bundle.StatusDoesNotVerify:
		return exitDoesNotVerify
	}
	return exitUnverifiable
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
