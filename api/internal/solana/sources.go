package solana

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

const (
	// TokenProgramID owns classic SPL token accounts.
	TokenProgramID = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"
	// Token2022ProgramID owns Token-2022 accounts.
	Token2022ProgramID = "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb"
	// MaxTokenAccountsPerQuery bounds how many token accounts one wallet query
	// reads besides the wallet itself. Each one costs a getSignaturesForAddress
	// call per page on a rate-limited RPC. Accounts above it are reported in
	// Coverage.SkippedTokenAccounts, never dropped silently.
	MaxTokenAccountsPerQuery = 16
	// MaxCursorSources is the wallet plus its token accounts.
	MaxCursorSources = MaxTokenAccountsPerQuery + 1
	// MaxBoundarySignatures bounds the signatures a cursor remembers for its
	// boundary slot. Only a slot holding more wallet transactions than this
	// could show one of them twice.
	MaxBoundarySignatures = 32

	// tokenAmountOffset and tokenAmountLength locate the u64 amount in the
	// SPL token account layout (mint, owner, amount), shared by Token-2022.
	tokenAmountOffset = 64
	tokenAmountLength = 8
)

// Cursor resumes a wallet query after a page. Sources are the addresses that
// still have unread history, each with the signature its next read starts
// before. The boundary fields drop entries an earlier page already returned:
// the same signature can sit in the history of the wallet and of a token
// account, and the RPC only accepts a `before` from the address's own history.
type Cursor struct {
	Sources              []CursorSource
	BoundarySlot         uint64
	BoundarySignatures   []string
	SkippedTokenAccounts int
}

// CursorSource is one address of a Cursor. An empty Before reads from the
// newest entry.
type CursorSource struct {
	Address Address
	Before  string
}

type tokenAccountsParams struct {
	ProgramID string `json:"programId"`
}

type tokenAccountsConfig struct {
	Encoding   string    `json:"encoding"`
	DataSlice  dataSlice `json:"dataSlice"`
	Commitment string    `json:"commitment"`
}

type dataSlice struct {
	Offset int `json:"offset"`
	Length int `json:"length"`
}

type tokenAccountsResult struct {
	Value []struct {
		Pubkey  string `json:"pubkey"`
		Account struct {
			Data []string `json:"data"`
		} `json:"account"`
	} `json:"value"`
}

// TokenAccount is one token account owned by a wallet.
type TokenAccount struct {
	Address Address
	Funded  bool
}

// ListTokenAccounts returns the open token accounts of owner under both token
// programs, funded ones first, then by address. Each raw response is stored by
// its SHA-256 before it is decoded. Closed accounts are not returned by the
// RPC, so their history stays out of reach.
func (r *Reader) ListTokenAccounts(ctx context.Context, owner Address) ([]TokenAccount, error) {
	var accounts []TokenAccount
	for _, programID := range []string{TokenProgramID, Token2022ProgramID} {
		found, err := r.listProgramTokenAccounts(ctx, owner, programID)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, found...)
	}
	slices.SortFunc(accounts, func(a, b TokenAccount) int {
		if a.Funded != b.Funded {
			if a.Funded {
				return -1
			}
			return 1
		}
		return bytes.Compare(a.Address[:], b.Address[:])
	})
	return accounts, nil
}

func (r *Reader) listProgramTokenAccounts(ctx context.Context, owner Address, programID string) ([]TokenAccount, error) {
	raw, err := r.client.call(ctx, "getTokenAccountsByOwner", []any{
		owner.String(),
		tokenAccountsParams{ProgramID: programID},
		tokenAccountsConfig{
			Encoding:   "base64",
			DataSlice:  dataSlice{Offset: tokenAmountOffset, Length: tokenAmountLength},
			Commitment: CommitmentConfirmed,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("list token accounts: %w", err)
	}
	if err := r.store.Put(ctx, SHA256Hex(raw), raw); err != nil {
		return nil, fmt.Errorf("store token accounts: %w", err)
	}

	var result tokenAccountsResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("list token accounts: %w: %v", ErrDecode, err)
	}
	accounts := make([]TokenAccount, 0, len(result.Value))
	for _, entry := range result.Value {
		address, err := ParseAddress(entry.Pubkey)
		if err != nil {
			return nil, fmt.Errorf("list token accounts: %w: %v", ErrDecode, err)
		}
		funded, err := decodeFunded(entry.Account.Data)
		if err != nil {
			return nil, fmt.Errorf("list token accounts: %w: %v", ErrDecode, err)
		}
		accounts = append(accounts, TokenAccount{Address: address, Funded: funded})
	}
	return accounts, nil
}

// decodeFunded reads the base64 amount slice and reports whether it is not
// zero. Only the zero test is needed, so the amount is never converted.
func decodeFunded(data []string) (bool, error) {
	if len(data) != 2 || data[1] != "base64" {
		return false, fmt.Errorf("account data is not a base64 pair")
	}
	amount, err := base64.StdEncoding.DecodeString(data[0])
	if err != nil {
		return false, fmt.Errorf("decode account data: %w", err)
	}
	if len(amount) != tokenAmountLength {
		return false, fmt.Errorf("amount slice has %d bytes, want %d", len(amount), tokenAmountLength)
	}
	return slices.ContainsFunc(amount, func(b byte) bool { return b != 0 }), nil
}

// firstPageCursor reads the wallet and up to MaxTokenAccountsPerQuery of its
// token accounts from their newest entry.
func (r *Reader) firstPageCursor(ctx context.Context, owner Address) (Cursor, error) {
	accounts, err := r.ListTokenAccounts(ctx, owner)
	if err != nil {
		return Cursor{}, err
	}
	skipped := max(len(accounts)-MaxTokenAccountsPerQuery, 0)
	accounts = accounts[:len(accounts)-skipped]

	sources := make([]CursorSource, 0, len(accounts)+1)
	sources = append(sources, CursorSource{Address: owner})
	for _, account := range accounts {
		sources = append(sources, CursorSource{Address: account.Address})
	}
	return Cursor{Sources: sources, SkippedTokenAccounts: skipped}, nil
}

// sourcePage is one address's slice of history for a page.
type sourcePage struct {
	source CursorSource
	infos  []SignatureInfo
	more   bool
}

// listSources reads limit+1 signatures of every source with the worker pool.
// Any failure fails the page: a missing source would hide transactions.
func (r *Reader) listSources(ctx context.Context, sources []CursorSource, limit int) ([]sourcePage, error) {
	pages := make([]sourcePage, len(sources))
	errs := make([]error, len(sources))
	jobs := make(chan int)
	var wait sync.WaitGroup
	for range min(r.workers, len(sources)) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range jobs {
				source := sources[index]
				infos, err := r.ListSignatures(ctx, source.Address, ListOptions{Limit: limit + 1, Before: source.Before})
				pages[index] = sourcePage{source: source, infos: infos, more: len(infos) > limit}
				errs[index] = err
			}
		}()
	}
	for index := range sources {
		jobs <- index
	}
	close(jobs)
	wait.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return pages, nil
}

// mergeStep is one signature taken from a source during the merge. Skipped
// steps are duplicates or entries an earlier page returned.
type mergeStep struct {
	source  int
	info    SignatureInfo
	emitted bool
}

// mergePages interleaves the sources newest slot first, keeping each source's
// RPC order and breaking slot ties by source order, until limit signatures are
// emitted. It stops early when a source that has more history ran out of
// fetched entries, because that history may be newer than the next pick.
func mergePages(pages []sourcePage, limit int, previous Cursor) []mergeStep {
	seen := make(map[string]struct{}, len(previous.BoundarySignatures))
	for _, signature := range previous.BoundarySignatures {
		seen[signature] = struct{}{}
	}
	hasBoundary := len(previous.BoundarySignatures) > 0 || previous.BoundarySlot > 0

	positions := make([]int, len(pages))
	var steps []mergeStep
	emitted := 0
	for emitted < limit {
		next := -1
		for i, page := range pages {
			if positions[i] == len(page.infos) {
				if page.more {
					return steps
				}
				continue
			}
			if next < 0 || page.infos[positions[i]].Slot > pages[next].infos[positions[next]].Slot {
				next = i
			}
		}
		if next < 0 {
			return steps
		}
		info := pages[next].infos[positions[next]]
		positions[next]++

		_, duplicate := seen[info.Signature]
		newer := hasBoundary && info.Slot > previous.BoundarySlot
		step := mergeStep{source: next, info: info, emitted: !duplicate && !newer}
		if step.emitted {
			seen[info.Signature] = struct{}{}
			emitted++
		}
		steps = append(steps, step)
	}
	return steps
}

// emittedInfos returns the signatures the page will fetch, in merge order.
func emittedInfos(steps []mergeStep) []SignatureInfo {
	var infos []SignatureInfo
	for _, step := range steps {
		if step.emitted {
			infos = append(infos, step.info)
		}
	}
	return infos
}

// nextCursor resumes after the first kept emitted steps. Steps after the last
// kept one were not consumed and are read again by the next page. It returns
// nil when every source is exhausted.
func nextCursor(pages []sourcePage, steps []mergeStep, kept int, previous Cursor) *Cursor {
	consumed := consumedSteps(steps, kept)

	befores := make([]string, len(pages))
	counts := make([]int, len(pages))
	for i, page := range pages {
		befores[i] = page.source.Before
	}
	for _, step := range consumed {
		befores[step.source] = step.info.Signature
		counts[step.source]++
	}

	next := Cursor{
		BoundarySlot:         previous.BoundarySlot,
		BoundarySignatures:   previous.BoundarySignatures,
		SkippedTokenAccounts: previous.SkippedTokenAccounts,
	}
	for i, page := range pages {
		if page.more || counts[i] < len(page.infos) {
			next.Sources = append(next.Sources, CursorSource{Address: page.source.Address, Before: befores[i]})
		}
	}
	if len(next.Sources) == 0 {
		return nil
	}
	next.BoundarySlot, next.BoundarySignatures = boundaryAfter(consumed, previous)
	return &next
}

// consumedSteps cuts steps after the kept-th emitted one. When every emitted
// step is kept, trailing skipped steps are consumed too.
func consumedSteps(steps []mergeStep, kept int) []mergeStep {
	emitted := 0
	for i, step := range steps {
		if !step.emitted {
			continue
		}
		if emitted == kept {
			return steps[:i]
		}
		emitted++
	}
	return steps
}

// boundaryAfter returns the slot of the last emitted step and the emitted
// signatures in that slot, carrying the previous ones when the slot is the
// same. With nothing emitted the previous boundary stands.
func boundaryAfter(consumed []mergeStep, previous Cursor) (uint64, []string) {
	last := -1
	for i := len(consumed) - 1; i >= 0; i-- {
		if consumed[i].emitted {
			last = i
			break
		}
	}
	if last < 0 {
		return previous.BoundarySlot, previous.BoundarySignatures
	}

	slot := consumed[last].info.Slot
	var signatures []string
	if slot == previous.BoundarySlot {
		signatures = slices.Clone(previous.BoundarySignatures)
	}
	for _, step := range consumed {
		if step.emitted && step.info.Slot == slot {
			signatures = append(signatures, step.info.Signature)
		}
	}
	if len(signatures) > MaxBoundarySignatures {
		signatures = signatures[len(signatures)-MaxBoundarySignatures:]
	}
	return slot, signatures
}
