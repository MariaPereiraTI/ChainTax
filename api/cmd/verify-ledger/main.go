// Command verify-ledger checks a ledger file: every record's hash, its link to
// the previous record and the uniqueness of ids. It never changes the file.
//
// Exit codes follow section 10.1 of the technical document and cbctl verify:
// 0 the chain verifies, 1 it does not, 2 it could not be verified. It prints
// record positions, ids and hashes, never a payload.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"chaintax/api/internal/ledger"
)

const (
	exitVerified   = 0
	exitMismatch   = 1
	exitUnverified = 2
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: verify-ledger <ledger file>")
		return exitUnverified
	}
	records, err := ledger.ReadFile(ctx, args[0])
	if err != nil {
		fmt.Fprintln(stderr, "verify-ledger: could not read the ledger:", err)
		return exitUnverified
	}
	if err := ledger.Verify(records); err != nil {
		var verifyErr *ledger.VerifyError
		if errors.As(err, &verifyErr) {
			fmt.Fprintf(stdout, "mismatch: record %d (%s): %v\n", verifyErr.Index+1, verifyErr.ID, verifyErr.Err)
		} else {
			fmt.Fprintln(stdout, "mismatch:", err)
		}
		return exitMismatch
	}

	head := ledger.GenesisHash
	if len(records) > 0 {
		head = records[len(records)-1].RecordHash
	}
	fmt.Fprintf(stdout, "verified: %d records, head %s\n", len(records), head)
	return exitVerified
}
