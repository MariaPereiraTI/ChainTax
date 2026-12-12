// Command replay rebuilds a saved wallet events page from the raw bodies it
// cites and compares the two, with no network, no clock and no key.
//
//	replay [-raw DIR] PAGE.json...
//
// PAGE.json is the response of GET /v1/wallets/{address}/events, saved as it
// was. DIR holds the stored bodies (default: CHAINTAX_RAW_STORE_DIR, then
// data/raw, the same place the API writes them). It never writes to DIR and
// never creates it.
//
// Exit codes follow section 10.1 of the technical document and cbctl verify:
// 0 everything that could be rebuilt is identical, 1 the page says something
// the stored bodies do not, 2 it could not be verified. With several pages the
// exit code is the worst of them. It prints positions, short hashes and field
// paths, never a payload or a full wallet address.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"chaintax/api/internal/events"
	"chaintax/api/internal/httpapi"
	"chaintax/api/internal/solana"
)

const (
	exitMatches    = 0
	exitDiverges   = 1
	exitUnverified = 2

	defaultRawDir = "data/raw"
	// maxPageBytes is far above a page of 20 transactions and keeps a wrong
	// file from filling memory.
	maxPageBytes = 16 << 20
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("replay", flag.ContinueOnError)
	flags.SetOutput(stderr)
	rawDir := flags.String("raw", envOrDefault("CHAINTAX_RAW_STORE_DIR", defaultRawDir), "directory of the stored raw bodies")
	if err := flags.Parse(args); err != nil {
		return exitUnverified
	}
	pages := flags.Args()
	if len(pages) == 0 {
		fmt.Fprintln(stderr, "usage: replay [-raw DIR] PAGE.json...")
		return exitUnverified
	}
	store, err := solana.OpenFileStore(*rawDir)
	if err != nil {
		fmt.Fprintln(stderr, "replay: cannot open the raw store:", err)
		return exitUnverified
	}

	engine := events.NewEngine()
	worst := exitMatches
	for _, path := range pages {
		code := replayFile(ctx, path, store, engine, stdout, stderr)
		worst = worse(worst, code)
	}
	return worst
}

func replayFile(ctx context.Context, path string, store *solana.FileStore, engine *events.Engine, stdout, stderr io.Writer) int {
	page, err := readPage(path)
	if err != nil {
		fmt.Fprintf(stderr, "replay: %s: %v\n", path, err)
		return exitUnverified
	}
	report := httpapi.ReplayPage(ctx, page, store, engine)

	fmt.Fprintf(stdout, "%s: %s: %d transactions, %d events, %d prices rebuilt, %d without price, %d not rebuilt\n",
		path, report.Outcome(), report.Transactions, report.Events, report.PricesRebuilt, report.NoPrice, report.PricesNotRebuilt)
	for _, finding := range report.Findings {
		fmt.Fprintf(stdout, "  %s: %s: %s\n", finding.Outcome, finding.Where, finding.Message)
	}
	switch report.Outcome() {
	case httpapi.OutcomeMatches:
		return exitMatches
	case httpapi.OutcomeDiverges:
		return exitDiverges
	default:
		return exitUnverified
	}
}

// worse picks the exit code of the worse answer: a mismatch outranks an
// unverified page, which outranks a match.
func worse(a, b int) int {
	rank := map[int]int{exitMatches: 0, exitUnverified: 1, exitDiverges: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func readPage(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxPageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPageBytes {
		return nil, fmt.Errorf("larger than %d MiB, it is not a page", maxPageBytes>>20)
	}
	return data, nil
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
