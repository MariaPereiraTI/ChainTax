// Command scan-secrets looks for secrets in the working tree and in the whole
// git history, and exits 1 when it finds any. It prints where, never what.
//
// Besides the built-in rules it searches for the exact values of
// COINGECKO_API_KEY and of the RPC URL, read from the environment and from
// .env, so a key that has no recognizable shape is still found.
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"chaintax/api/internal/secretscan"
)

// secretNames are the variables whose real values must appear nowhere.
var secretNames = []string{"COINGECKO_API_KEY"}

// urlNames hold URLs whose query and long path segments are secret.
var urlNames = []string{"CHAINTAX_SOLANA_RPC_URL", "SOLANA_RPC_URL"}

const exitFindings = 1
const exitError = 2

func main() { os.Exit(run()) }

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "scan-secrets:", err)
		return exitError
	}
	literals := realValues(dir)
	report, err := secretscan.New(literals).ScanRepository(ctx, dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "scan-secrets:", err)
		return exitError
	}

	fmt.Printf("scanned %d files and %d commits, %d real values checked\n", report.Files, report.Commits, len(literals))
	if len(report.Findings) == 0 {
		fmt.Println("no secrets found")
		return 0
	}
	for _, finding := range report.Findings {
		fmt.Println(finding)
	}
	fmt.Printf("%d possible secrets found. Rotate any real one: removing it from the history is not enough.\n", len(report.Findings))
	return exitFindings
}

// realValues collects the secrets of this machine, from the environment and
// from the nearest .env files, without ever printing them.
func realValues(dir string) []string {
	values := map[string]string{}
	for _, path := range []string{dir + "/.env", dir + "/../.env"} {
		for name, value := range readDotEnv(path) {
			values[name] = value
		}
	}
	for _, name := range append(append([]string{}, secretNames...), urlNames...) {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			values[name] = value
		}
	}

	var literals []string
	for _, name := range secretNames {
		if value := values[name]; value != "" {
			literals = append(literals, value)
		}
	}
	for _, name := range urlNames {
		literals = append(literals, secretscan.SecretParts(values[name])...)
	}
	return literals
}

// readDotEnv reads NAME=VALUE lines; a missing file is not an error.
func readDotEnv(path string) map[string]string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(name)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return values
}
