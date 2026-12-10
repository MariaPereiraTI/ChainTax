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

// Engine derives net-flow events. It is safe for concurrent use when the
// DustPolicy is.
type Engine struct {
	dust DustPolicy
}

// NewEngine returns an engine; a nil dust policy disables quarantine.
func NewEngine(dust DustPolicy) *Engine {
	return &Engine{dust: dust}
}

// Derive classifies one transaction for owner. It never returns an error:
// anything unsafe becomes an unclassified result with the original flows.
func (e *Engine) Derive(signature string, tx *solana.TransactionResult, owner solana.Address) Result {
	result := Result{Signature: signature}
	if tx == nil || tx.Meta == nil {
		result.Unclassified = []Unclassified{{Signature: signature, Reason: ReasonMissingData}}
		return result
	}
	if tx.BlockTime != nil {
		blockTime := time.Unix(*tx.BlockTime, 0).UTC()
		result.BlockTime = &blockTime
	}

	meta := tx.Meta
	ownerKey := owner.String()
	raw := newFlowSet()
	missingData := false
	nilOwner := false

	ownerIndex := indexOfAccount(tx.Transaction.Message.AccountKeys, ownerKey)
	ownerInKeys := ownerIndex >= 0
	ownerIsFeePayer := ownerIndex == 0

	if ownerInKeys {
		if ownerIndex >= len(meta.PreBalances) || ownerIndex >= len(meta.PostBalances) {
			missingData = true
		} else {
			raw.add(nativeAsset(), balanceDelta(meta.PreBalances[ownerIndex], meta.PostBalances[ownerIndex]))
		}
	}

	tokenDeltas, tokenMissing, tokenNilOwner := tokenFlows(meta, ownerKey)
	missingData = missingData || tokenMissing
	nilOwner = tokenNilOwner
	if tokenMissing {
		// Partial token data would invent a one-sided flow.
		tokenDeltas = nil
	}
	for mint, delta := range tokenDeltas {
		if delta.decimals < 0 || delta.decimals > decimal.MaxScale {
			missingData = true
			continue
		}
		raw.add(tokenAsset(mint, delta.decimals), delta.amount)
	}
	result.TotalFlows = raw.sorted()

	// A transaction that does not touch the owner at all is not an error.
	if !ownerInKeys && len(tokenDeltas) == 0 {
		return result
	}
	if hasError(meta.Err) {
		result.Unclassified = []Unclassified{{
			Signature: signature,
			Reason:    ReasonFailedTransaction,
			Flows:     raw.sorted(),
		}}
		return result
	}
	if missingData {
		result.Unclassified = []Unclassified{{
			Signature: signature,
			Reason:    ReasonMissingData,
			Flows:     raw.sorted(),
		}}
		return result
	}
	if nilOwner && len(tokenDeltas) == 0 {
		result.Unclassified = []Unclassified{{
			Signature: signature,
			Reason:    ReasonMissingOwner,
			Flows:     raw.sorted(),
		}}
		return result
	}

	fee := new(big.Int)
	if ownerIsFeePayer && meta.Fee > 0 {
		fee.SetUint64(meta.Fee)
	}

	// Add the fee back so classification sees the economic flow only.
	flow := raw.clone()
	if fee.Sign() > 0 {
		flow.add(nativeAsset(), fee)
	}
	nonDust, dust := splitDust(e.dust, flow.sorted())
	outs, ins := splitDirections(nonDust)

	var pending []pendingEvent
	switch {
	case len(outs) == 1 && len(ins) == 0:
		pending = append(pending, pendingEvent{event: newEvent(signature, result.BlockTime, TypePaymentOut, outs[0])})
	case len(outs) == 0 && len(ins) == 1:
		pending = append(pending, pendingEvent{event: newEvent(signature, result.BlockTime, TypeInflow, ins[0])})
	case len(outs) == 1 && len(ins) == 1:
		pending = append(pending,
			pendingEvent{event: newEvent(signature, result.BlockTime, TypeSwapOut, outs[0])},
			pendingEvent{event: newEvent(signature, result.BlockTime, TypeSwapIn, ins[0])},
		)
	case len(outs) == 0 && len(ins) == 0:
		// Only dust and/or fee remain.
	default:
		result.Unclassified = []Unclassified{{
			Signature: signature,
			Reason:    ReasonMultiAssetPattern,
			Flows:     raw.sorted(),
		}}
		return result
	}

	for _, flow := range dust {
		pending = append(pending, pendingEvent{
			event:      newEvent(signature, result.BlockTime, quarantineType(flow), flow),
			quarantine: true,
		})
	}
	if fee.Sign() > 0 {
		feeFlow := Flow{Asset: nativeAsset(), Amount: new(big.Int).Neg(fee)}
		pending = append(pending, pendingEvent{event: newEvent(signature, result.BlockTime, TypeFee, feeFlow)})
	}

	assignEventIDs(signature, pending)
	for _, item := range pending {
		if item.quarantine {
			result.Quarantined = append(result.Quarantined, item.event)
		} else {
			result.Events = append(result.Events, item.event)
		}
	}
	return result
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

func splitDust(policy DustPolicy, flows []Flow) (nonDust, dust []Flow) {
	for _, flow := range flows {
		if policy != nil && policy.IsDust(flow.Asset, flow.Amount) {
			dust = append(dust, flow)
			continue
		}
		nonDust = append(nonDust, flow)
	}
	return nonDust, dust
}

func quarantineType(flow Flow) string {
	if flow.Amount.Sign() < 0 {
		return TypePaymentOut
	}
	return TypeInflow
}

func newEvent(signature string, blockTime *time.Time, eventType string, flow Flow) Event {
	magnitude := new(big.Int).Abs(flow.Amount)
	amount := ""
	if value, err := decimal.FromUnits(magnitude, flow.Asset.Decimals); err == nil {
		amount = value.String()
	}
	return Event{
		Signature: signature,
		BlockTime: blockTime,
		Type:      eventType,
		Asset:     flow.Asset,
		Amount:    amount,
		Flow:      Flow{Asset: flow.Asset, Amount: new(big.Int).Set(flow.Amount)},
	}
}

type pendingEvent struct {
	event      Event
	quarantine bool
}

func assignEventIDs(signature string, pending []pendingEvent) {
	sort.SliceStable(pending, func(i, j int) bool {
		left, right := pending[i], pending[j]
		if left.event.Asset.Key() != right.event.Asset.Key() {
			return left.event.Asset.Key() < right.event.Asset.Key()
		}
		if directionRank(left.event) != directionRank(right.event) {
			return directionRank(left.event) < directionRank(right.event)
		}
		if typeRank(left.event.Type) != typeRank(right.event.Type) {
			return typeRank(left.event.Type) < typeRank(right.event.Type)
		}
		if left.quarantine != right.quarantine {
			return !left.quarantine
		}
		return left.event.Flow.Amount.Cmp(right.event.Flow.Amount) < 0
	})
	for i := range pending {
		pending[i].event.ID = eventID(signature, pending[i].event.Asset, directionOf(pending[i].event.Flow.Amount), i)
	}
}

func eventID(signature string, asset Asset, direction string, index int) string {
	payload := fmt.Sprintf("%s|%s|%s|%d", signature, asset.Key(), direction, index)
	return solana.SHA256Hex([]byte(payload))
}

func directionOf(amount *big.Int) string {
	if amount.Sign() < 0 {
		return "out"
	}
	return "in"
}

func directionRank(event Event) int {
	if event.Flow.Amount.Sign() < 0 {
		return 0
	}
	return 1
}

func typeRank(eventType string) int {
	switch eventType {
	case TypeFee:
		return 0
	case TypePaymentOut:
		return 1
	case TypeSwapOut:
		return 2
	case TypeInflow:
		return 3
	case TypeSwapIn:
		return 4
	default:
		return 5
	}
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
