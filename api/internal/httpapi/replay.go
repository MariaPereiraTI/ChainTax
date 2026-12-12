package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"time"

	"chaintax/api/internal/events"
	"chaintax/api/internal/prices"
	"chaintax/api/internal/solana"
)

// RawReader reads a stored response body by the SHA-256 of its bytes.
type RawReader interface {
	Get(ctx context.Context, key string) ([]byte, error)
}

// Outcome is what a replay can say. The order matters: a larger value is a
// worse answer, and the outcome of a replay is the worst of its findings.
type Outcome int

// Outcomes, matching the exit codes 0, 2 and 1 of the replay command.
const (
	// OutcomeMatches means everything that could be rebuilt is identical.
	OutcomeMatches Outcome = iota
	// OutcomeUnverifiable means something needed to check was missing.
	OutcomeUnverifiable
	// OutcomeDiverges means the page says something the stored bodies do not.
	OutcomeDiverges
)

func (o Outcome) String() string {
	switch o {
	case OutcomeMatches:
		return "matches"
	case OutcomeUnverifiable:
		return "unverifiable"
	default:
		return "diverges"
	}
}

// Finding is one thing a replay found. It never carries a payload or a wallet
// address in full.
type Finding struct {
	Outcome Outcome
	Where   string
	Message string
}

// Replay is the result of rebuilding a saved page from the stored bodies.
type Replay struct {
	// network is the network of the page being replayed, which decides the
	// coins and the valuation its prices are rebuilt with.
	network      string
	Transactions int
	Events       int
	// PricesRebuilt counts price claims rebuilt from a stored candle and found
	// identical.
	PricesRebuilt int
	// NoPrice counts claims that say there is no price: they cite no body, so
	// there is nothing to rebuild.
	NoPrice int
	// PricesNotRebuilt counts claims the replay cannot rebuild yet.
	PricesNotRebuilt int
	Findings         []Finding
}

// Outcome is the worst outcome among the findings.
func (r Replay) Outcome() Outcome {
	worst := OutcomeMatches
	for _, finding := range r.Findings {
		worst = max(worst, finding.Outcome)
	}
	return worst
}

func (r *Replay) add(outcome Outcome, where, format string, args ...any) {
	r.Findings = append(r.Findings, Finding{Outcome: outcome, Where: where, Message: fmt.Sprintf(format, args...)})
}

// ReplayPage rebuilds one saved wallet events page from the raw bodies it
// cites, with no network, no clock and no key, and compares the two.
//
// What it rebuilds: every transaction (kind, events, fee, totals, slot, block
// time), every aggregated price claim from its stored candle, and the time span
// of the page. What it cannot rebuild, because it depends on how the fetch went
// and not on the data, is copied from the page: the cursor, the coverage
// counters and the order of the transactions. Claims without a price carry no
// body, so they are checked for shape only.
func ReplayPage(ctx context.Context, page []byte, raw RawReader, engine *events.Engine) Replay {
	var report Replay
	saved, err := decodeSavedPage(page)
	if err != nil {
		report.add(OutcomeUnverifiable, "page", "%v", err)
		return report
	}
	address, err := solana.ParseAddress(saved.Address)
	if err != nil {
		report.add(OutcomeUnverifiable, "page", "the wallet address is not a valid Solana public key")
		return report
	}

	// The page names its network. A name the API does not read is replaced by
	// the default, so that the comparison below reports it.
	report.network = solana.DefaultNetwork
	if known, err := solana.ParseNetwork(saved.Network); err == nil {
		report.network = known
	}
	rebuilt := saved
	rebuilt.Network = report.network
	rebuilt.Transactions = make([]transactionResponse, len(saved.Transactions))
	report.Transactions = len(saved.Transactions)
	for i, savedTx := range saved.Transactions {
		where := fmt.Sprintf("transaction %d (%s)", i+1, abbreviate(savedTx.Signature))
		rebuilt.Transactions[i] = report.rebuildTransaction(ctx, where, savedTx, address, raw, engine)
		if err := ctx.Err(); err != nil {
			report.add(OutcomeUnverifiable, "replay", "stopped before the end: %v", err)
			return report
		}
	}
	rebuilt.Page.From, rebuilt.Page.To = pageBounds(rebuilt.Transactions)

	for i := range saved.Transactions {
		if difference := firstDifference(saved.Transactions[i], rebuilt.Transactions[i]); difference != "" {
			report.add(OutcomeDiverges, fmt.Sprintf("transaction %d (%s)", i+1, abbreviate(saved.Transactions[i].Signature)),
				"%s", difference)
		}
	}
	saved.Transactions, rebuilt.Transactions = nil, nil
	if difference := firstDifference(saved, rebuilt); difference != "" {
		report.add(OutcomeDiverges, "page", "%s", difference)
	}
	return report
}

// decodeSavedPage reads a page exactly as the API writes it. An unknown field
// is refused, because a page from another version cannot be compared byte for
// byte.
func decodeSavedPage(page []byte) (walletResponse, error) {
	decoder := json.NewDecoder(bytes.NewReader(page))
	decoder.DisallowUnknownFields()
	var saved walletResponse
	if err := decoder.Decode(&saved); err != nil {
		return walletResponse{}, fmt.Errorf("the file is not a v1 wallet events page: %w", errors.Unwrap(err))
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return walletResponse{}, errors.New("the file has more than one JSON document")
	}
	return saved, nil
}

// rebuildTransaction returns the transaction as the stored body derives it.
// When the body cannot be used it returns the saved one, so the failure is
// reported once and does not cascade into differences.
func (r *Replay) rebuildTransaction(ctx context.Context, where string, saved transactionResponse,
	address solana.Address, raw RawReader, engine *events.Engine) transactionResponse {
	body, ok := r.load(ctx, raw, where, "raw_hash", saved.RawHash)
	if !ok {
		return saved
	}
	if bytes.Equal(bytes.TrimSpace(body), []byte("null")) {
		r.add(OutcomeDiverges, where, "the stored body says the transaction is unavailable, so the page cannot list it")
		return saved
	}
	var parsed solana.TransactionResult
	if err := json.Unmarshal(body, &parsed); err != nil {
		r.add(OutcomeDiverges, where, "the stored body is not a transaction")
		return saved
	}

	record := solana.TransactionRecord{Slot: parsed.Slot, RawSHA256: saved.RawHash, Transaction: &parsed}
	if parsed.BlockTime != nil {
		blockTime := time.Unix(*parsed.BlockTime, 0).UTC()
		record.BlockTime = &blockTime
	}
	item, included, err := renderTransaction(record, address, engine)
	if err != nil {
		r.add(OutcomeUnverifiable, where, "the stored body could not be rendered exactly")
		return saved
	}
	if !included {
		r.add(OutcomeDiverges, where, "the transaction does not touch the wallet")
		return saved
	}

	r.Events += len(item.Events)
	for j := range item.Events {
		if j >= len(saved.Events) {
			break
		}
		event := &item.Events[j]
		mint := event.Asset.Mint
		if event.Asset.Kind == events.KindNative {
			mint = nil
		}
		event.Price = r.rebuildPrice(ctx, raw, fmt.Sprintf("%s, event %d price", where, j+1),
			saved.Events[j].Price, item.BlockTime, event.Amount, mint, event.Asset.Kind != events.KindNative && mint == nil)
	}
	if item.Fee != nil && saved.Fee != nil {
		item.Fee.Price = r.rebuildPrice(ctx, raw, where+", fee price", saved.Fee.Price, item.BlockTime, item.Fee.Amount, nil, false)
	}
	return item
}

// rebuildPrice rebuilds one claim from the candle it cites. It returns the
// saved claim whenever it cannot rebuild, and says why.
func (r *Replay) rebuildPrice(ctx context.Context, raw RawReader, where string, saved priceClaim,
	at *time.Time, amount string, mint *string, tokenWithoutMint bool) priceClaim {
	switch saved.ProofLevel {
	case prices.ProofNone:
		return r.checkNoPrice(where, saved, at)
	case prices.ProofReference:
	default:
		r.add(OutcomeDiverges, where, "proof_level %q is not one of the contract's", saved.ProofLevel)
		return saved
	}

	if saved.Basis != nil || len(saved.Pools) > 0 {
		r.PricesNotRebuilt++
		r.add(OutcomeUnverifiable, where, "a price from liquidity pools is not rebuilt: its pools and their candles are not checked")
		return saved
	}
	if saved.Source == nil || saved.RawHash == nil || saved.QueriedAt == nil || at == nil || tokenWithoutMint {
		r.add(OutcomeDiverges, where, "the claim lacks the request, the hash or the time that a price from a candle always carries")
		return saved
	}
	if coin, known := prices.KnownCoin(r.network, mint); known && saved.Source.Endpoint != prices.CandleEndpoint(coin) {
		r.add(OutcomeDiverges, where, "the claim cites the candle of another coin than the asset")
		return saved
	}
	body, ok := r.load(ctx, raw, where, "raw_hash", *saved.RawHash)
	if !ok {
		return saved
	}
	quote, err := prices.Requote(body, saved.Source.Endpoint, saved.Source.Params, *at, *saved.QueriedAt)
	if err != nil {
		r.add(OutcomeDiverges, where, "the stored candle does not give this claim: %v", err)
		return saved
	}
	rebuilt, err := referenceClaim(quote, amount, prices.ValuationOf(r.network, mint))
	if err != nil {
		r.add(OutcomeUnverifiable, where, "the value could not be rendered exactly")
		return saved
	}
	r.PricesRebuilt++
	return rebuilt
}

// checkNoPrice checks a claim without a price: a reason from the contract and
// no other field. It cites no body, so nothing else can be checked.
func (r *Replay) checkNoPrice(where string, saved priceClaim, at *time.Time) priceClaim {
	r.NoPrice++
	if saved.Reason == nil {
		r.add(OutcomeDiverges, where, "a claim without a price must say why")
		return saved
	}
	switch reason := prices.Reason(*saved.Reason); reason {
	case prices.ReasonUnsupportedAsset, prices.ReasonCandleNotClosed, prices.ReasonNoData, prices.ReasonSourceUnavailable:
	case prices.ReasonMissingBlockTime:
		if at != nil {
			r.add(OutcomeDiverges, where, "the claim says the block time is missing, but the transaction has one")
		}
	default:
		r.add(OutcomeDiverges, where, "reason %q is not one of the contract's", *saved.Reason)
		return saved
	}
	if !reflect.DeepEqual(saved, unpriced(prices.Reason(*saved.Reason))) {
		r.add(OutcomeDiverges, where, "a claim without a price carries fields of a price")
	}
	return saved
}

// load reads a body and checks it against the hash that names it.
func (r *Replay) load(ctx context.Context, raw RawReader, where, field, hash string) ([]byte, bool) {
	if !isSHA256Hex(hash) {
		r.add(OutcomeDiverges, where, "%s is not a SHA-256 hash", field)
		return nil, false
	}
	body, err := raw.Get(ctx, hash)
	if errors.Is(err, solana.ErrNotFound) {
		r.add(OutcomeUnverifiable, where, "stored body missing: %s…", hash[:12])
		return nil, false
	}
	if err != nil {
		r.add(OutcomeUnverifiable, where, "the stored body %s… could not be read", hash[:12])
		return nil, false
	}
	if solana.SHA256Hex(body) != hash {
		r.add(OutcomeDiverges, where, "the stored body %s… does not match its hash", hash[:12])
		return nil, false
	}
	return body, true
}

func isSHA256Hex(value string) bool {
	if len(value) != 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// firstDifference returns where two values differ once written as JSON, or an
// empty string when they are the same bytes.
func firstDifference(saved, rebuilt any) string {
	left, right := mustMarshal(saved), mustMarshal(rebuilt)
	if bytes.Equal(left, right) {
		return ""
	}
	var a, b any
	if json.Unmarshal(left, &a) != nil || json.Unmarshal(right, &b) != nil {
		return "the page differs from what the stored bodies give"
	}
	if path, said, built := compareJSON("", a, b); path != "" {
		return fmt.Sprintf("%s: the page says %s, the stored bodies give %s", path, said, built)
	}
	return "the page differs from what the stored bodies give"
}

func mustMarshal(value any) []byte {
	out, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return out
}

// compareJSON walks two decoded documents in a fixed order and returns the
// first path where they differ, with both values.
func compareJSON(path string, saved, rebuilt any) (string, string, string) {
	switch left := saved.(type) {
	case map[string]any:
		right, ok := rebuilt.(map[string]any)
		if !ok {
			return nonEmpty(path), show(saved), show(rebuilt)
		}
		keys := make([]string, 0, len(left)+len(right))
		for key := range left {
			keys = append(keys, key)
		}
		for key := range right {
			if _, dup := left[key]; !dup {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			child := key
			if path != "" {
				child = path + "." + key
			}
			if p, s, b := compareJSON(child, left[key], right[key]); p != "" {
				return p, s, b
			}
		}
		return "", "", ""
	case []any:
		right, ok := rebuilt.([]any)
		if !ok {
			return nonEmpty(path), show(saved), show(rebuilt)
		}
		if len(left) != len(right) {
			return nonEmpty(path), fmt.Sprintf("%d items", len(left)), fmt.Sprintf("%d items", len(right))
		}
		for i := range left {
			if p, s, b := compareJSON(fmt.Sprintf("%s[%d]", path, i), left[i], right[i]); p != "" {
				return p, s, b
			}
		}
		return "", "", ""
	default:
		if reflect.DeepEqual(saved, rebuilt) {
			return "", "", ""
		}
		return nonEmpty(path), show(saved), show(rebuilt)
	}
}

func nonEmpty(path string) string {
	if path == "" {
		return "value"
	}
	return path
}

// show writes a value for a message, shortened so a finding stays one line.
func show(value any) string {
	text := string(mustMarshal(value))
	if len(text) > 60 {
		text = text[:57] + "..."
	}
	return strings.TrimSpace(text)
}
