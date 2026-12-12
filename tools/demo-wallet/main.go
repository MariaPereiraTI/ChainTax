// Command demo-wallet prepares, signs, submits and verifies the Devnet
// transactions the ChainTax demo wallet needs (#044): a swap between two
// wallets and a new token sent to the demo wallet.
//
// It signs only with a key file the person running it names, and only after
// showing what the transaction does. It refuses to run against anything that
// is not Devnet. See docs/demo-wallet-runbook.md.
package main

import (
	"bufio"
	"context"
	"os"
	"os/signal"
	"time"
)

func main() {
	workDir, _ := os.Getwd()
	for _, path := range []string{".env", "../.env", "../../.env"} {
		loadDotEnv(path, os.Getenv, func(name, value string) { _ = os.Setenv(name, value) })
	}
	tool := &app{
		out: os.Stdout, errOut: os.Stderr, in: bufio.NewReader(os.Stdin),
		getenv: os.Getenv, workDir: workDir, newRPC: newRPCClient,
		pollInterval: 2 * time.Second, confirmWait: 60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := tool.run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
