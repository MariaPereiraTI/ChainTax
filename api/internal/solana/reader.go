package solana

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	// DefaultWorkers is the concurrent transaction fetch pool size.
	DefaultWorkers = 4
	// DefaultQueryTimeout must stay below the server WriteTimeout.
	DefaultQueryTimeout = 20 * time.Second
	// MaxTransactionsPerQuery is the v1 page cap. The public RPC rate-limits
	// calls and the host cuts a response at 30 seconds.
	MaxTransactionsPerQuery = 20
	// maxSupportedTransactionVersion accepts version 0 and version 1
	// transactions. With 0, version 1 transactions fail with -32015.
	maxSupportedTransactionVersion = 1
)

var (
	// ErrDecode reports an RPC result that does not match the expected shape.
	ErrDecode = errors.New("solana response decode failed")
)

// ReaderConfig configures a Reader.
type ReaderConfig struct {
	Client       *RPCClient
	Store        RawStore
	Workers      int
	QueryTimeout time.Duration
}

// Reader lists and fetches wallet transactions.
type Reader struct {
	client       *RPCClient
	store        RawStore
	workers      int
	queryTimeout time.Duration
}

// NewReader validates its dependencies and fills defaults.
func NewReader(cfg ReaderConfig) (*Reader, error) {
	if cfg.Client == nil {
		return nil, errors.New("solana reader: client is required")
	}
	if cfg.Store == nil {
		return nil, errors.New("solana reader: raw store is required")
	}
	workers := cfg.Workers
	if workers <= 0 {
		workers = DefaultWorkers
	}
	if workers > 32 {
		workers = 32
	}
	queryTimeout := cfg.QueryTimeout
	if queryTimeout <= 0 {
		queryTimeout = DefaultQueryTimeout
	}
	return &Reader{
		client:       cfg.Client,
		store:        cfg.Store,
		workers:      workers,
		queryTimeout: queryTimeout,
	}, nil
}

// ListOptions controls one getSignaturesForAddress page.
type ListOptions struct {
	Before string
	Limit  int
}

type signaturesParams struct {
	Limit      int    `json:"limit"`
	Before     string `json:"before,omitempty"`
	Commitment string `json:"commitment"`
}

// ListSignatures returns up to opts.Limit signatures, newest first.
func (r *Reader) ListSignatures(ctx context.Context, address Address, opts ListOptions) ([]SignatureInfo, error) {
	limit := opts.Limit
	if limit <= 0 || limit > MaxSignaturesPerPage {
		limit = MaxSignaturesPerPage
	}
	raw, err := r.client.call(ctx, "getSignaturesForAddress", []any{
		address.String(),
		signaturesParams{
			Limit:      limit,
			Before:     opts.Before,
			Commitment: CommitmentConfirmed,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("list signatures: %w", err)
	}

	var infos []SignatureInfo
	if err := json.Unmarshal(raw, &infos); err != nil {
		return nil, fmt.Errorf("list signatures: %w: %v", ErrDecode, err)
	}
	return infos, nil
}

type getTransactionParams struct {
	Encoding                       string `json:"encoding"`
	MaxSupportedTransactionVersion int    `json:"maxSupportedTransactionVersion"`
	Commitment                     string `json:"commitment"`
}

// FetchTransaction stores the exact result bytes, then decodes them.
// A JSON null marks the record unavailable and is not an error.
func (r *Reader) FetchTransaction(ctx context.Context, signature string) (TransactionRecord, error) {
	record := TransactionRecord{Signature: signature}
	if signature == "" {
		return record, fmt.Errorf("fetch transaction: %w: empty signature", ErrDecode)
	}

	raw, err := r.client.call(ctx, "getTransaction", []any{
		signature,
		getTransactionParams{
			Encoding:                       "jsonParsed",
			MaxSupportedTransactionVersion: maxSupportedTransactionVersion,
			Commitment:                     CommitmentConfirmed,
		},
	})
	if err != nil {
		return record, fmt.Errorf("fetch transaction %s: %w", signature, err)
	}

	record.RawSHA256 = SHA256Hex(raw)
	if err := r.store.Put(ctx, record.RawSHA256, raw); err != nil {
		return record, fmt.Errorf("store transaction %s: %w", signature, err)
	}

	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		record.Unavailable = true
		return record, nil
	}

	var parsed TransactionResult
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return record, fmt.Errorf("fetch transaction %s: %w: %v", signature, ErrDecode, err)
	}
	record.Slot = parsed.Slot
	if parsed.BlockTime != nil {
		blockTime := time.Unix(*parsed.BlockTime, 0).UTC()
		record.BlockTime = &blockTime
	}
	record.Transaction = &parsed
	return record, nil
}

// QueryOptions narrows one wallet page. A nil Cursor starts at the newest
// transaction.
type QueryOptions struct {
	Limit  int
	Cursor *Cursor
}

// Query reads one page of the wallet history. The history is the wallet's own
// signatures plus those of its token accounts, because a token receipt into an
// existing token account does not list the wallet address. The first page
// discovers the token accounts; later pages read the ones in the cursor.
//
// Sources are merged newest slot first, each keeping its RPC order, and a
// signature found in several sources is returned once. The page fetches the
// transactions with the worker pool and reports coverage. Decode failures are
// counted and do not abort the query.
//
// When the query budget runs out or the RPC fails after some transactions were
// fetched, Query returns that prefix with Coverage.Truncated set instead of
// failing the whole page, so the caller still answers with a usable cursor.
func (r *Reader) Query(ctx context.Context, address Address, opts QueryOptions) (QueryResult, error) {
	limit := opts.Limit
	if limit <= 0 || limit > MaxTransactionsPerQuery {
		limit = MaxTransactionsPerQuery
	}

	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	var current Cursor
	if opts.Cursor != nil {
		current = *opts.Cursor
	} else {
		first, err := r.firstPageCursor(ctx, address)
		if err != nil {
			return QueryResult{}, err
		}
		current = first
	}

	pages, err := r.listSources(ctx, current.Sources, limit)
	if err != nil {
		return QueryResult{}, err
	}
	steps := mergePages(pages, limit, current)
	infos := emittedInfos(steps)

	records, failed, done, err := r.fetchAll(ctx, infos)
	if err != nil {
		// A cancellation belongs to the caller: never turn it into a partial
		// page. Our own deadline and RPC failures keep what was fetched.
		if caller.Err() != nil {
			return QueryResult{}, err
		}
	}
	records, failed = keepPrefix(records, failed, done)
	if err != nil && len(records) == 0 {
		return QueryResult{}, err
	}

	next := nextCursor(pages, steps, len(records), current)
	coverage := buildCoverage(records, failed, next != nil)
	coverage.SkippedTokenAccounts = current.SkippedTokenAccounts
	return QueryResult{
		Address:      address,
		Transactions: records,
		Coverage:     coverage,
		Next:         next,
	}, nil
}

func (r *Reader) fetchAll(ctx context.Context, infos []SignatureInfo) ([]TransactionRecord, []bool, []bool, error) {
	records := make([]TransactionRecord, len(infos))
	failed := make([]bool, len(infos))
	done := make([]bool, len(infos))
	if len(infos) == 0 {
		return records, failed, done, nil
	}

	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan int)
	var wait sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	workers := min(r.workers, len(infos))
	for i := 0; i < workers; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := range jobs {
				record, err := r.FetchTransaction(workCtx, infos[index].Signature)
				record = withSignatureFallback(record, infos[index])
				if err != nil {
					if errors.Is(err, ErrDecode) {
						records[index] = record
						failed[index] = true
						done[index] = true
						continue
					}
					mu.Lock()
					if firstErr == nil {
						firstErr = err
						cancel()
					}
					mu.Unlock()
					return
				}
				records[index] = record
				done[index] = true
			}
		}()
	}

dispatch:
	for index := range infos {
		select {
		case jobs <- index:
		case <-workCtx.Done():
			break dispatch
		}
	}
	close(jobs)
	wait.Wait()

	if err := ctx.Err(); err != nil {
		return records, failed, done, err
	}
	if firstErr != nil {
		return records, failed, done, firstErr
	}
	return records, failed, done, nil
}

func withSignatureFallback(record TransactionRecord, info SignatureInfo) TransactionRecord {
	if record.Signature == "" {
		record.Signature = info.Signature
	}
	if record.Slot == 0 {
		record.Slot = info.Slot
	}
	if record.BlockTime == nil && info.BlockTime != nil {
		blockTime := time.Unix(*info.BlockTime, 0).UTC()
		record.BlockTime = &blockTime
	}
	return record
}

// keepPrefix drops everything after the first fetch that did not finish. A
// partial page can only use a contiguous prefix of the merge order, because the
// next page resumes after the last kept signature and a hole would be lost.
func keepPrefix(records []TransactionRecord, failed []bool, done []bool) ([]TransactionRecord, []bool) {
	length := 0
	for length < len(done) && done[length] {
		length++
	}
	return records[:length], failed[:length]
}

func buildCoverage(records []TransactionRecord, failed []bool, truncated bool) Coverage {
	coverage := Coverage{Truncated: truncated}
	for i, record := range records {
		switch {
		case failed[i]:
			coverage.FailedDecodeCount++
		case record.Unavailable:
			coverage.UnavailableCount++
		case record.Transaction == nil:
			coverage.FailedDecodeCount++
		default:
			coverage.FetchedCount++
			if record.BlockTime == nil {
				continue
			}
			blockTime := *record.BlockTime
			if coverage.OldestBlockTime == nil || blockTime.Before(*coverage.OldestBlockTime) {
				oldest := blockTime
				coverage.OldestBlockTime = &oldest
			}
			if coverage.NewestBlockTime == nil || blockTime.After(*coverage.NewestBlockTime) {
				newest := blockTime
				coverage.NewestBlockTime = &newest
			}
		}
	}
	return coverage
}
