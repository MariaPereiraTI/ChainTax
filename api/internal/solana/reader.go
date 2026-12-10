package solana

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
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

// QueryOptions narrows one wallet page. Before is the signature the page
// starts after, newest first; empty means the newest transaction.
type QueryOptions struct {
	Limit  int
	Before string
}

// Query lists at most opts.Limit signatures after opts.Before, fetches them
// with four workers and reports coverage. Decode failures are counted and do
// not abort the query.
func (r *Reader) Query(ctx context.Context, address Address, opts QueryOptions) (QueryResult, error) {
	limit := opts.Limit
	if limit <= 0 || limit > MaxTransactionsPerQuery {
		limit = MaxTransactionsPerQuery
	}

	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	infos, err := r.ListSignatures(ctx, address, ListOptions{Limit: limit + 1, Before: opts.Before})
	if err != nil {
		return QueryResult{}, err
	}
	truncated := len(infos) > limit
	if truncated {
		infos = infos[:limit]
	}
	infos = dedupeSignatures(infos)

	records, failed, err := r.fetchAll(ctx, infos)
	if err != nil {
		return QueryResult{}, err
	}
	sortRecords(records)

	return QueryResult{
		Address:      address,
		Transactions: records,
		Coverage:     buildCoverage(records, failed, truncated),
	}, nil
}

func (r *Reader) fetchAll(ctx context.Context, infos []SignatureInfo) ([]TransactionRecord, []bool, error) {
	records := make([]TransactionRecord, len(infos))
	failed := make([]bool, len(infos))
	if len(infos) == 0 {
		return records, failed, nil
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
		return nil, nil, err
	}
	if firstErr != nil {
		return nil, nil, firstErr
	}
	return records, failed, nil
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

func dedupeSignatures(infos []SignatureInfo) []SignatureInfo {
	seen := make(map[string]struct{}, len(infos))
	unique := infos[:0]
	for _, info := range infos {
		if _, ok := seen[info.Signature]; ok {
			continue
		}
		seen[info.Signature] = struct{}{}
		unique = append(unique, info)
	}
	return unique
}

func sortRecords(records []TransactionRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].Slot != records[j].Slot {
			return records[i].Slot > records[j].Slot
		}
		return records[i].Signature < records[j].Signature
	})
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
