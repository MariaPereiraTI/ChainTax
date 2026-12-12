package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	solana "github.com/solana-foundation/solana-go/v2"
)

// Exit codes.
const (
	exitOK       = 0
	exitRefused  = 1 // refused or failed; nothing moved, or the failure is certain
	exitUnknown  = 2 // sent, outcome not known: run verify before anything else
	exitUsage    = 3
	explorerBase = "https://explorer.solana.com/tx/"
)

const usageText = `demo-wallet prepares, signs, submits and verifies Devnet transactions for the
ChainTax demo wallet. It never runs on any other network: every command first
asks the node for its genesis hash and stops unless it is Devnet's.

  demo-wallet info    [-address A | -keypair FILE]
  demo-wallet prepare swap  -b ADDR -sol N -usdc N [-a ADDR] -out FILE
  demo-wallet prepare token -authority ADDR [-recipient ADDR] [-decimals N] [-supply N] [-amount N] -out FILE
  demo-wallet sign    -in FILE [-keypair FILE] [-yes]
  demo-wallet submit  -in FILE [-yes]
  demo-wallet verify  -signature SIG [-wallet ADDR]

The RPC URL comes from SOLANA_DEVNET_RPC_URL (or CHAINTAX_SOLANA_DEVNET_RPC_URL).
A key is read only from a file you name, with mode 0600, outside any git tree.
`

// app holds what the commands need, so tests can replace the network, the
// terminal and the clock.
type app struct {
	out, errOut  io.Writer
	in           *bufio.Reader
	getenv       func(string) string
	workDir      string
	newRPC       func(rawURL string) (*rpcClient, error)
	pollInterval time.Duration
	confirmWait  time.Duration
}

func (a *app) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.errOut, usageText)
		return exitUsage
	}
	command, rest := args[0], args[1:]
	switch command {
	case "info":
		return a.info(ctx, rest)
	case "prepare":
		if len(rest) == 0 {
			fmt.Fprint(a.errOut, usageText)
			return exitUsage
		}
		switch rest[0] {
		case "swap":
			return a.prepareSwap(ctx, rest[1:])
		case "token":
			return a.prepareToken(ctx, rest[1:])
		}
	case "sign":
		return a.sign(ctx, rest)
	case "submit":
		return a.submit(ctx, rest)
	case "verify":
		return a.verify(ctx, rest)
	case "help", "-h", "--help":
		fmt.Fprint(a.out, usageText)
		return exitOK
	}
	fmt.Fprint(a.errOut, usageText)
	return exitUsage
}

func (a *app) flags(name string) *flag.FlagSet {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(a.errOut)
	return set
}

func (a *app) fail(code int, format string, args ...any) int {
	fmt.Fprintf(a.errOut, "demo-wallet: "+format+"\n", args...)
	return code
}

// connect returns a client for the Devnet endpoint, after proving it is Devnet.
func (a *app) connect(ctx context.Context) (*rpcClient, error) {
	raw, err := rpcURL(a.getenv)
	if err != nil {
		return nil, err
	}
	client, err := a.newRPC(raw)
	if err != nil {
		return nil, err
	}
	if err := client.requireDevnet(ctx); err != nil {
		return nil, err
	}
	return client, nil
}

func (a *app) demoAddress(flagValue string) (string, error) {
	if flagValue != "" {
		if _, err := solana.PublicKeyFromBase58(flagValue); err != nil {
			return "", fmt.Errorf("%q is not a valid address", flagValue)
		}
		return flagValue, nil
	}
	return readDemoWallet(a.workDir)
}

func (a *app) keypairPath(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	return strings.TrimSpace(a.getenv(envKeypair))
}

// confirm asks for an explicit yes in the terminal unless -yes was given.
func (a *app) confirm(word string, assumeYes bool) bool {
	if assumeYes {
		return true
	}
	fmt.Fprintf(a.errOut, "Type %q to continue: ", word)
	line, _ := a.in.ReadString('\n')
	return strings.TrimSpace(line) == word
}

func (a *app) info(ctx context.Context, args []string) int {
	set := a.flags("info")
	addressFlag := set.String("address", "", "wallet address (default: the demo wallet)")
	keypairFlag := set.String("keypair", "", "keypair file; only its address is shown")
	if set.Parse(args) != nil {
		return exitUsage
	}
	var address string
	if *keypairFlag != "" {
		key, err := loadKeypair(*keypairFlag)
		if err != nil {
			return a.fail(exitRefused, "%v", err)
		}
		address = key.PublicKey().String()
	} else {
		var err error
		if address, err = a.demoAddress(*addressFlag); err != nil {
			return a.fail(exitUsage, "%v", err)
		}
	}
	client, err := a.connect(ctx)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	wallet := solana.MustPublicKeyFromBase58(address)
	lamports, err := client.balance(ctx, address)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	usdcAccount := associatedToken(wallet, solana.MustPublicKeyFromBase58(circleUSDCMint))
	units, exists, err := client.tokenBalance(ctx, usdcAccount.String())
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	fmt.Fprintf(a.out, "network   devnet (checked by genesis hash)\n")
	fmt.Fprintf(a.out, "wallet    %s\n", address)
	fmt.Fprintf(a.out, "SOL       %s\n", formatAmount(lamports, 9))
	if exists {
		fmt.Fprintf(a.out, "USDC      %s (Circle devnet mint, account %s)\n", formatAmount(units, usdcDecimals), usdcAccount)
	} else {
		fmt.Fprintf(a.out, "USDC      none: the wallet has no USDC account yet (use the Circle faucet)\n")
	}
	return exitOK
}

func (a *app) prepareSwap(ctx context.Context, args []string) int {
	set := a.flags("prepare swap")
	aFlag := set.String("a", "", "wallet that gives SOL and receives USDC (default: the demo wallet)")
	bFlag := set.String("b", "", "wallet that gives USDC and receives SOL")
	solFlag := set.String("sol", "", "SOL a gives to b, such as 1.5")
	usdcFlag := set.String("usdc", "", "USDC b gives to a, such as 10")
	outFlag := set.String("out", "", "file to write the prepared transaction to")
	if set.Parse(args) != nil {
		return exitUsage
	}
	if *bFlag == "" || *outFlag == "" {
		return a.fail(exitUsage, "-b and -out are required")
	}
	addressA, err := a.demoAddress(*aFlag)
	if err != nil {
		return a.fail(exitUsage, "%v", err)
	}
	addressB, err := a.demoAddress(*bFlag)
	if err != nil {
		return a.fail(exitUsage, "%v", err)
	}
	if addressA == addressB {
		return a.fail(exitUsage, "a and b are the same wallet: a swap needs two")
	}
	lamports, err := parseAmount(*solFlag, 9)
	if err != nil {
		return a.fail(exitUsage, "-sol: %v", err)
	}
	usdcUnits, err := parseAmount(*usdcFlag, usdcDecimals)
	if err != nil {
		return a.fail(exitUsage, "-usdc: %v", err)
	}
	client, err := a.connect(ctx)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	keyA, keyB := solana.MustPublicKeyFromBase58(addressA), solana.MustPublicKeyFromBase58(addressB)
	usdc := solana.MustPublicKeyFromBase58(circleUSDCMint)

	balanceA, err := client.balance(ctx, addressA)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	_, aHasAccount, err := client.tokenBalance(ctx, associatedToken(keyA, usdc).String())
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	need := lamports + feeMargin
	if !aHasAccount {
		need += tokenAccountRent
	}
	if balanceA < need {
		return a.fail(exitRefused, "wallet a has %s SOL and needs at least %s SOL (the swap, fees and rent)", formatAmount(balanceA, 9), formatAmount(need, 9))
	}
	unitsB, bHasAccount, err := client.tokenBalance(ctx, associatedToken(keyB, usdc).String())
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	if !bHasAccount || unitsB < usdcUnits {
		return a.fail(exitRefused, "wallet b has %s USDC and must hold at least %s: get Devnet USDC for b at the Circle faucet first", formatAmount(unitsB, usdcDecimals), formatAmount(usdcUnits, usdcDecimals))
	}
	blockhash, lastValid, err := client.latestBlockhash(ctx)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	prepared, _, err := newPreparedTx("swap", swapInstructions(keyA, keyB, lamports, usdcUnits), keyA, blockhash, lastValid)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	if err := prepared.write(*outFlag); err != nil {
		return a.fail(exitRefused, "cannot write %s: %v", *outFlag, err)
	}
	a.printPrepared(prepared, *outFlag, []string{addressA, addressB})
	return exitOK
}

func (a *app) prepareToken(ctx context.Context, args []string) int {
	set := a.flags("prepare token")
	authorityFlag := set.String("authority", "", "wallet that creates the token and pays for it")
	recipientFlag := set.String("recipient", "", "wallet that receives the token (default: the demo wallet)")
	decimalsFlag := set.Int("decimals", 6, "decimals of the new token")
	supplyFlag := set.String("supply", "1000000", "total supply minted to the authority")
	amountFlag := set.String("amount", "1000", "amount sent to the recipient")
	outFlag := set.String("out", "", "file to write the prepared transaction to")
	if set.Parse(args) != nil {
		return exitUsage
	}
	if *authorityFlag == "" || *outFlag == "" {
		return a.fail(exitUsage, "-authority and -out are required")
	}
	if *decimalsFlag < 0 || *decimalsFlag > 9 {
		return a.fail(exitUsage, "-decimals must be between 0 and 9")
	}
	authority, err := a.demoAddress(*authorityFlag)
	if err != nil {
		return a.fail(exitUsage, "%v", err)
	}
	recipient, err := a.demoAddress(*recipientFlag)
	if err != nil {
		return a.fail(exitUsage, "%v", err)
	}
	supply, err := parseAmount(*supplyFlag, *decimalsFlag)
	if err != nil {
		return a.fail(exitUsage, "-supply: %v", err)
	}
	amount, err := parseAmount(*amountFlag, *decimalsFlag)
	if err != nil || amount > supply {
		return a.fail(exitUsage, "-amount must be a positive amount that does not exceed -supply")
	}
	client, err := a.connect(ctx)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	rent, err := client.rentExempt(ctx, mintSize)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	balance, err := client.balance(ctx, authority)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	need := rent + 2*tokenAccountRent + feeMargin
	if balance < need {
		return a.fail(exitRefused, "the authority has %s SOL and needs at least %s SOL (rent and fees)", formatAmount(balance, 9), formatAmount(need, 9))
	}
	blockhash, lastValid, err := client.latestBlockhash(ctx)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	// The mint's address is a new key that signs this one transaction and is
	// dropped. It is not the mint authority: the authority wallet is, and can
	// still mint more of the token.
	mintKey, err := solana.NewRandomPrivateKey()
	if err != nil {
		return a.fail(exitRefused, "cannot create the mint key")
	}
	instructions := tokenInstructions(solana.MustPublicKeyFromBase58(authority), solana.MustPublicKeyFromBase58(recipient),
		mintKey.PublicKey(), rent, uint8(*decimalsFlag), supply, amount)
	prepared, tx, err := newPreparedTx("token", instructions, solana.MustPublicKeyFromBase58(authority), blockhash, lastValid)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	message, err := tx.Message.MarshalBinary()
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	signature, err := mintKey.Sign(message)
	if err != nil {
		return a.fail(exitRefused, "cannot sign with the mint key")
	}
	prepared.Signatures[mintKey.PublicKey().String()] = signature.String()
	if err := prepared.write(*outFlag); err != nil {
		return a.fail(exitRefused, "cannot write %s: %v", *outFlag, err)
	}
	fmt.Fprintf(a.out, "new token mint  %s (not in the app's list of known tokens)\n", mintKey.PublicKey())
	a.printPrepared(prepared, *outFlag, []string{authority})
	return exitOK
}

func (a *app) printPrepared(prepared *preparedTx, path string, signers []string) {
	fmt.Fprintf(a.out, "prepared %s transaction for devnet, written to %s\n", prepared.Kind, path)
	for _, line := range prepared.Summary {
		fmt.Fprintf(a.out, "  - %s\n", line)
	}
	fmt.Fprintf(a.out, "Each of these wallets must sign (demo-wallet sign -in %s -keypair FILE), then submit:\n", path)
	for _, signer := range signers {
		fmt.Fprintf(a.out, "  %s\n", signer)
	}
	fmt.Fprintln(a.out, "The blockhash expires in about a minute: sign and submit without delay, or prepare again.")
}

// inspect loads a prepared file and describes it from its bytes.
func (a *app) inspect(path string) (*preparedTx, *solana.Transaction, []string, error) {
	prepared, err := readPreparedTx(path)
	if err != nil {
		return nil, nil, nil, err
	}
	tx, err := prepared.decode()
	if err != nil {
		return nil, nil, nil, err
	}
	lines, err := describe(&tx.Message)
	if err != nil {
		return nil, nil, nil, err
	}
	return prepared, tx, lines, nil
}

func (a *app) sign(ctx context.Context, args []string) int {
	set := a.flags("sign")
	inFlag := set.String("in", "", "prepared transaction file")
	keypairFlag := set.String("keypair", "", "your keypair file (mode 0600, outside any git tree)")
	yesFlag := set.Bool("yes", false, "do not ask for the confirmation")
	if set.Parse(args) != nil {
		return exitUsage
	}
	if *inFlag == "" {
		return a.fail(exitUsage, "-in is required")
	}
	key, err := loadKeypair(a.keypairPath(*keypairFlag))
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	prepared, tx, lines, err := a.inspect(*inFlag)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	signer := key.PublicKey()
	if !containsSigner(requiredSigners(tx), signer.String()) {
		return a.fail(exitRefused, "the wallet %s is not a signer of this transaction", signer)
	}
	if _, already := prepared.Signatures[signer.String()]; already {
		return a.fail(exitRefused, "the wallet %s has already signed", signer)
	}
	if _, err := a.connect(ctx); err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	fmt.Fprintf(a.out, "network  devnet (checked by genesis hash)\nsigning  %s\nthis transaction will:\n", signer)
	for _, line := range lines {
		fmt.Fprintf(a.out, "  - %s\n", line)
	}
	if !a.confirm("sign", *yesFlag) {
		return a.fail(exitRefused, "not confirmed; nothing was signed")
	}
	message, err := tx.Message.MarshalBinary()
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	signature, err := key.Sign(message)
	if err != nil {
		return a.fail(exitRefused, "cannot sign")
	}
	prepared.Signatures[signer.String()] = signature.String()
	if err := prepared.write(*inFlag); err != nil {
		return a.fail(exitRefused, "cannot write %s: %v", *inFlag, err)
	}
	if left := prepared.missing(tx); len(left) > 0 {
		fmt.Fprintf(a.out, "signed. Still to sign: %s\n", strings.Join(left, ", "))
	} else {
		fmt.Fprintf(a.out, "signed. Every signer has signed: submit with  demo-wallet submit -in %s\n", *inFlag)
	}
	return exitOK
}

func (a *app) submit(ctx context.Context, args []string) int {
	set := a.flags("submit")
	inFlag := set.String("in", "", "prepared transaction file")
	yesFlag := set.Bool("yes", false, "do not ask for the confirmation")
	if set.Parse(args) != nil {
		return exitUsage
	}
	if *inFlag == "" {
		return a.fail(exitUsage, "-in is required")
	}
	prepared, tx, lines, err := a.inspect(*inFlag)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	if left := prepared.missing(tx); len(left) > 0 {
		return a.fail(exitRefused, "not signed by: %s", strings.Join(left, ", "))
	}
	if err := tx.VerifySignatures(); err != nil {
		return a.fail(exitRefused, "the signatures do not verify")
	}
	client, err := a.connect(ctx)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	valid, err := client.blockhashValid(ctx, prepared.Blockhash)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	if !valid {
		return a.fail(exitRefused, "the blockhash expired; prepare the transaction again and sign it again")
	}
	fmt.Fprintf(a.out, "network  devnet (checked by genesis hash)\nsubmitting this %s transaction:\n", prepared.Kind)
	for _, line := range lines {
		fmt.Fprintf(a.out, "  - %s\n", line)
	}
	if !a.confirm("submit", *yesFlag) {
		return a.fail(exitRefused, "not confirmed; nothing was sent")
	}
	raw, err := tx.MarshalBinary()
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	signature, err := client.send(ctx, base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		// A refusal at preflight means nothing was sent.
		return a.fail(exitRefused, "the node refused the transaction: %v", err)
	}
	fmt.Fprintf(a.out, "sent  %s\n", signature)
	return a.waitConfirmed(ctx, client, signature)
}

// waitConfirmed polls the signature. It never sends the transaction again: a
// timeout is an unknown outcome, settled by verify, not by another send.
func (a *app) waitConfirmed(ctx context.Context, client *rpcClient, signature string) int {
	deadline := time.Now().Add(a.confirmWait)
	for {
		status, err := client.status(ctx, signature)
		if err == nil && status != nil {
			if status.Err != nil {
				fmt.Fprintf(a.out, "failed on chain: %v\n", status.Err)
				a.printResult(signature, status, false)
				return exitRefused
			}
			if status.ConfirmationStatus == "confirmed" || status.ConfirmationStatus == "finalized" {
				fmt.Fprintf(a.out, "confirmed  slot %d  %s\n", status.Slot, explorerBase+signature+"?cluster=devnet")
				a.printResult(signature, status, true)
				return exitOK
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			fmt.Fprintf(a.errOut, "demo-wallet: not confirmed in time. It may still land: run  demo-wallet verify -signature %s  before doing anything else. It is not sent again.\n", signature)
			return exitUnknown
		}
		time.Sleep(a.pollInterval)
	}
}

func (a *app) printResult(signature string, status *signatureStatus, ok bool) {
	result, _ := json.Marshal(map[string]any{
		"network": "devnet", "signature": signature, "slot": status.Slot, "confirmed": ok,
		"status": status.ConfirmationStatus, "explorer": explorerBase + signature + "?cluster=devnet",
	})
	fmt.Fprintln(a.out, string(result))
}

func (a *app) verify(ctx context.Context, args []string) int {
	set := a.flags("verify")
	signatureFlag := set.String("signature", "", "transaction signature")
	walletFlag := set.String("wallet", "", "wallet whose movements to show (default: the demo wallet)")
	if set.Parse(args) != nil {
		return exitUsage
	}
	if *signatureFlag == "" {
		return a.fail(exitUsage, "-signature is required")
	}
	if _, err := solana.SignatureFromBase58(*signatureFlag); err != nil {
		return a.fail(exitUsage, "the signature is not valid base58")
	}
	wallet, err := a.demoAddress(*walletFlag)
	if err != nil {
		return a.fail(exitUsage, "%v", err)
	}
	client, err := a.connect(ctx)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	report, err := client.transaction(ctx, *signatureFlag)
	if err != nil {
		return a.fail(exitRefused, "%v", err)
	}
	if report == nil || report.Meta == nil {
		return a.fail(exitRefused, "the network does not know this transaction (yet)")
	}
	if report.Meta.Err != nil {
		return a.fail(exitRefused, "the transaction failed on chain: %v", report.Meta.Err)
	}
	fmt.Fprintf(a.out, "network   devnet (checked by genesis hash)\nsignature %s\nslot      %d\n", *signatureFlag, report.Slot)
	if report.BlockTime != nil {
		fmt.Fprintf(a.out, "time      %s\n", time.Unix(*report.BlockTime, 0).UTC().Format(time.RFC3339))
	}
	fmt.Fprintf(a.out, "fee       %s SOL\n", formatAmount(report.Meta.Fee, 9))
	index := -1
	for i, key := range report.Transaction.Message.AccountKeys {
		if key == wallet {
			index = i
		}
	}
	if index < 0 {
		fmt.Fprintf(a.out, "wallet    %s is not an account of this transaction\n", wallet)
		return exitRefused
	}
	fmt.Fprintf(a.out, "wallet    %s is in the transaction\n", wallet)
	if index < len(report.Meta.PreBalances) && index < len(report.Meta.PostBalances) {
		delta := int64(report.Meta.PostBalances[index]) - int64(report.Meta.PreBalances[index])
		fmt.Fprintf(a.out, "SOL       %s%s (fee included when the wallet pays it)\n", sign(delta), formatAmount(uint64(abs(delta)), 9))
	}
	for mint, delta := range tokenDeltas(report, wallet) {
		fmt.Fprintf(a.out, "token     %s%d base units of %s\n", sign(delta), abs(delta), mint)
	}
	result, _ := json.Marshal(map[string]any{"network": "devnet", "signature": *signatureFlag, "slot": report.Slot, "confirmed": true, "wallet_in_transaction": true})
	fmt.Fprintln(a.out, string(result))
	return exitOK
}

func tokenDeltas(report *transactionReport, wallet string) map[string]int64 {
	totals := map[string]int64{}
	add := func(entries []tokenBalanceEntry, sign int64) {
		for _, entry := range entries {
			if entry.Owner != wallet {
				continue
			}
			var amount int64
			if _, err := fmt.Sscanf(entry.UITokenAmount.Amount, "%d", &amount); err == nil {
				totals[entry.Mint] += sign * amount
			}
		}
	}
	add(report.Meta.PostTokenBalances, 1)
	add(report.Meta.PreTokenBalances, -1)
	for mint, delta := range totals {
		if delta == 0 {
			delete(totals, mint)
		}
	}
	return totals
}

func sign(delta int64) string {
	if delta < 0 {
		return "-"
	}
	return "+"
}

func abs(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
