package events

import (
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"chaintax/api/internal/decimal"
	"chaintax/api/internal/solana"
)

const fixtureOwner = "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU"

func ownerAddress(t *testing.T) solana.Address {
	t.Helper()
	owner, err := solana.ParseAddress(fixtureOwner)
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

func loadTransaction(t *testing.T, name string) *solana.TransactionResult {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var tx solana.TransactionResult
	if err := json.Unmarshal(data, &tx); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return &tx
}

func deriveFixture(t *testing.T, name string) (Transaction, bool) {
	t.Helper()
	tx := loadTransaction(t, name)
	record := solana.TransactionRecord{
		Signature:   "SIG",
		Slot:        tx.Slot,
		RawSHA256:   "hash",
		Transaction: tx,
	}
	if tx.BlockTime != nil {
		blockTime := time.Unix(*tx.BlockTime, 0).UTC()
		record.BlockTime = &blockTime
	}
	result, included, err := NewEngine().Derive(record, ownerAddress(t))
	if err != nil {
		t.Fatalf("derive %s: %v", name, err)
	}
	return result, included
}

func eventsOfDirection(t *testing.T, events []Event, direction string) []Event {
	t.Helper()
	var found []Event
	for _, event := range events {
		if event.Direction == direction {
			found = append(found, event)
		}
	}
	return found
}

func TestSwap(t *testing.T) {
	result, included := deriveFixture(t, "swap_usdc_to_sol_synthetic.json")
	if !included || result.Kind != KindSwap {
		t.Fatalf("kind = %q, included = %v", result.Kind, included)
	}
	if !result.Succeeded {
		t.Fatal("swap should be succeeded")
	}
	if result.BlockTime == nil || !result.BlockTime.Equal(time.Unix(1765300000, 0).UTC()) {
		t.Fatalf("block time = %v", result.BlockTime)
	}
	if len(result.Events) != 2 {
		t.Fatalf("events = %+v, want 2", result.Events)
	}

	outs := eventsOfDirection(t, result.Events, DirectionOut)
	if len(outs) != 1 || outs[0].Asset.Mint == nil || *outs[0].Asset.Mint != USDCMint {
		t.Fatalf("out = %+v", outs)
	}
	if outs[0].Amount != "10.000000" || !outs[0].InTotals {
		t.Fatalf("out = %+v", outs[0])
	}
	ins := eventsOfDirection(t, result.Events, DirectionIn)
	if len(ins) != 1 || ins[0].Asset.Kind != KindNative || ins[0].Amount != "0.500000000" {
		t.Fatalf("in = %+v", ins)
	}
	if result.Fee == nil || result.Fee.Amount != "0.000005000" {
		t.Fatalf("fee = %+v", result.Fee)
	}
}

func TestPayment(t *testing.T) {
	result, _ := deriveFixture(t, "payment_sol_synthetic.json")
	if result.Kind != KindPayment {
		t.Fatalf("kind = %q", result.Kind)
	}
	if len(result.Events) != 1 || result.Events[0].Direction != DirectionOut || result.Events[0].Amount != "0.100000000" {
		t.Fatalf("events = %+v", result.Events)
	}
}

func TestReceiptFromTokenWithoutOwnerInAccountKeys(t *testing.T) {
	result, _ := deriveFixture(t, "inflow_token_synthetic.json")
	if result.Kind != KindReceipt {
		t.Fatalf("kind = %q", result.Kind)
	}
	if len(result.Events) != 1 {
		t.Fatalf("events = %+v", result.Events)
	}
	event := result.Events[0]
	if event.Direction != DirectionIn || event.Asset.Mint == nil || *event.Asset.Mint != USDCMint {
		t.Fatalf("event = %+v", event)
	}
	if event.Asset.Symbol == nil || *event.Asset.Symbol != "USDC" || event.Amount != "10.000000" {
		t.Fatalf("event = %+v", event)
	}
	if result.Fee != nil {
		t.Fatalf("owner did not pay the fee: %+v", result.Fee)
	}
}

func TestFeeOnly(t *testing.T) {
	result, _ := deriveFixture(t, "fee_only_synthetic.json")
	if result.Kind != KindFee {
		t.Fatalf("kind = %q", result.Kind)
	}
	if len(result.Events) != 0 {
		t.Fatalf("events = %+v", result.Events)
	}
	if result.Fee == nil || result.Fee.Amount != "0.000005000" {
		t.Fatalf("fee = %+v", result.Fee)
	}
}

func TestFailedTransactionIsFee(t *testing.T) {
	result, _ := deriveFixture(t, "failed_swap_synthetic.json")
	if result.Succeeded {
		t.Fatal("failed transaction reported succeeded")
	}
	if result.Kind != KindFee || len(result.Events) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if result.Fee == nil || result.Fee.Amount != "0.000005000" {
		t.Fatalf("fee = %+v", result.Fee)
	}
}

func TestMultiAssetIsUnclassified(t *testing.T) {
	result, _ := deriveFixture(t, "multi_asset_synthetic.json")
	if result.Kind != KindUnclassified {
		t.Fatalf("kind = %q", result.Kind)
	}
	if len(result.Events) != 3 {
		t.Fatalf("events = %+v, want 3", result.Events)
	}
	for _, event := range result.Events {
		if event.InTotals || event.ExcludedReason != ExcludedUnclassified {
			t.Fatalf("unclassified event entered the totals: %+v", event)
		}
	}
}

func TestMissingDataIsUnclassified(t *testing.T) {
	result, _ := deriveFixture(t, "missing_data_synthetic.json")
	if result.Kind != KindUnclassified {
		t.Fatalf("kind = %q", result.Kind)
	}
	if len(result.Events) != 0 {
		t.Fatalf("events = %+v", result.Events)
	}
	if result.Fee == nil {
		t.Fatal("fee should still be reported")
	}
}

func TestDustIsCountedNotHidden(t *testing.T) {
	result, _ := deriveFixture(t, "dust_inflow_synthetic.json")
	if result.Kind != KindReceipt {
		t.Fatalf("kind = %q", result.Kind)
	}
	if len(result.Events) != 1 || result.Events[0].Amount != "1" || result.Events[0].Asset.Decimals != 0 {
		t.Fatalf("events = %+v", result.Events)
	}
	if !result.Events[0].InTotals {
		t.Fatal("a receipt must enter the totals")
	}
}

// eventSummary renders events as "direction amount symbol-or-mint reason" for
// compact comparisons.
func eventSummary(events []Event) []string {
	summary := make([]string, 0, len(events))
	for _, event := range events {
		name := event.Asset.Key()
		if event.Asset.Symbol != nil {
			name = *event.Asset.Symbol
		}
		line := event.Direction + " " + event.Amount + " " + name
		if event.ExcludedReason != "" {
			line += " (" + event.ExcludedReason + ")"
		}
		summary = append(summary, line)
	}
	return summary
}

const bonkMint = "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263"

func TestSpecialCases(t *testing.T) {
	cases := []struct {
		fixture string
		kind    string
		events  []string
	}{
		{
			// Without separating rent this was a swap of SOL for BONK.
			fixture: "receipt_opens_account_synthetic.json",
			kind:    KindReceipt,
			events:  []string{"in 1.00000 " + bonkMint, "out 0.002039280 SOL (account_rent)"},
		},
		{
			fixture: "receipt_rent_paid_by_sender_synthetic.json",
			kind:    KindReceipt,
			events:  []string{"in 1.00000 " + bonkMint},
		},
		{
			// Without separating rent the refund was a SOL receipt.
			fixture: "close_account_synthetic.json",
			kind:    KindFee,
			events:  []string{"in 0.002039280 SOL (account_rent)"},
		},
		{
			fixture: "unwrap_close_synthetic.json",
			kind:    KindFee,
			events: []string{
				"in 0.002039280 SOL (account_rent)",
				"out 0.500000000 wSOL (sol_wrap)",
				"in 0.500000000 SOL (sol_wrap)",
			},
		},
		{
			fixture: "wrap_sol_synthetic.json",
			kind:    KindFee,
			events:  []string{"out 1.000000000 SOL (sol_wrap)", "in 1.000000000 wSOL (sol_wrap)"},
		},
		{
			// Only the first and the last asset matter; the hop through the
			// owner's wSOL account nets to zero.
			fixture: "multi_hop_swap_synthetic.json",
			kind:    KindSwap,
			events:  []string{"out 10.000000 USDC", "in 50.00000 " + bonkMint, "out 0.002039280 SOL (account_rent)"},
		},
		{
			fixture: "liquidity_deposit_synthetic.json",
			kind:    KindUnclassified,
			events: []string{
				"out 150.000000 USDC (liquidity)",
				"out 1.000000000 SOL (liquidity)",
				"in 0.012345678 8HoQnePLqPj4M7PUDzfw8e3Ymdwgc7NLGnaTUapubyvu (liquidity)",
			},
		},
		{
			// A failed transaction moves nothing: only its fee is charged.
			fixture: "failed_swap_synthetic.json",
			kind:    KindFee,
			events:  []string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			result, included := deriveFixture(t, tc.fixture)
			if !included {
				t.Fatal("fixture should touch the owner")
			}
			if result.Kind != tc.kind {
				t.Fatalf("kind = %q, want %q", result.Kind, tc.kind)
			}
			if got := eventSummary(result.Events); !slices.Equal(got, tc.events) {
				t.Fatalf("events =\n%q\nwant\n%q", got, tc.events)
			}
		})
	}
}

func TestExcludedEventsCarryAReason(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		result, _ := deriveFixture(t, entry.Name())
		for _, event := range result.Events {
			if event.InTotals != (event.ExcludedReason == "") {
				t.Fatalf("%s: event %+v", entry.Name(), event)
			}
		}
	}
}

func TestRentIsNotTakenFromAnUnrelatedFlow(t *testing.T) {
	tx := loadTransaction(t, "close_account_synthetic.json")
	// The refund went elsewhere: the owner's SOL only paid the fee.
	tx.Meta.PostBalances[0] = tx.Meta.PreBalances[0] - tx.Meta.Fee
	result, _, err := NewEngine().Derive(solana.TransactionRecord{Signature: "SIG", Transaction: tx}, ownerAddress(t))
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind != KindFee || len(result.Events) != 0 {
		t.Fatalf("kind = %q, events = %q", result.Kind, eventSummary(result.Events))
	}
}

func TestUnrelatedTransactionIsSkipped(t *testing.T) {
	result, included := deriveFixture(t, "unrelated_synthetic.json")
	if included {
		t.Fatalf("unrelated transaction was included: %+v", result)
	}
}

func TestUnavailableTransactionIsSkipped(t *testing.T) {
	result, included, err := NewEngine().Derive(solana.TransactionRecord{Signature: "SIG"}, ownerAddress(t))
	if err != nil {
		t.Fatal(err)
	}
	if included {
		t.Fatalf("unavailable transaction was included: %+v", result)
	}
}

func TestMissingOwnerIsUnclassified(t *testing.T) {
	owner := ownerAddress(t)
	tx := &solana.TransactionResult{
		Slot: 1,
		Transaction: solana.Transaction{
			Message: solana.Message{
				AccountKeys: []solana.AccountKey{{Pubkey: owner.String(), Signer: true, Writable: true}},
			},
		},
		Meta: &solana.Meta{
			Err:          json.RawMessage("null"),
			PreBalances:  []uint64{100},
			PostBalances: []uint64{100},
			PreTokenBalances: []solana.TokenBalance{{
				Mint:          USDCMint,
				UiTokenAmount: solana.TokenAmount{Amount: "100", Decimals: 6},
			}},
		},
	}
	result, included, err := NewEngine().Derive(solana.TransactionRecord{Signature: "SIG", Transaction: tx}, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !included || result.Kind != KindUnclassified {
		t.Fatalf("result = %+v, included = %v", result, included)
	}
}

func TestNilMetaIsUnclassified(t *testing.T) {
	result, included, err := NewEngine().Derive(solana.TransactionRecord{
		Signature:   "SIG",
		Transaction: &solana.TransactionResult{Slot: 1},
	}, ownerAddress(t))
	if err != nil {
		t.Fatal(err)
	}
	if !included || result.Kind != KindUnclassified {
		t.Fatalf("result = %+v, included = %v", result, included)
	}
}

func TestEventIDsAreStable(t *testing.T) {
	engine := NewEngine()
	tx := loadTransaction(t, "swap_usdc_to_sol_synthetic.json")
	record := solana.TransactionRecord{Signature: "SIG", Transaction: tx}
	first, _, err := engine.Derive(record, ownerAddress(t))
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := engine.Derive(record, ownerAddress(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Events) != 2 {
		t.Fatalf("events = %+v", first.Events)
	}
	if first.Events[0].ID != "SIG:0" || first.Events[1].ID != "SIG:1" {
		t.Fatalf("ids = %q, %q", first.Events[0].ID, first.Events[1].ID)
	}
	for i := range first.Events {
		if first.Events[i].ID != second.Events[i].ID {
			t.Fatalf("event %d is not deterministic", i)
		}
	}
}

func TestEventJSONContract(t *testing.T) {
	result, _ := deriveFixture(t, "swap_usdc_to_sol_synthetic.json")
	encoded, err := json.Marshal(result.Events[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "direction", "asset", "amount", "in_totals"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("event JSON missing %q: %s", key, encoded)
		}
	}
	if _, ok := fields["flow"]; ok {
		t.Fatalf("event JSON leaked the internal flow: %s", encoded)
	}

	native, _ := deriveFixture(t, "payment_sol_synthetic.json")
	encoded, err = json.Marshal(native.Events[0].Asset)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(encoded) || string(encoded) == "" {
		t.Fatalf("asset JSON = %s", encoded)
	}
	var assetFields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &assetFields); err != nil {
		t.Fatal(err)
	}
	if got := string(assetFields["mint"]); got != "null" {
		t.Fatalf("native mint = %s, want null", got)
	}
}

// TestConservation checks, for every fixture, that the events plus the fee equal
// the owner's balance change in each asset.
func TestConservation(t *testing.T) {
	fixtures := []string{
		"swap_usdc_to_sol_synthetic.json",
		"payment_sol_synthetic.json",
		"inflow_token_synthetic.json",
		"fee_only_synthetic.json",
		"failed_swap_synthetic.json",
		"multi_asset_synthetic.json",
		"dust_inflow_synthetic.json",
		"wrap_sol_synthetic.json",
		"receipt_opens_account_synthetic.json",
		"receipt_rent_paid_by_sender_synthetic.json",
		"close_account_synthetic.json",
		"unwrap_close_synthetic.json",
		"multi_hop_swap_synthetic.json",
		"liquidity_deposit_synthetic.json",
	}
	// missing_data_synthetic.json is excluded on purpose: its invalid token
	// amount cannot be conserved, which is why it stays unclassified.
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			result, included := deriveFixture(t, name)
			if !included {
				t.Fatal("fixture should touch the owner")
			}
			want := rawDeltas(t, loadTransaction(t, name))
			got := eventDeltas(t, result)
			for key, value := range want {
				if value.Sign() == 0 {
					continue
				}
				if got[key] == nil || got[key].Cmp(value) != 0 {
					t.Fatalf("conservation for %s: events %v, balance change %v", key, got[key], value)
				}
			}
			for key, value := range got {
				if value.Sign() == 0 {
					continue
				}
				if want[key] == nil {
					t.Fatalf("event for %s without a balance change", key)
				}
			}
		})
	}
}

func rawDeltas(t *testing.T, tx *solana.TransactionResult) map[string]*big.Int {
	t.Helper()
	meta := tx.Meta
	deltas := make(map[string]*big.Int)
	add := func(key string, amount *big.Int) {
		if deltas[key] == nil {
			deltas[key] = new(big.Int)
		}
		deltas[key].Add(deltas[key], amount)
	}

	ownerKey := fixtureOwner
	for i, key := range tx.Transaction.Message.AccountKeys {
		if key.Pubkey != ownerKey || i >= len(meta.PreBalances) || i >= len(meta.PostBalances) {
			continue
		}
		add(NativeSymbol, new(big.Int).Sub(
			new(big.Int).SetUint64(meta.PostBalances[i]),
			new(big.Int).SetUint64(meta.PreBalances[i]),
		))
	}
	for _, balance := range meta.PreTokenBalances {
		if balance.Owner == nil || *balance.Owner != ownerKey {
			continue
		}
		amount, ok := new(big.Int).SetString(balance.UiTokenAmount.Amount, 10)
		if !ok {
			continue
		}
		add(balance.Mint, amount.Neg(amount))
	}
	for _, balance := range meta.PostTokenBalances {
		if balance.Owner == nil || *balance.Owner != ownerKey {
			continue
		}
		amount, ok := new(big.Int).SetString(balance.UiTokenAmount.Amount, 10)
		if !ok {
			continue
		}
		add(balance.Mint, amount)
	}
	return deltas
}

func eventDeltas(t *testing.T, result Transaction) map[string]*big.Int {
	t.Helper()
	deltas := make(map[string]*big.Int)
	add := func(key string, amount *big.Int) {
		if deltas[key] == nil {
			deltas[key] = new(big.Int)
		}
		deltas[key].Add(deltas[key], amount)
	}

	for _, event := range result.Events {
		value, err := decimal.Parse(event.Amount)
		if err != nil {
			t.Fatalf("event amount %q: %v", event.Amount, err)
		}
		units, err := value.ToUnits(event.Asset.Decimals)
		if err != nil {
			t.Fatalf("event amount %q: %v", event.Amount, err)
		}
		if event.Direction == DirectionOut {
			units.Neg(units)
		}
		add(event.Asset.Key(), units)
	}
	if result.Fee != nil {
		value, err := decimal.Parse(result.Fee.Amount)
		if err != nil {
			t.Fatalf("fee amount %q: %v", result.Fee.Amount, err)
		}
		units, err := value.ToUnits(NativeDecimals)
		if err != nil {
			t.Fatalf("fee amount %q: %v", result.Fee.Amount, err)
		}
		add(NativeSymbol, units.Neg(units))
	}
	return deltas
}

// A wallet that is only named in a transaction (not signing, not paying the
// fee, no balance changing) moved nothing, so the transaction is not part of
// its history. Read on mainnet, a popular address was named read-only by a
// stream of bot transactions and every one came back as an empty "unclassified"
// row.
func TestAWalletOnlyNamedAsReadOnlyIsNotInItsHistory(t *testing.T) {
	for _, name := range []string{"mentioned_read_only_synthetic.json", "failed_mentioned_read_only_synthetic.json"} {
		t.Run(name, func(t *testing.T) {
			result, included := deriveFixture(t, name)
			if included {
				t.Fatalf("a transaction that only names the wallet was included: %+v", result)
			}
		})
	}
}

// Signing is taking part, even when nothing moves: the wallet authorised it.
func TestACoSignerWithoutFlowsStaysInItsHistory(t *testing.T) {
	result, included := deriveFixture(t, "cosigner_without_flow_synthetic.json")
	if !included || result.Fee != nil {
		t.Fatalf("included = %v, fee = %+v", included, result.Fee)
	}
}

// Partial data never hides a transaction: it stays and says it is unclassified.
func TestMissingBalancesNeverHideAMentionedWallet(t *testing.T) {
	tx := loadTransaction(t, "mentioned_read_only_synthetic.json")
	tx.Meta.PostBalances = tx.Meta.PostBalances[:1]
	result, included, err := NewEngine().Derive(solana.TransactionRecord{Signature: "SIG", Transaction: tx}, ownerAddress(t))
	if err != nil {
		t.Fatal(err)
	}
	if !included || result.Kind != KindUnclassified {
		t.Fatalf("included = %v, kind = %q", included, result.Kind)
	}
}

// The rule above must never hide a wallet that was paid: receiving SOL or a
// token without signing is history, and a token balance with no known owner
// stays visible as unclassified.
func TestAWalletThatOnlyReceivesStaysInItsHistory(t *testing.T) {
	cases := []struct {
		name, fixture, kind string
		events              int
	}{
		{"SOL without signing", "sol_receipt_not_signing_synthetic.json", KindReceipt, 1},
		{"a token with the wallet read-only in the keys", "token_receipt_owner_read_only_synthetic.json", KindReceipt, 1},
		{"a token balance of unknown owner", "unknown_token_owner_mentioned_synthetic.json", KindUnclassified, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, included := deriveFixture(t, tc.fixture)
			if !included || result.Kind != tc.kind || len(result.Events) != tc.events {
				t.Fatalf("included = %v, kind = %q, events = %q", included, result.Kind, eventSummary(result.Events))
			}
		})
	}
}

// The wallet's own token account taking part, even with no net change, is
// still the wallet taking part.
func TestAWalletTokenAccountTouchedWithoutChangeStaysInItsHistory(t *testing.T) {
	result, included := deriveFixture(t, "token_account_touched_without_change_synthetic.json")
	if !included {
		t.Fatalf("the wallet's token account was in the transaction, but it was left out: %+v", result)
	}
}
