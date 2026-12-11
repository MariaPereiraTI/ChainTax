package solana

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	fundedAmount = "AQAAAAAAAAA=" // u64 1, little endian
	emptyAmount  = "AAAAAAAAAAA=" // u64 0
)

// fakeChain answers like the RPC for a few addresses. Like the real node,
// getSignaturesForAddress rejects a `before` that is not in the address's own
// history (measured in the #011 spike: -32602).
type fakeChain struct {
	t         *testing.T
	histories map[string][]SignatureInfo
	accounts  map[string][]fakeTokenAccount
	failTx    map[string]bool

	mu      sync.Mutex
	befores map[string][]string
	methods map[string]int
}

type fakeTokenAccount struct {
	address Address
	funded  bool
}

func newFakeChain(t *testing.T) *fakeChain {
	return &fakeChain{
		t:         t,
		histories: map[string][]SignatureInfo{},
		accounts:  map[string][]fakeTokenAccount{},
		failTx:    map[string]bool{},
		befores:   map[string][]string{},
		methods:   map[string]int{},
	}
}

func (c *fakeChain) reader(timeout time.Duration) *Reader {
	return newRawTestReader(c.t, c.serve, timeout, DefaultWorkers)
}

func (c *fakeChain) serve(w http.ResponseWriter, r *http.Request) {
	request := decodeRequest(c.t, r)
	c.mu.Lock()
	c.methods[request.Method]++
	c.mu.Unlock()

	switch request.Method {
	case "getTokenAccountsByOwner":
		c.serveTokenAccounts(w, request)
	case "getSignaturesForAddress":
		c.serveSignatures(w, request)
	case "getTransaction":
		signature := decodeParams[string](c.t, request, 0)
		if c.failTx[signature] {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		writeRawResult(c.t, w, txResult(c.slotOf(signature), "100"))
	default:
		c.t.Errorf("unexpected method %q", request.Method)
	}
}

func (c *fakeChain) serveTokenAccounts(w http.ResponseWriter, request recordedRequest) {
	owner := decodeParams[string](c.t, request, 0)
	program := decodeParams[tokenAccountsParams](c.t, request, 1)
	config := decodeParams[tokenAccountsConfig](c.t, request, 2)
	if config.Encoding != "base64" || config.DataSlice != (dataSlice{Offset: tokenAmountOffset, Length: tokenAmountLength}) {
		c.t.Errorf("token accounts config = %+v", config)
	}
	var entries []string
	if program.ProgramID == TokenProgramID {
		for _, account := range c.accounts[owner] {
			amount := emptyAmount
			if account.funded {
				amount = fundedAmount
			}
			entries = append(entries, fmt.Sprintf(`{"pubkey":%q,"account":{"data":[%q,"base64"],"lamports":2039280}}`, account.address.String(), amount))
		}
	} else if program.ProgramID != Token2022ProgramID {
		c.t.Errorf("program = %q", program.ProgramID)
	}
	writeRawResult(c.t, w, `{"context":{"slot":1},"value":[`+strings.Join(entries, ",")+`]}`)
}

func (c *fakeChain) serveSignatures(w http.ResponseWriter, request recordedRequest) {
	address := decodeParams[string](c.t, request, 0)
	params := decodeParams[signaturesParams](c.t, request, 1)
	history := c.histories[address]
	start := 0
	if params.Before != "" {
		c.mu.Lock()
		c.befores[address] = append(c.befores[address], params.Before)
		c.mu.Unlock()
		index := slices.IndexFunc(history, func(info SignatureInfo) bool { return info.Signature == params.Before })
		if index < 0 {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"Invalid param: before"}}`)
			return
		}
		start = index + 1
	}
	end := min(start+params.Limit, len(history))
	writeRawResult(c.t, w, signatureList(c.t, history[start:end]))
}

func (c *fakeChain) slotOf(signature string) uint64 {
	for _, history := range c.histories {
		for _, info := range history {
			if info.Signature == signature {
				return info.Slot
			}
		}
	}
	c.t.Errorf("unknown signature %q", signature)
	return 0
}

func (c *fakeChain) methodCalls(method string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.methods[method]
}

// history builds newest-first entries from "signature@slot" pairs.
func history(entries ...string) []SignatureInfo {
	infos := make([]SignatureInfo, 0, len(entries))
	for _, entry := range entries {
		var signature string
		var slot uint64
		separator := strings.LastIndexByte(entry, '@')
		signature = entry[:separator]
		if _, err := fmt.Sscan(entry[separator+1:], &slot); err != nil {
			panic(err)
		}
		infos = append(infos, SignatureInfo{Signature: signature, Slot: slot})
	}
	return infos
}

func syntheticAddress(seed byte) Address {
	var address Address
	address[0] = seed
	address[31] = seed
	return address
}

// readAll walks every page and returns the signatures in page order.
func readAll(t *testing.T, reader *Reader, owner Address, limit int) ([]string, int) {
	t.Helper()
	var signatures []string
	var cursor *Cursor
	for pages := 1; pages <= 50; pages++ {
		result, err := reader.Query(context.Background(), owner, QueryOptions{Limit: limit, Cursor: cursor})
		if err != nil {
			t.Fatalf("page %d: %v", pages, err)
		}
		for _, record := range result.Transactions {
			signatures = append(signatures, record.Signature)
		}
		if result.Coverage.Truncated != (result.Next != nil) {
			t.Fatalf("page %d: truncated=%v but next=%v", pages, result.Coverage.Truncated, result.Next)
		}
		if result.Next == nil {
			return signatures, pages
		}
		cursor = result.Next
	}
	t.Fatal("pagination did not end")
	return nil, 0
}

func TestListTokenAccountsOrdersFundedFirstAndStoresRaw(t *testing.T) {
	chain := newFakeChain(t)
	owner := testAddress(t)
	chain.accounts[owner.String()] = []fakeTokenAccount{
		{address: syntheticAddress(9), funded: false},
		{address: syntheticAddress(7), funded: true},
		{address: syntheticAddress(3), funded: false},
	}
	reader := chain.reader(5 * time.Second)

	accounts, err := reader.ListTokenAccounts(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	want := []TokenAccount{
		{Address: syntheticAddress(7), Funded: true},
		{Address: syntheticAddress(3)},
		{Address: syntheticAddress(9)},
	}
	if !slices.Equal(accounts, want) {
		t.Fatalf("accounts = %+v, want %+v", accounts, want)
	}
	if got := chain.methodCalls("getTokenAccountsByOwner"); got != 2 {
		t.Fatalf("token account calls = %d, want one per token program", got)
	}
	empty := `{"context":{"slot":1},"value":[]}`
	if _, err := reader.store.Get(context.Background(), SHA256Hex([]byte(empty))); err != nil {
		t.Fatalf("Token-2022 raw response not stored: %v", err)
	}
}

func TestListTokenAccountsRejectsMalformedData(t *testing.T) {
	cases := map[string]string{
		"not base64 pair": `{"pubkey":"11111111111111111111111111111111","account":{"data":["AAAAAAAAAAA=","base58"]}}`,
		"bad base64":      `{"pubkey":"11111111111111111111111111111111","account":{"data":["!!","base64"]}}`,
		"wrong length":    `{"pubkey":"11111111111111111111111111111111","account":{"data":["AAAA","base64"]}}`,
		"bad pubkey":      `{"pubkey":"nope","account":{"data":["AAAAAAAAAAA=","base64"]}}`,
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			reader := newRawTestReader(t, func(w http.ResponseWriter, r *http.Request) {
				writeRawResult(t, w, `{"context":{"slot":1},"value":[`+entry+`]}`)
			}, 5*time.Second, 1)
			if _, err := reader.ListTokenAccounts(context.Background(), testAddress(t)); !errors.Is(err, ErrDecode) {
				t.Fatalf("error = %v, want ErrDecode", err)
			}
		})
	}
}

func TestQueryReadsTokenAccountHistory(t *testing.T) {
	chain := newFakeChain(t)
	owner := testAddress(t)
	tokenAccount := syntheticAddress(5)
	chain.accounts[owner.String()] = []fakeTokenAccount{{address: tokenAccount, funded: true}}
	chain.histories[owner.String()] = history("swap@90", "shared@70", "send@40")
	// receipt reached the token account without naming the wallet.
	chain.histories[tokenAccount.String()] = history("receipt@80", "shared@70", "old@10")

	result, err := chain.reader(5*time.Second).Query(context.Background(), owner, QueryOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, record := range result.Transactions {
		got = append(got, record.Signature)
	}
	want := []string{"swap", "receipt", "shared", "send", "old"}
	if !slices.Equal(got, want) {
		t.Fatalf("signatures = %v, want %v", got, want)
	}
	if result.Next != nil || result.Coverage.Truncated {
		t.Fatalf("exhausted history returned a cursor: %+v", result.Next)
	}
	if result.Coverage.FetchedCount != len(want) {
		t.Fatalf("fetched = %d, want %d", result.Coverage.FetchedCount, len(want))
	}
}

func TestQueryPaginatesAcrossSourcesWithoutGapsOrRepeats(t *testing.T) {
	chain := newFakeChain(t)
	owner := testAddress(t)
	first, second := syntheticAddress(5), syntheticAddress(6)
	chain.accounts[owner.String()] = []fakeTokenAccount{{address: first, funded: true}, {address: second}}
	chain.histories[owner.String()] = history("o9@90", "both7@70", "o6@60", "same5a@50", "o2@20")
	chain.histories[first.String()] = history("a8@80", "both7@70", "same5b@50", "same5a@50", "a3@30", "a1@10")
	chain.histories[second.String()] = history("b7@70", "same5b@50", "b4@40")

	want := []string{"o9", "a8", "both7", "b7", "o6", "same5a", "same5b", "b4", "a3", "o2", "a1"}
	for _, limit := range []int{1, 2, 3, 4, 20} {
		t.Run(fmt.Sprintf("limit %d", limit), func(t *testing.T) {
			got, pages := readAll(t, chain.reader(5*time.Second), owner, limit)
			if !slices.Equal(got, want) {
				t.Fatalf("signatures = %v, want %v", got, want)
			}
			if wantPages := (len(want) + limit - 1) / limit; pages < wantPages {
				t.Fatalf("pages = %d, want at least %d", pages, wantPages)
			}
		})
	}
	if got := chain.methodCalls("getTokenAccountsByOwner"); got != 2*5 {
		t.Fatalf("token accounts listed %d times, want only on each first page", got)
	}
	chain.mu.Lock()
	defer chain.mu.Unlock()
	for address, befores := range chain.befores {
		for _, before := range befores {
			if !slices.ContainsFunc(chain.histories[address], func(info SignatureInfo) bool { return info.Signature == before }) {
				t.Fatalf("before %q sent to an address whose history lacks it", before)
			}
		}
	}
}

func TestQueryCapsTokenAccountsAndReportsSkipped(t *testing.T) {
	chain := newFakeChain(t)
	owner := testAddress(t)
	extra := 3
	for i := range MaxTokenAccountsPerQuery + extra {
		account := syntheticAddress(byte(i + 2))
		chain.accounts[owner.String()] = append(chain.accounts[owner.String()], fakeTokenAccount{address: account})
		chain.histories[account.String()] = history(fmt.Sprintf("t%d@%d", i, 100+i))
	}
	chain.histories[owner.String()] = history("own@1")

	reader := chain.reader(5 * time.Second)
	result, err := reader.Query(context.Background(), owner, QueryOptions{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if result.Coverage.SkippedTokenAccounts != extra {
		t.Fatalf("skipped = %d, want %d", result.Coverage.SkippedTokenAccounts, extra)
	}
	if got := chain.methodCalls("getSignaturesForAddress"); got != MaxCursorSources {
		t.Fatalf("signature lists = %d, want %d", got, MaxCursorSources)
	}
	if result.Next == nil || result.Next.SkippedTokenAccounts != extra {
		t.Fatalf("cursor lost the skipped count: %+v", result.Next)
	}
	next, err := reader.Query(context.Background(), owner, QueryOptions{Limit: 2, Cursor: result.Next})
	if err != nil {
		t.Fatal(err)
	}
	if next.Coverage.SkippedTokenAccounts != extra {
		t.Fatalf("second page skipped = %d, want %d", next.Coverage.SkippedTokenAccounts, extra)
	}
}

func TestQueryResumesAfterPartialPage(t *testing.T) {
	chain := newFakeChain(t)
	owner := testAddress(t)
	tokenAccount := syntheticAddress(5)
	chain.accounts[owner.String()] = []fakeTokenAccount{{address: tokenAccount}}
	chain.histories[owner.String()] = history("o5@50", "o3@30", "o1@10")
	chain.histories[tokenAccount.String()] = history("t4@40", "t2@20")
	chain.failTx["t4"] = true

	reader := newRawTestReader(t, chain.serve, 5*time.Second, 1)
	result, err := reader.Query(context.Background(), owner, QueryOptions{Limit: 5})
	if err != nil {
		t.Fatalf("partial page should not fail: %v", err)
	}
	if len(result.Transactions) != 1 || result.Transactions[0].Signature != "o5" || result.Next == nil {
		t.Fatalf("partial page = %+v, next %+v", result.Transactions, result.Next)
	}

	chain.failTx["t4"] = false
	var got []string
	for cursor := result.Next; cursor != nil; {
		page, err := reader.Query(context.Background(), owner, QueryOptions{Limit: 5, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range page.Transactions {
			got = append(got, record.Signature)
		}
		cursor = page.Next
	}
	if want := []string{"t4", "o3", "t2", "o1"}; !slices.Equal(got, want) {
		t.Fatalf("resumed signatures = %v, want %v", got, want)
	}
}

func TestQueryFailsWhenTokenAccountsCannotBeListed(t *testing.T) {
	reader := newRawTestReader(t, func(w http.ResponseWriter, r *http.Request) {
		writeRawResult(t, w, `{"value":"not a list"}`)
	}, 5*time.Second, 1)
	if _, err := reader.Query(context.Background(), testAddress(t), QueryOptions{Limit: 1}); !errors.Is(err, ErrDecode) {
		t.Fatalf("error = %v, want ErrDecode", err)
	}
}

func TestBoundaryKeepsAtMostMaxSignatures(t *testing.T) {
	previous := Cursor{BoundarySlot: 7, BoundarySignatures: make([]string, MaxBoundarySignatures)}
	for i := range previous.BoundarySignatures {
		previous.BoundarySignatures[i] = fmt.Sprintf("old%d", i)
	}
	steps := []mergeStep{{info: SignatureInfo{Signature: "new", Slot: 7}, emitted: true}}
	slot, signatures := boundaryAfter(steps, previous)
	if slot != 7 || len(signatures) != MaxBoundarySignatures || signatures[len(signatures)-1] != "new" {
		t.Fatalf("boundary = %d %v", slot, signatures)
	}
	if signatures[0] != "old1" {
		t.Fatalf("oldest kept = %q, want old1", signatures[0])
	}
}
