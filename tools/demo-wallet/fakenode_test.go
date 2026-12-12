package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	solana "github.com/solana-foundation/solana-go/v2"
)

// fakeNode is a JSON-RPC node with just enough state for the tool: balances,
// token balances, a blockhash and the transactions it was sent.
type fakeNode struct {
	mu          sync.Mutex
	genesis     string
	balances    map[string]uint64
	tokens      map[string]uint64 // token account -> raw amount
	blockhashOK bool
	sendError   string
	confirmed   bool // whether getSignatureStatuses knows what was sent
	failOnChain bool
	methods     []string
	sent        []string
	server      *httptest.Server
	transaction string // JSON served by getTransaction, when set
}

func newFakeNode(t *testing.T) *fakeNode {
	t.Helper()
	node := &fakeNode{genesis: devnetGenesis, balances: map[string]uint64{}, tokens: map[string]uint64{}, blockhashOK: true, confirmed: true}
	node.server = httptest.NewServer(http.HandlerFunc(node.handle))
	t.Cleanup(node.server.Close)
	return node
}

func (n *fakeNode) count(method string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	total := 0
	for _, name := range n.methods {
		if name == method {
			total++
		}
	}
	return total
}

func (n *fakeNode) handle(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	_ = json.NewDecoder(r.Body).Decode(&request)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.methods = append(n.methods, request.Method)
	text := func(i int) string {
		var out string
		if i < len(request.Params) {
			_ = json.Unmarshal(request.Params[i], &out)
		}
		return out
	}
	reply := func(result any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}
	fail := func(code int, message string) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "error": map[string]any{"code": code, "message": message}})
	}
	switch request.Method {
	case "getGenesisHash":
		reply(n.genesis)
	case "getBalance":
		reply(map[string]any{"value": n.balances[text(0)]})
	case "getTokenAccountBalance":
		amount, ok := n.tokens[text(0)]
		if !ok {
			fail(-32602, "Invalid param: could not find account")
			return
		}
		reply(map[string]any{"value": map[string]any{"amount": formatInt(amount)}})
	case "getMinimumBalanceForRentExemption":
		reply(1_461_600)
	case "getLatestBlockhash":
		reply(map[string]any{"value": map[string]any{"blockhash": "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG", "lastValidBlockHeight": 1000}})
	case "isBlockhashValid":
		reply(map[string]any{"value": n.blockhashOK})
	case "sendTransaction":
		if n.sendError != "" {
			fail(-32002, n.sendError)
			return
		}
		raw, _ := base64.StdEncoding.DecodeString(text(0))
		tx, err := solana.TransactionFromBytes(raw)
		if err != nil {
			fail(-32602, "bad transaction")
			return
		}
		n.sent = append(n.sent, tx.Signatures[0].String())
		reply(tx.Signatures[0].String())
	case "getSignatureStatuses":
		if !n.confirmed || len(n.sent) == 0 {
			reply(map[string]any{"value": []any{nil}})
			return
		}
		var errValue any
		if n.failOnChain {
			errValue = map[string]any{"InstructionError": []any{0, "Custom"}}
		}
		reply(map[string]any{"value": []any{map[string]any{"slot": 42, "err": errValue, "confirmationStatus": "confirmed"}}})
	case "getTransaction":
		if n.transaction == "" {
			reply(nil)
			return
		}
		var generic any
		_ = json.Unmarshal([]byte(n.transaction), &generic)
		reply(generic)
	default:
		fail(-32601, "method not found")
	}
}

func formatInt(value uint64) string { return strconv.FormatUint(value, 10) }

// writeKeypair writes a fresh keypair in the solana-keygen format and returns
// its path and public key.
func writeKeypair(t *testing.T, mode os.FileMode) (string, solana.PublicKey) {
	t.Helper()
	key, err := solana.NewRandomPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	numbers := make([]int, len(key))
	for i, b := range key {
		numbers[i] = int(b)
	}
	data, _ := json.Marshal(numbers)
	path := filepath.Join(t.TempDir(), "key.json")
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path, key.PublicKey()
}

type harness struct {
	app    *app
	node   *fakeNode
	out    *bytes.Buffer
	errOut *bytes.Buffer
}

// newHarness builds the tool against a fake node. input is what the person
// types at the confirmation prompts.
func newHarness(t *testing.T, input string) *harness {
	t.Helper()
	node := newFakeNode(t)
	h := &harness{node: node, out: &bytes.Buffer{}, errOut: &bytes.Buffer{}}
	env := map[string]string{envRPC: node.server.URL}
	h.app = &app{
		out: h.out, errOut: h.errOut, in: bufio.NewReader(strings.NewReader(input)),
		getenv:  func(name string) string { return env[name] },
		workDir: t.TempDir(), newRPC: newRPCClient,
		pollInterval: time.Millisecond, confirmWait: 50 * time.Millisecond,
	}
	return h
}

func (h *harness) run(args ...string) int {
	return h.app.run(context.Background(), args)
}

// fund gives wallet SOL and, when usdc > 0, a USDC account.
func (h *harness) fund(wallet solana.PublicKey, lamports, usdc uint64) {
	h.node.balances[wallet.String()] = lamports
	if usdc > 0 {
		h.node.tokens[associatedToken(wallet, solana.MustPublicKeyFromBase58(circleUSDCMint)).String()] = usdc
	}
}
