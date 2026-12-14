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
	// Neither is one that only names the owner: no signature, no fee, no
	// balance moving. Incomplete data never hides a transaction.
	if ownerInKeys && !ownerSigns(tx.Transaction.Message.AccountKeys, ownerIndex) &&
		result.Fee == nil && len(tokenDeltas) == 0 && len(raw.sorted()) == 0 && !missingData && !nilOwner {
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

	if missingData || (nilOwner && len(tokenDeltas) == 0) {
		result.Kind = KindUnclassified
		events, err := buildEvents(result.Signature, []eventGroup{{flows: economic.sorted(), reason: ExcludedUnclassified}})
		if err != nil {
			return Transaction{}, false, err
		}
		result.Events = events
		return result, true, nil
	}

	rent := separateRent(economic, accountRent(tx, meta, ownerIndex, ownerKey))
	wrap := separateWrap(economic)
	flows := economic.sorted()
	kind, reason := classify(flows, result.Fee != nil)
	result.Kind = kind

	events, err := buildEvents(result.Signature, []eventGroup{
		{flows: flows, reason: reason},
		{flows: rent, reason: ExcludedAccountRent},
		{flows: wrap, reason: ExcludedSOLWrap},
	})
	if err != nil {
		return Transaction{}, false, err
	}
	result.Events = events
	return result, true, nil
}

// classify names the owner's economic flows, with rent and wraps already
// taken out. reason is empty when the flows count in the totals.
func classify(flows []Flow, feePaid bool) (kind, reason string) {
	outs, ins := splitDirections(flows)
	switch {
	case len(outs) == 0 && len(ins) == 0:
		if feePaid {
			return KindFee, ""
		}
		return KindUnclassified, ""
	case len(outs) == 1 && len(ins) == 0:
		return KindPayment, ""
	case len(outs) == 0 && len(ins) == 1:
		return KindReceipt, ""
	case len(outs) == 1 && len(ins) == 1 && outs[0].Asset.Key() != ins[0].Asset.Key():
		return KindSwap, ""
	case isLiquidityShape(outs, ins):
		return KindUnclassified, ExcludedLiquidity
	default:
		return KindUnclassified, ExcludedUnclassified
	}
}

// isLiquidityShape reports several assets one way and a single unknown token
// the other, as a pool deposit or withdrawal looks. A known asset (USDC,
// USDT, wrapped SOL) is never a pool token. It is a shape, not a proof, so
// those events stay out of the totals.
func isLiquidityShape(outs, ins []Flow) bool {
	single := func(flows []Flow) bool {
		return len(flows) == 1 && flows[0].Asset.Kind == KindToken && flows[0].Asset.Symbol == nil
	}
	return (len(outs) >= 2 && single(ins)) || (single(outs) && len(ins) >= 2)
}

// accountRent is the owner's net SOL locked in token accounts the
// transaction opened (negative) or refunded from accounts it closed
// (positive). For a wrapped SOL account only the part above its token
// balance is rent.
func accountRent(tx *solana.TransactionResult, meta *solana.Meta, ownerIndex int, owner string) *big.Int {
	net := new(big.Int)
	for index := range tx.Transaction.Message.AccountKeys {
		if index == ownerIndex || index >= len(meta.PreBalances) || index >= len(meta.PostBalances) {
			continue
		}
		pre, post := meta.PreBalances[index], meta.PostBalances[index]
		switch {
		case pre == 0 && post > 0:
			if balance, ok := ownerTokenBalance(meta.PostTokenBalances, index, owner); ok {
				net.Sub(net, lamportsAbove(post, balance))
			}
		case pre > 0 && post == 0:
			if balance, ok := ownerTokenBalance(meta.PreTokenBalances, index, owner); ok {
				net.Add(net, lamportsAbove(pre, balance))
			}
		}
	}
	return net
}

// ownerTokenBalance finds the owner's token balance at an account index.
func ownerTokenBalance(balances []solana.TokenBalance, index int, owner string) (solana.TokenBalance, bool) {
	for _, balance := range balances {
		if balance.AccountIndex == index && balance.Owner != nil && *balance.Owner == owner {
			return balance, true
		}
	}
	return solana.TokenBalance{}, false
}

// lamportsAbove is an account's lamports minus the wrapped SOL it holds.
func lamportsAbove(lamports uint64, balance solana.TokenBalance) *big.Int {
	rent := new(big.Int).SetUint64(lamports)
	if balance.Mint != WrappedSOLMint {
		return rent
	}
	wrapped, ok := new(big.Int).SetString(balance.UiTokenAmount.Amount, 10)
	if !ok || wrapped.Sign() < 0 || wrapped.Cmp(rent) > 0 {
		return new(big.Int)
	}
	return rent.Sub(rent, wrapped)
}

// separateRent moves rent out of the owner's SOL flow when that flow covers
// it, so a deposit is never read as a payment. Otherwise someone else paid
// or received it and nothing is moved.
func separateRent(economic *flowSet, rent *big.Int) []Flow {
	if rent.Sign() == 0 {
		return nil
	}
	native := economic.amount(NativeSymbol)
	if native.Sign() != rent.Sign() || native.CmpAbs(rent) < 0 {
		return nil
	}
	economic.add(nativeAsset(), new(big.Int).Neg(rent))
	return []Flow{{Asset: nativeAsset(), Amount: new(big.Int).Set(rent)}}
}

// separateWrap moves a SOL flow matched exactly by the opposite wrapped SOL
// flow out of the economic flows: wrapping is the same SOL changing form. A
// partial match is not separated, because splitting it would be a guess.
func separateWrap(economic *flowSet) []Flow {
	native := economic.amount(NativeSymbol)
	wrapped := economic.amount(WrappedSOLMint)
	if native.Sign() == 0 || native.Sign() == wrapped.Sign() || native.CmpAbs(wrapped) != 0 {
		return nil
	}
	wrappedAsset := economic.assets[WrappedSOLMint]
	economic.add(nativeAsset(), new(big.Int).Neg(native))
	economic.add(wrappedAsset, new(big.Int).Neg(wrapped))
	return []Flow{
		{Asset: nativeAsset(), Amount: native},
		{Asset: wrappedAsset, Amount: wrapped},
	}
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

// ownerSigns reports whether the account at index signed the transaction.
func ownerSigns(keys []solana.AccountKey, index int) bool {
	return index >= 0 && index < len(keys) && keys[index].Signer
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

// eventGroup is a set of flows that share one treatment. reason is empty
// for flows that count in the totals.
type eventGroup struct {
	flows  []Flow
	reason string
}

// buildEvents renders the groups in order, each in a stable order: out flows
// first, then by asset. The "{signature}:{index}" ids never depend on map
// iteration.
func buildEvents(signature string, groups []eventGroup) ([]Event, error) {
	events := []Event{}
	for _, group := range groups {
		ordered := append([]Flow(nil), group.flows...)
		sort.SliceStable(ordered, func(i, j int) bool {
			left, right := ordered[i], ordered[j]
			if directionRank(left) != directionRank(right) {
				return directionRank(left) < directionRank(right)
			}
			return left.Asset.Key() < right.Asset.Key()
		})
		for _, flow := range ordered {
			index := len(events)
			magnitude := new(big.Int).Abs(flow.Amount)
			amount, err := formatAmount(magnitude, flow.Asset.Decimals)
			if err != nil {
				return nil, fmt.Errorf("event %s:%d: %w", signature, index, err)
			}
			events = append(events, Event{
				ID:             fmt.Sprintf("%s:%d", signature, index),
				Direction:      directionOf(flow.Amount),
				Asset:          flow.Asset,
				Amount:         amount,
				InTotals:       group.reason == "",
				ExcludedReason: group.reason,
				flow:           Flow{Asset: flow.Asset, Amount: new(big.Int).Set(flow.Amount)},
			})
		}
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

// amount returns a copy of the net amount of one asset, zero when absent.
func (s *flowSet) amount(key string) *big.Int {
	if value, ok := s.amounts[key]; ok {
		return new(big.Int).Set(value)
	}
	return new(big.Int)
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
