package events

import (
	"bytes"
	"fmt"
	"math/big"
	"sort"
	"time"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/solana"
)

// Engine derives the v1 transaction shape. It holds no state and is safe for
// concurrent use.
type Engine struct{}

// NewEngine returns an engine.
func NewEngine() *Engine {
	return &Engine{}
}

// Derive classifies one fetched transaction for owner. included is false when
// the transaction does not touch the owner, so the caller keeps it out of the
// page. An error means the RPC data could not be rendered exactly.
func (e *Engine) Derive(record solana.TransactionRecord, owner solana.Address) (Transaction, bool, error) {
	tx := record.Transaction
	result := Transaction{
		Signature: record.Signature,
		Slot:      record.Slot,
		BlockTime: record.BlockTime,
		RawHash:   record.RawSHA256,
		Events:    []Event{},
	}
	if tx == nil {
		return result, false, nil
	}
	if result.BlockTime == nil && tx.BlockTime != nil {
		blockTime := time.Unix(*tx.BlockTime, 0).UTC()
		result.BlockTime = &blockTime
	}
	meta := tx.Meta
	if meta == nil {
		result.Kind = KindUnclassified
		return result, true, nil
	}

	ownerKey := owner.String()
	ownerIndex := indexOfAccount(tx.Transaction.Message.AccountKeys, ownerKey)
	ownerInKeys := ownerIndex >= 0
	ownerIsFeePayer := ownerIndex == 0

	if ownerIsFeePayer && meta.Fee > 0 {
		amount := new(big.Int).SetUint64(meta.Fee)
		literal, err := formatAmount(amount, NativeDecimals)
		if err != nil {
			return Transaction{}, false, err
		}
		result.Fee = &Fee{Amount: literal, amount: amount}
	}

	raw := newFlowSet()
	missingData := false
	if ownerInKeys {
		if ownerIndex >= len(meta.PreBalances) || ownerIndex >= len(meta.PostBalances) {
			missingData = true
		} else {
			raw.add(nativeAsset(), balanceDelta(meta.PreBalances[ownerIndex], meta.PostBalances[ownerIndex]))
		}
	}

	tokenDeltas, tokenMissing, nilOwner := tokenFlows(meta, ownerKey)
	if tokenMissing {
		// Partial token data would invent a one-sided flow.
		missingData = true
		tokenDeltas = nil
	}
	for mint, delta := range tokenDeltas {
		if delta.decimals < 0 || delta.decimals > decimal.MaxScale {
			missingData = true
			continue
		}
		raw.add(tokenAsset(mint, delta.decimals), delta.amount)
	}

	// A transaction that does not touch the owner is not part of its history.
	if !ownerInKeys && len(tokenDeltas) == 0 {
		return result, false, nil
	}

	result.Succeeded = !hasError(meta.Err)
	if !result.Succeeded {
		// A failed transaction moves nothing; only its fee is charged.
		result.Kind = KindFee
		return result, true, nil
	}

	// The fee is reported on its own, never as an event.
	economic := raw.clone()
	if result.Fee != nil {
		economic.add(nativeAsset(), result.Fee.amount)
	}
	flows := economic.sorted()

	if missingData || (nilOwner && len(tokenDeltas) == 0) {
		result.Kind = KindUnclassified
		events, err := buildEvents(result.Signature, flows, false)
		if err != nil {
			return Transaction{}, false, err
		}
		result.Events = events
		return result, true, nil
	}

	outs, ins := splitDirections(flows)
	switch {
	case containsNativeAndWrappedSOL(flows):
		// Wrapping or unwrapping SOL is not a trade: the same SOL changes
		// account. Counting it as a swap would put value in the totals.
		result.Kind = KindUnclassified
	case len(outs) == 0 && len(ins) == 0:
		if result.Fee != nil {
			result.Kind = KindFee
		} else {
			result.Kind = KindUnclassified
		}
	case len(outs) == 1 && len(ins) == 0:
		result.Kind = KindPayment
	case len(outs) == 0 && len(ins) == 1:
		result.Kind = KindReceipt
	case len(outs) == 1 && len(ins) == 1 && outs[0].Asset.Key() != ins[0].Asset.Key():
		result.Kind = KindSwap
	default:
		result.Kind = KindUnclassified
	}

	events, err := buildEvents(result.Signature, flows, result.Kind != KindUnclassified)
	if err != nil {
		return Transaction{}, false, err
	}
	result.Events = events
	return result, true, nil
}

type tokenDelta struct {
	amount   *big.Int
	decimals int
}

func tokenFlows(meta *solana.Meta, owner string) (map[string]tokenDelta, bool, bool) {
	deltas := make(map[string]tokenDelta)
	missing := false
	nilOwner := false

	apply := func(balances []solana.TokenBalance, sign int64) {
		for _, balance := range balances {
			if balance.Owner == nil {
				if balance.UiTokenAmount.Amount != "" && balance.UiTokenAmount.Amount != "0" {
					nilOwner = true
				}
				continue
			}
			if *balance.Owner != owner {
				continue
			}
			amount, ok := new(big.Int).SetString(balance.UiTokenAmount.Amount, 10)
			if !ok || amount.Sign() < 0 {
				missing = true
				continue
			}
			if sign < 0 {
				amount.Neg(amount)
			}
			delta, exists := deltas[balance.Mint]
			if !exists {
				delta.amount = new(big.Int)
				delta.decimals = balance.UiTokenAmount.Decimals
			} else if delta.decimals != balance.UiTokenAmount.Decimals {
				missing = true
			}
			delta.amount.Add(delta.amount, amount)
			deltas[balance.Mint] = delta
		}
	}

	apply(meta.PreTokenBalances, -1)
	apply(meta.PostTokenBalances, 1)
	return deltas, missing, nilOwner
}

func indexOfAccount(keys []solana.AccountKey, pubkey string) int {
	for i, key := range keys {
		if key.Pubkey == pubkey {
			return i
		}
	}
	return -1
}

func balanceDelta(pre, post uint64) *big.Int {
	return new(big.Int).Sub(new(big.Int).SetUint64(post), new(big.Int).SetUint64(pre))
}

func hasError(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func splitDirections(flows []Flow) (outs, ins []Flow) {
	for _, flow := range flows {
		if flow.Amount.Sign() < 0 {
			outs = append(outs, flow)
		} else {
			ins = append(ins, flow)
		}
	}
	return outs, ins
}

// containsNativeAndWrappedSOL reports a wrap or unwrap: native SOL and its
// wrapped token moving in the same transaction.
func containsNativeAndWrappedSOL(flows []Flow) bool {
	var native, wrapped bool
	for _, flow := range flows {
		switch flow.Asset.Key() {
		case NativeSymbol:
			native = true
		case WrappedSOLMint:
			wrapped = true
		}
	}
	return native && wrapped
}

// buildEvents renders flows in a stable order. Out flows come first, so the
// "{signature}:{index}" ids never depend on map iteration.
func buildEvents(signature string, flows []Flow, inTotals bool) ([]Event, error) {
	ordered := append([]Flow(nil), flows...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left, right := ordered[i], ordered[j]
		if directionRank(left) != directionRank(right) {
			return directionRank(left) < directionRank(right)
		}
		return left.Asset.Key() < right.Asset.Key()
	})

	events := make([]Event, 0, len(ordered))
	for index, flow := range ordered {
		magnitude := new(big.Int).Abs(flow.Amount)
		amount, err := formatAmount(magnitude, flow.Asset.Decimals)
		if err != nil {
			return nil, fmt.Errorf("event %s:%d: %w", signature, index, err)
		}
		events = append(events, Event{
			ID:        fmt.Sprintf("%s:%d", signature, index),
			Direction: directionOf(flow.Amount),
			Asset:     flow.Asset,
			Amount:    amount,
			InTotals:  inTotals,
			flow:      Flow{Asset: flow.Asset, Amount: new(big.Int).Set(flow.Amount)},
		})
	}
	return events, nil
}

func directionOf(amount *big.Int) string {
	if amount.Sign() < 0 {
		return DirectionOut
	}
	return DirectionIn
}

func directionRank(flow Flow) int {
	if flow.Amount.Sign() < 0 {
		return 0
	}
	return 1
}

func formatAmount(units *big.Int, decimals int) (string, error) {
	value, err := decimal.FromUnits(units, decimals)
	if err != nil {
		return "", fmt.Errorf("format amount: %w", err)
	}
	literal, err := value.StringFixed(decimals)
	if err != nil {
		return "", fmt.Errorf("format amount: %w", err)
	}
	return literal, nil
}

type flowSet struct {
	order   []string
	assets  map[string]Asset
	amounts map[string]*big.Int
}

func newFlowSet() *flowSet {
	return &flowSet{
		assets:  make(map[string]Asset),
		amounts: make(map[string]*big.Int),
	}
}

func (s *flowSet) add(asset Asset, amount *big.Int) {
	if amount == nil || amount.Sign() == 0 {
		return
	}
	key := asset.Key()
	value, ok := s.amounts[key]
	if !ok {
		value = new(big.Int)
		s.assets[key] = asset
		s.order = append(s.order, key)
	}
	value.Add(value, amount)
	s.amounts[key] = value
}

func (s *flowSet) clone() *flowSet {
	cloned := newFlowSet()
	for _, flow := range s.sorted() {
		cloned.add(flow.Asset, flow.Amount)
	}
	return cloned
}

func (s *flowSet) sorted() []Flow {
	keys := append([]string(nil), s.order...)
	sort.Strings(keys)
	flows := make([]Flow, 0, len(keys))
	for _, key := range keys {
		amount := s.amounts[key]
		if amount.Sign() == 0 {
			continue
		}
		flows = append(flows, Flow{Asset: s.assets[key], Amount: new(big.Int).Set(amount)})
	}
	return flows
}
