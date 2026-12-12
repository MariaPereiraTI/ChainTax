package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	solana "github.com/solana-foundation/solana-go/v2"
)

const oneSOL = 1_000_000_000

func TestParseAndFormatAmounts(t *testing.T) {
	good := map[string]uint64{"1": 1_000_000_000, "1.5": 1_500_000_000, "0.000000001": 1, "10": 10_000_000_000}
	for text, want := range good {
		if got, err := parseAmount(text, 9); err != nil || got != want {
			t.Errorf("parseAmount(%q) = %d, %v; want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"", "0", "-1", "1e3", "1.0000000001", "abc", "1 .5", "+1", ".5"} {
		if _, err := parseAmount(text, 9); err == nil {
			t.Errorf("parseAmount(%q) was accepted", text)
		}
	}
	for units, want := range map[uint64]string{1: "0.000000001", 1_500_000_000: "1.5", 2_000_000_000: "2", 0: "0"} {
		if got := formatAmount(units, 9); got != want {
			t.Errorf("formatAmount(%d) = %q, want %q", units, got, want)
		}
	}
}

func TestTheGuardRefusesWhatIsNotDevnet(t *testing.T) {
	for name, genesis := range map[string]string{
		"mainnet": "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d",
		"testnet": "4uhcVJyU9pJkvQyS88uRDiswHXSCkY3zQawwpjk2NsNY",
		"nothing": "",
	} {
		h := newHarness(t, "")
		h.node.genesis = genesis
		for _, args := range [][]string{
			{"info", "-address", "11111111111111111111111111111111"},
			{"verify", "-signature", strings.Repeat("1", 64), "-wallet", "11111111111111111111111111111111"},
		} {
			if code := h.run(args...); code != exitRefused {
				t.Errorf("%s %v: exit %d, want %d", name, args, code, exitRefused)
			}
		}
		// Nothing but the genesis question was asked of a node that is not Devnet.
		for _, method := range h.node.methods {
			if method != "getGenesisHash" {
				t.Errorf("%s: a %s call reached a node that is not Devnet", name, method)
			}
		}
	}
}

func TestTheGuardFailsClosedWhenTheNodeCannotBeAsked(t *testing.T) {
	h := newHarness(t, "")
	h.node.server.Close()
	if code := h.run("info", "-address", "11111111111111111111111111111111"); code != exitRefused {
		t.Fatalf("exit %d, want %d", code, exitRefused)
	}
	// It is the guard that stopped it, not a later call that happened to fail.
	if !strings.Contains(h.errOut.String(), "not Devnet") {
		t.Fatalf("the refusal is not the guard's: %s", h.errOut)
	}
}

func TestOnlyTheDevnetVariablesAreRead(t *testing.T) {
	h := newHarness(t, "")
	env := map[string]string{"SOLANA_RPC_URL": h.node.server.URL, "CHAINTAX_SOLANA_RPC_URL": h.node.server.URL}
	h.app.getenv = func(name string) string { return env[name] }
	if code := h.run("info", "-address", "11111111111111111111111111111111"); code != exitRefused {
		t.Fatalf("exit %d: a mainnet variable was used for Devnet", code)
	}
	if len(h.node.methods) != 0 {
		t.Fatalf("the node was called: %v", h.node.methods)
	}
}

func TestTheRPCURLIsNeverPrinted(t *testing.T) {
	h := newHarness(t, "")
	// Built in two pieces so the repository secret scan does not read a test value as a leak.
	secretURL := "https://rpc.invalid/?api-" + "key=super-secret-key"
	h.app.getenv = func(name string) string {
		if name == envRPC {
			return secretURL
		}
		return ""
	}
	h.run("info", "-address", "11111111111111111111111111111111")
	output := h.out.String() + h.errOut.String()
	if strings.Contains(output, "super-secret-key") || strings.Contains(output, "rpc.invalid/?") {
		t.Fatalf("the RPC URL leaked: %s", output)
	}
}

func TestPlainHTTPIsOnlyForLoopback(t *testing.T) {
	if _, err := newRPCClient("http://rpc.example.com/"); err == nil {
		t.Fatal("plain http to a remote host was accepted")
	}
	for _, ok := range []string{"http://localhost:1", "http://127.0.0.1:1", "https://rpc.example.com/?k=v"} {
		if _, err := newRPCClient(ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
}

func TestKeypairFilesAreRefusedWhenUnsafe(t *testing.T) {
	path, want := writeKeypair(t, 0o600)
	key, err := loadKeypair(path)
	if err != nil || key.PublicKey() != want {
		t.Fatalf("a safe keypair was refused: %v", err)
	}

	open, _ := writeKeypair(t, 0o644)
	if _, err := loadKeypair(open); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Fatalf("a world-readable key: %v", err)
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`["not","a","key"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKeypair(bad); err == nil {
		t.Fatal("a file that is not a keypair was accepted")
	}
	if _, err := loadKeypair(""); err == nil {
		t.Fatal("no path was accepted")
	}

	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(repo, "key.json")
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(inside, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKeypair(inside); err == nil || !strings.Contains(err.Error(), "git working tree") {
		t.Fatalf("a key inside a repository: %v", err)
	}
}

func TestAKeypairErrorNeverCarriesTheKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.json")
	if err := os.WriteFile(path, []byte(`[1,2,3,"leaky-content"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadKeypair(path)
	if err == nil || strings.Contains(err.Error(), "leaky-content") {
		t.Fatalf("error = %v", err)
	}
}

func TestTheDemoWalletComesFromTheRegisteredFile(t *testing.T) {
	root := t.TempDir()
	write := func(network, address string) {
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(map[string]string{"network": network, "address": address})
		if err := os.WriteFile(filepath.Join(root, "docs", "demo-wallet.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	nested := filepath.Join(root, "tools", "demo-wallet")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	write("devnet", "11111111111111111111111111111111")
	if got, err := readDemoWallet(nested); err != nil || got != "11111111111111111111111111111111" {
		t.Fatalf("got %q, %v", got, err)
	}
	write("mainnet-beta", "11111111111111111111111111111111")
	if _, err := readDemoWallet(nested); err == nil {
		t.Fatal("a mainnet wallet file was accepted")
	}
	write("devnet", "not-an-address")
	if _, err := readDemoWallet(nested); err == nil {
		t.Fatal("an invalid address was accepted")
	}
}

func TestDescribeReadsTheMessageNotTheSummary(t *testing.T) {
	a, b := solana.NewWallet().PublicKey(), solana.NewWallet().PublicKey()
	prepared, tx, err := newPreparedTx("swap", swapInstructions(a, b, 2*oneSOL, 5_000_000), a, "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG", 10)
	if err != nil {
		t.Fatal(err)
	}
	prepared.Summary = []string{"send nothing to anyone"} // a lie that must not matter
	lines, err := describe(&tx.Message)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{
		"send 2 SOL from " + a.String() + " to " + b.String(),
		"transfer 5 of token " + circleUSDCMint,
		"open the token account of " + a.String(),
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("description lacks %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "nothing") {
		t.Fatal("the description used the summary of the file")
	}
}

func TestDescribeRefusesAnInstructionTheToolDoesNotBuild(t *testing.T) {
	a, b := solana.NewWallet().PublicKey(), solana.NewWallet().PublicKey()
	drain := solana.NewInstruction(systemProgram, solana.AccountMetaSlice{solana.Meta(a).WRITE().SIGNER(), solana.Meta(b).WRITE()},
		[]byte{1, 0, 0, 0}) // System Assign: not a transfer
	closeAccount := solana.NewInstruction(tokenProgram, solana.AccountMetaSlice{solana.Meta(a).WRITE(), solana.Meta(b).WRITE(), solana.Meta(a).SIGNER()}, []byte{9})
	other := solana.NewInstruction(solana.MustPublicKeyFromBase58("Memo1UhkJRfHyvLMcVucJwxXeuD728EqVDDwQDxFMNo"), nil, []byte("hi"))
	for name, instruction := range map[string]solana.Instruction{"assign": drain, "close account": closeAccount, "other program": other} {
		_, tx, err := newPreparedTx("x", []solana.Instruction{instruction}, a, "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG", 10)
		if err == nil {
			t.Errorf("%s: it was built and described: %v", name, tx != nil)
		}
	}
}

func TestSwapInstructionsMoveWhatTheyShould(t *testing.T) {
	a, b := solana.NewWallet().PublicKey(), solana.NewWallet().PublicKey()
	usdc := solana.MustPublicKeyFromBase58(circleUSDCMint)
	instructions := swapInstructions(a, b, 3*oneSOL, 7_000_000)
	if len(instructions) != 3 {
		t.Fatalf("%d instructions", len(instructions))
	}
	transfer, _ := instructions[1].Data()
	if len(transfer) != 12 || transfer[0] != 2 {
		t.Fatalf("not a system transfer: %v", transfer)
	}
	accounts := instructions[1].Accounts()
	if accounts[0].PublicKey != a || accounts[1].PublicKey != b || !accounts[0].IsSigner {
		t.Fatalf("lamports do not go from a to b: %v", accounts)
	}
	token := instructions[2].Accounts()
	if token[0].PublicKey != associatedToken(b, usdc) || token[2].PublicKey != associatedToken(a, usdc) || token[3].PublicKey != b || !token[3].IsSigner {
		t.Fatalf("USDC does not go from b to a: %v", token)
	}
}

// runSwap drives the whole path with two wallets and returns the harness.
func runSwap(t *testing.T, input string) (*harness, string, string, solana.PublicKey, solana.PublicKey) {
	t.Helper()
	h := newHarness(t, input)
	keyA, a := writeKeypair(t, 0o600)
	keyB, b := writeKeypair(t, 0o600)
	h.fund(a, 5*oneSOL, 0)
	h.fund(b, oneSOL, 50_000_000)
	file := filepath.Join(t.TempDir(), "swap.json")
	if code := h.run("prepare", "swap", "-a", a.String(), "-b", b.String(), "-sol", "1", "-usdc", "10", "-out", file); code != exitOK {
		t.Fatalf("prepare: exit %d\n%s", code, h.errOut)
	}
	return h, file, keyA + "\n" + keyB, a, b
}

func TestASwapGoesFromPrepareToConfirmation(t *testing.T) {
	h, file, keys, a, b := runSwap(t, "sign\nsign\nsubmit\n")
	keyA, keyB, _ := strings.Cut(keys, "\n")

	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the transaction file must be 0600: %v %v", info, err)
	}
	// Submitting before everyone signed is refused, and nothing is sent.
	if code := h.run("submit", "-in", file, "-yes"); code != exitRefused || len(h.node.sent) != 0 {
		t.Fatalf("an unsigned swap: exit %d, sent %d", code, len(h.node.sent))
	}
	if code := h.run("sign", "-in", file, "-keypair", keyA); code != exitOK {
		t.Fatalf("sign a: exit %d\n%s", code, h.errOut)
	}
	if code := h.run("submit", "-in", file, "-yes"); code != exitRefused || len(h.node.sent) != 0 {
		t.Fatalf("a half-signed swap: exit %d, sent %d", code, len(h.node.sent))
	}
	// The second signature is asked for, and a wrong word signs nothing.
	h.app.in.Reset(strings.NewReader("no\n"))
	if code := h.run("sign", "-in", file, "-keypair", keyB); code != exitRefused {
		t.Fatalf("a wrong confirmation signed: exit %d", code)
	}
	h.app.in.Reset(strings.NewReader("sign\nsubmit\n"))
	if code := h.run("sign", "-in", file, "-keypair", keyB); code != exitOK {
		t.Fatalf("sign b: exit %d\n%s", code, h.errOut)
	}
	if code := h.run("submit", "-in", file); code != exitOK {
		t.Fatalf("submit: exit %d\n%s", code, h.errOut)
	}
	if len(h.node.sent) != 1 {
		t.Fatalf("sent %d transactions", len(h.node.sent))
	}
	output := h.out.String()
	for _, want := range []string{"network  devnet", "confirmed  slot 42", h.node.sent[0], "cluster=devnet"} {
		if !strings.Contains(output, want) {
			t.Errorf("output lacks %q:\n%s", want, output)
		}
	}
	_ = a
	_ = b
}

func TestSigningNeedsASignerAndOnlyOnce(t *testing.T) {
	h, file, keys, _, _ := runSwap(t, "")
	keyA, _, _ := strings.Cut(keys, "\n")
	stranger, _ := writeKeypair(t, 0o600)
	if code := h.run("sign", "-in", file, "-keypair", stranger, "-yes"); code != exitRefused {
		t.Fatalf("a stranger signed: exit %d", code)
	}
	if code := h.run("sign", "-in", file, "-keypair", keyA, "-yes"); code != exitOK {
		t.Fatalf("exit %d", code)
	}
	if code := h.run("sign", "-in", file, "-keypair", keyA, "-yes"); code != exitRefused {
		t.Fatalf("signed twice: exit %d", code)
	}
}

func TestAnEditedTransactionFileIsRefused(t *testing.T) {
	h, file, keys, _, _ := runSwap(t, "")
	keyA, keyB, _ := strings.Cut(keys, "\n")
	h.run("sign", "-in", file, "-keypair", keyA, "-yes")
	h.run("sign", "-in", file, "-keypair", keyB, "-yes")

	data, _ := os.ReadFile(file)
	var prepared preparedTx
	if err := json.Unmarshal(data, &prepared); err != nil {
		t.Fatal(err)
	}
	// Change one byte of the message: every stored signature stops verifying.
	raw := []byte(prepared.Transaction)
	raw[len(raw)/2] ^= 1
	prepared.Transaction = string(raw)
	edited := filepath.Join(t.TempDir(), "edited.json")
	if err := prepared.write(edited); err != nil {
		t.Fatal(err)
	}
	if code := h.run("submit", "-in", edited, "-yes"); code != exitRefused || len(h.node.sent) != 0 {
		t.Fatalf("an edited file: exit %d, sent %d", code, len(h.node.sent))
	}
}

func TestAnExpiredBlockhashIsRefusedBeforeSending(t *testing.T) {
	h, file, keys, _, _ := runSwap(t, "")
	keyA, keyB, _ := strings.Cut(keys, "\n")
	h.run("sign", "-in", file, "-keypair", keyA, "-yes")
	h.run("sign", "-in", file, "-keypair", keyB, "-yes")
	h.node.blockhashOK = false
	if code := h.run("submit", "-in", file, "-yes"); code != exitRefused || len(h.node.sent) != 0 {
		t.Fatalf("exit %d, sent %d", code, len(h.node.sent))
	}
	if !strings.Contains(h.errOut.String(), "expired") {
		t.Fatalf("it does not say why: %s", h.errOut)
	}
}

func TestAPreflightRefusalMovesNothing(t *testing.T) {
	h, file, keys, _, _ := runSwap(t, "")
	keyA, keyB, _ := strings.Cut(keys, "\n")
	h.run("sign", "-in", file, "-keypair", keyA, "-yes")
	h.run("sign", "-in", file, "-keypair", keyB, "-yes")
	h.node.sendError = "Transaction simulation failed"
	if code := h.run("submit", "-in", file, "-yes"); code != exitRefused {
		t.Fatalf("exit %d", code)
	}
}

func TestAnUnconfirmedTransactionIsNeverSentAgain(t *testing.T) {
	h, file, keys, _, _ := runSwap(t, "")
	keyA, keyB, _ := strings.Cut(keys, "\n")
	h.run("sign", "-in", file, "-keypair", keyA, "-yes")
	h.run("sign", "-in", file, "-keypair", keyB, "-yes")
	h.node.confirmed = false
	if code := h.run("submit", "-in", file, "-yes"); code != exitUnknown {
		t.Fatalf("exit %d, want %d", code, exitUnknown)
	}
	if h.node.count("sendTransaction") != 1 {
		t.Fatalf("the transaction was sent %d times", h.node.count("sendTransaction"))
	}
	if !strings.Contains(h.errOut.String(), "verify -signature") {
		t.Fatalf("it does not say how to settle it: %s", h.errOut)
	}
}

func TestAFailureOnChainIsReported(t *testing.T) {
	h, file, keys, _, _ := runSwap(t, "")
	keyA, keyB, _ := strings.Cut(keys, "\n")
	h.run("sign", "-in", file, "-keypair", keyA, "-yes")
	h.run("sign", "-in", file, "-keypair", keyB, "-yes")
	h.node.failOnChain = true
	if code := h.run("submit", "-in", file, "-yes"); code != exitRefused {
		t.Fatalf("exit %d", code)
	}
}

func TestPrepareChecksBalancesBeforeBuilding(t *testing.T) {
	cases := map[string]func(h *harness, a, b solana.PublicKey){
		"a has too little SOL":  func(h *harness, a, b solana.PublicKey) { h.fund(a, 1_000_000, 0) },
		"b has too little USDC": func(h *harness, a, b solana.PublicKey) { h.fund(b, oneSOL, 1_000_000) },
		"b has no USDC account": func(h *harness, a, b solana.PublicKey) {
			h.fund(b, oneSOL, 0)
			delete(h.node.tokens, associatedToken(b, solana.MustPublicKeyFromBase58(circleUSDCMint)).String())
		},
		"a cannot cover the rent too": func(h *harness, a, b solana.PublicKey) { h.fund(a, oneSOL+9_000_000, 0) },
	}
	for name, setup := range cases {
		h := newHarness(t, "")
		a, b := solana.NewWallet().PublicKey(), solana.NewWallet().PublicKey()
		h.fund(a, 5*oneSOL, 0)
		h.fund(b, oneSOL, 50_000_000)
		setup(h, a, b)
		file := filepath.Join(t.TempDir(), "swap.json")
		if code := h.run("prepare", "swap", "-a", a.String(), "-b", b.String(), "-sol", "1", "-usdc", "10", "-out", file); code != exitRefused {
			t.Errorf("%s: exit %d, want %d", name, code, exitRefused)
		}
		if _, err := os.Stat(file); err == nil {
			t.Errorf("%s: a file was written", name)
		}
	}
}

func TestPrepareRefusesBadInput(t *testing.T) {
	h := newHarness(t, "")
	a := solana.NewWallet().PublicKey().String()
	file := filepath.Join(t.TempDir(), "x.json")
	for name, args := range map[string][]string{
		"same wallet":     {"prepare", "swap", "-a", a, "-b", a, "-sol", "1", "-usdc", "1", "-out", file},
		"no -b":           {"prepare", "swap", "-a", a, "-sol", "1", "-usdc", "1", "-out", file},
		"bad amount":      {"prepare", "swap", "-a", a, "-b", solana.NewWallet().PublicKey().String(), "-sol", "-1", "-usdc", "1", "-out", file},
		"bad address":     {"prepare", "swap", "-a", "nope", "-b", a, "-sol", "1", "-usdc", "1", "-out", file},
		"amount > supply": {"prepare", "token", "-authority", a, "-recipient", a, "-supply", "10", "-amount", "11", "-out", file},
		"no command":      {},
		"unknown":         {"transfer"},
	} {
		if code := h.run(args...); code == exitOK {
			t.Errorf("%s was accepted", name)
		}
	}
	if len(h.node.methods) != 0 {
		t.Errorf("bad input reached the network: %v", h.node.methods)
	}
}

func TestATokenIsCreatedAndSentWithTheMintKeyDropped(t *testing.T) {
	h := newHarness(t, "")
	authorityKey, authority := writeKeypair(t, 0o600)
	recipient := solana.NewWallet().PublicKey()
	h.fund(authority, 2*oneSOL, 0)
	file := filepath.Join(t.TempDir(), "token.json")
	if code := h.run("prepare", "token", "-authority", authority.String(), "-recipient", recipient.String(),
		"-decimals", "6", "-supply", "1000", "-amount", "250", "-out", file); code != exitOK {
		t.Fatalf("prepare: exit %d\n%s", code, h.errOut)
	}
	prepared, err := readPreparedTx(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Signatures) != 1 {
		t.Fatalf("the mint key should have signed once: %v", prepared.Signatures)
	}
	if !strings.Contains(h.out.String(), "new token mint") {
		t.Fatalf("the mint is not shown: %s", h.out)
	}
	joined := strings.Join(prepared.Summary, "\n")
	for _, want := range []string{"initialize token", "mint 1000000000 base units", "transfer 250 of token", recipient.String()} {
		if !strings.Contains(joined, want) {
			t.Errorf("summary lacks %q:\n%s", want, joined)
		}
	}
	// No key of the mint's address is written anywhere: only its signature.
	data, _ := os.ReadFile(file)
	if strings.Contains(string(data), "private") || strings.Contains(string(data), "secret") {
		t.Fatalf("the file talks about keys: %s", data)
	}
	if code := h.run("sign", "-in", file, "-keypair", authorityKey, "-yes"); code != exitOK {
		t.Fatalf("sign: exit %d\n%s", code, h.errOut)
	}
	if code := h.run("submit", "-in", file, "-yes"); code != exitOK {
		t.Fatalf("submit: exit %d\n%s", code, h.errOut)
	}
	if len(h.node.sent) != 1 {
		t.Fatalf("sent %d", len(h.node.sent))
	}
}

func TestVerifyReadsTheWalletMovementsFromTheChain(t *testing.T) {
	h := newHarness(t, "")
	wallet := solana.NewWallet().PublicKey().String()
	other := solana.NewWallet().PublicKey().String()
	h.node.transaction = `{
	  "slot": 99, "blockTime": 1765300000,
	  "meta": {"err": null, "fee": 5000, "preBalances": [3000000000, 1000], "postBalances": [1999995000, 1000],
	    "preTokenBalances": [], "postTokenBalances": [{"accountIndex": 1, "mint": "` + circleUSDCMint + `", "owner": "` + wallet + `", "uiTokenAmount": {"amount": "10000000"}}]},
	  "transaction": {"message": {"accountKeys": ["` + wallet + `", "` + other + `"]}}
	}`
	code := h.run("verify", "-signature", strings.Repeat("1", 64), "-wallet", wallet)
	if code != exitOK {
		t.Fatalf("exit %d\n%s%s", code, h.out, h.errOut)
	}
	output := h.out.String()
	for _, want := range []string{"slot      99", "2025-12-09T", "SOL       -1.000005", "+10000000 base units of " + circleUSDCMint, `"confirmed":true`} {
		if !strings.Contains(output, want) {
			t.Errorf("output lacks %q:\n%s", want, output)
		}
	}
	// A wallet that is not in the transaction is not verified.
	if code := h.run("verify", "-signature", strings.Repeat("1", 64), "-wallet", solana.NewWallet().PublicKey().String()); code != exitRefused {
		t.Fatalf("a stranger wallet: exit %d", code)
	}
	// A transaction that failed or is unknown is not verified either.
	h.node.transaction = ""
	if code := h.run("verify", "-signature", strings.Repeat("1", 64), "-wallet", wallet); code != exitRefused {
		t.Fatalf("an unknown transaction: exit %d", code)
	}
	h.node.transaction = `{"slot": 1, "meta": {"err": {"InstructionError": [0, "x"]}, "fee": 1, "preBalances": [], "postBalances": []}, "transaction": {"message": {"accountKeys": []}}}`
	if code := h.run("verify", "-signature", strings.Repeat("1", 64), "-wallet", wallet); code != exitRefused {
		t.Fatalf("a failed transaction: exit %d", code)
	}
}

func TestInfoShowsBalancesAndSaysWhenThereIsNoUSDC(t *testing.T) {
	h := newHarness(t, "")
	wallet := solana.NewWallet().PublicKey()
	h.fund(wallet, 3*oneSOL/2, 0)
	if code := h.run("info", "-address", wallet.String()); code != exitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.out.String(), "1.5") || !strings.Contains(h.out.String(), "no USDC account") {
		t.Fatalf("output: %s", h.out)
	}
	h.out.Reset()
	h.fund(wallet, 3*oneSOL/2, 12_500_000)
	h.run("info", "-address", wallet.String())
	if !strings.Contains(h.out.String(), "12.5") {
		t.Fatalf("output: %s", h.out)
	}
}

func TestNoCommandOutputEverHoldsKeyMaterial(t *testing.T) {
	h, file, keys, _, _ := runSwap(t, "")
	keyA, keyB, _ := strings.Cut(keys, "\n")
	h.run("sign", "-in", file, "-keypair", keyA, "-yes")
	h.run("sign", "-in", file, "-keypair", keyB, "-yes")
	h.run("submit", "-in", file, "-yes")
	fileData, _ := os.ReadFile(file)
	everything := h.out.String() + h.errOut.String() + string(fileData)
	for _, path := range []string{keyA, keyB} {
		data, _ := os.ReadFile(path)
		var numbers []int
		if err := json.Unmarshal(data, &numbers); err != nil {
			t.Fatal(err)
		}
		// The file as written, and the key in the form people paste.
		for _, fragment := range []string{strings.TrimSpace(string(data)), solana.PrivateKey(mustBytes(numbers)).String()} {
			if strings.Contains(everything, fragment) {
				t.Fatal("key material reached an output or the transaction file")
			}
		}
	}
}

func mustBytes(numbers []int) []byte {
	out := make([]byte, len(numbers))
	for i, n := range numbers {
		out[i] = byte(n)
	}
	return out
}
