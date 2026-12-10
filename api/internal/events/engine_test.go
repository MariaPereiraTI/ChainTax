package events

import (
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func amountByKey(t *testing.T, flows []Flow, key string) *big.Int {
	t.Helper()
	for _, flow := range flows {
		if flow.Asset.Key() == key {
			return flow.Amount
		}
	}
	return nil
}

func eventOfType(t *testing.T, result Result, eventType string) Event {
	t.Helper()
	for _, event := range result.Events {
		if event.Type == eventType {
			return event
		}
	}
	t.Fatalf("event %q not found in %+v", eventType, result.Events)
	return Event{}
}

func assertConservation(t *testing.T, result Result) {
	t.Helper()
	sums := make(map[string]*big.Int)
	add := func(flow Flow) {
		key := flow.Asset.Key()
		if sums[key] == nil {
			sums[key] = new(big.Int)
		}
		sums[key].Add(sums[key], flow.Amount)
	}
	for _, event := range result.Events {
		add(event.Flow)
	}
	for _, event := range result.Quarantined {
		add(event.Flow)
	}
	for _, unclassified := range result.Unclassified {
		for _, flow := range unclassified.Flows {
			add(flow)
		}
	}
	totals := make(map[string]*big.Int)
	for _, flow := range result.TotalFlows {
		totals[flow.Asset.Key()] = flow.Amount
	}
	if len(sums) != len(totals) {
		t.Fatalf("conservation keys = %v, total keys = %v", sums, totals)
	}
	for key, total := range totals {
		sum, ok := sums[key]
		if !ok || sum.Cmp(total) != 0 {
			t.Fatalf("conservation for %s: sum %v, total %v", key, sum, total)
		}
	}
}

func TestSwapUSDCToSOL(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "swap_usdc_to_sol_synthetic.json"), ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 3 {
		t.Fatalf("events = %d, want 3", len(result.Events))
	}

	out := eventOfType(t, result, TypeSwapOut)
	if out.Asset.Mint != USDCMint || out.Asset.Symbol != "USDC" || out.Amount != "10.000000" {
		t.Fatalf("swap_out = %+v", out)
	}
	in := eventOfType(t, result, TypeSwapIn)
	if in.Asset.Kind != KindNative || in.Asset.Symbol != NativeSymbol || in.Amount != "0.500000000" {
		t.Fatalf("swap_in = %+v", in)
	}
	fee := eventOfType(t, result, TypeFee)
	if fee.Asset.Kind != KindNative || fee.Amount != "0.000005000" {
		t.Fatalf("fee = %+v", fee)
	}
	if result.BlockTime == nil || !result.BlockTime.Equal(time.Unix(1765300000, 0).UTC()) {
		t.Fatalf("block time = %v", result.BlockTime)
	}

	if got := amountByKey(t, result.TotalFlows, NativeSymbol); got == nil || got.Cmp(big.NewInt(499995000)) != 0 {
		t.Fatalf("SOL total = %v, want 499995000", got)
	}
	if got := amountByKey(t, result.TotalFlows, USDCMint); got == nil || got.Cmp(big.NewInt(-10000000)) != 0 {
		t.Fatalf("USDC total = %v, want -10000000", got)
	}
}

func TestPaymentOut(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "payment_sol_synthetic.json"), ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 2 {
		t.Fatalf("events = %d, want 2", len(result.Events))
	}
	payment := eventOfType(t, result, TypePaymentOut)
	if payment.Amount != "0.100000000" {
		t.Fatalf("payment = %+v", payment)
	}
	fee := eventOfType(t, result, TypeFee)
	if fee.Amount != "0.000005000" {
		t.Fatalf("fee = %+v", fee)
	}
}

func TestInflowTokenWithoutOwnerInAccountKeys(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "inflow_token_synthetic.json"), ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 1 {
		t.Fatalf("events = %d, want 1", len(result.Events))
	}
	event := result.Events[0]
	if event.Type != TypeInflow || event.Asset.Mint != USDCMint || event.Amount != "10.000000" {
		t.Fatalf("inflow = %+v", event)
	}
	if got := amountByKey(t, result.TotalFlows, USDCMint); got == nil || got.Cmp(big.NewInt(10000000)) != 0 {
		t.Fatalf("total = %v", got)
	}
}

func TestFeeOnly(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "fee_only_synthetic.json"), ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 1 || result.Events[0].Type != TypeFee {
		t.Fatalf("events = %+v", result.Events)
	}
	if result.Events[0].Amount != "0.000005000" {
		t.Fatalf("fee = %s", result.Events[0].Amount)
	}
}

func TestFailedTransactionIsUnclassified(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "failed_swap_synthetic.json"), ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 0 || len(result.Quarantined) != 0 {
		t.Fatalf("failed tx produced events: %+v", result)
	}
	if len(result.Unclassified) != 1 || result.Unclassified[0].Reason != ReasonFailedTransaction {
		t.Fatalf("unclassified = %+v", result.Unclassified)
	}
}

func TestMultiAssetPattern(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "multi_asset_synthetic.json"), ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 0 {
		t.Fatalf("multi asset produced events: %+v", result.Events)
	}
	if len(result.Unclassified) != 1 || result.Unclassified[0].Reason != ReasonMultiAssetPattern {
		t.Fatalf("unclassified = %+v", result.Unclassified)
	}
	if len(result.TotalFlows) != 3 {
		t.Fatalf("flows = %d, want 3", len(result.TotalFlows))
	}
}

func TestDustQuarantine(t *testing.T) {
	tx := loadTransaction(t, "dust_inflow_synthetic.json")
	policy := ThresholdPolicy{Default: big.NewInt(10)}
	result := NewEngine(policy).Derive("SIG", tx, ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 0 {
		t.Fatalf("dust produced events: %+v", result.Events)
	}
	if len(result.Quarantined) != 1 {
		t.Fatalf("quarantined = %d, want 1", len(result.Quarantined))
	}
	if result.Quarantined[0].Type != TypeInflow || result.Quarantined[0].Amount != "1" {
		t.Fatalf("quarantined = %+v", result.Quarantined[0])
	}

	withoutPolicy := NewEngine(nil).Derive("SIG", tx, ownerAddress(t))
	if len(withoutPolicy.Quarantined) != 0 || len(withoutPolicy.Events) != 1 {
		t.Fatalf("without policy = %+v", withoutPolicy)
	}
}

func TestMissingDataIsUnclassified(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "missing_data_synthetic.json"), ownerAddress(t))
	assertConservation(t, result)
	if len(result.Events) != 0 {
		t.Fatalf("missing data produced events: %+v", result.Events)
	}
	if len(result.Unclassified) != 1 || result.Unclassified[0].Reason != ReasonMissingData {
		t.Fatalf("unclassified = %+v", result.Unclassified)
	}
	if len(result.TotalFlows) != 1 || result.TotalFlows[0].Asset.Key() != NativeSymbol {
		t.Fatalf("flows = %+v", result.TotalFlows)
	}
}

func TestUnrelatedTransactionIsEmpty(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "unrelated_synthetic.json"), ownerAddress(t))
	if len(result.Events) != 0 || len(result.Unclassified) != 0 || len(result.Quarantined) != 0 || len(result.TotalFlows) != 0 {
		t.Fatalf("unrelated tx result = %+v", result)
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
	result := NewEngine(nil).Derive("SIG", tx, owner)
	if len(result.Unclassified) != 1 || result.Unclassified[0].Reason != ReasonMissingOwner {
		t.Fatalf("unclassified = %+v", result.Unclassified)
	}
	assertConservation(t, result)
}

func TestNilMetaIsUnclassified(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", &solana.TransactionResult{Slot: 1}, ownerAddress(t))
	if len(result.Unclassified) != 1 || result.Unclassified[0].Reason != ReasonMissingData {
		t.Fatalf("unclassified = %+v", result.Unclassified)
	}
}

func TestEventIDsAreUniqueAndDeterministic(t *testing.T) {
	engine := NewEngine(nil)
	tx := loadTransaction(t, "swap_usdc_to_sol_synthetic.json")
	first := engine.Derive("SIG", tx, ownerAddress(t))
	second := engine.Derive("SIG", tx, ownerAddress(t))

	seen := make(map[string]bool)
	for _, events := range [][]Event{first.Events, first.Quarantined} {
		for _, event := range events {
			if len(event.ID) != 64 {
				t.Fatalf("id %q is not 64 hex chars", event.ID)
			}
			if strings.Trim(event.ID, "0123456789abcdef") != "" {
				t.Fatalf("id %q is not lowercase hex", event.ID)
			}
			if seen[event.ID] {
				t.Fatalf("duplicate id %q", event.ID)
			}
			seen[event.ID] = true
		}
	}

	want := solana.SHA256Hex([]byte("SIG|" + USDCMint + "|out|0"))
	if got := eventOfType(t, first, TypeSwapOut).ID; got != want {
		t.Fatalf("swap_out id = %s, want %s", got, want)
	}
	for i, event := range first.Events {
		if event.ID != second.Events[i].ID {
			t.Fatalf("event %d not deterministic", i)
		}
	}
}

func TestEventJSONContract(t *testing.T) {
	result := NewEngine(nil).Derive("SIG", loadTransaction(t, "swap_usdc_to_sol_synthetic.json"), ownerAddress(t))
	encoded, err := json.Marshal(result.Events[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "signature", "block_time", "type", "asset", "amount"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("event JSON missing %q: %s", key, encoded)
		}
	}
	if _, ok := fields["Flow"]; ok {
		t.Fatalf("event JSON leaked internal flow: %s", encoded)
	}

	unclassified := NewEngine(nil).Derive("SIG", loadTransaction(t, "failed_swap_synthetic.json"), ownerAddress(t))
	encoded, err = json.Marshal(unclassified.Unclassified[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["flows"]; ok {
		t.Fatalf("unclassified JSON leaked internal flows: %s", encoded)
	}
	if string(fields["reason"]) != `"failed_transaction"` {
		t.Fatalf("reason = %s", fields["reason"])
	}
}

func TestThresholdPolicy(t *testing.T) {
	policy := ThresholdPolicy{
		PerAsset: map[string]*big.Int{NativeSymbol: big.NewInt(1000)},
		Default:  big.NewInt(10),
	}
	if !policy.IsDust(Asset{Kind: KindNative}, big.NewInt(1000)) {
		t.Fatal("native at limit should be dust")
	}
	if policy.IsDust(Asset{Kind: KindNative}, big.NewInt(1001)) {
		t.Fatal("native above limit should not be dust")
	}
	if !policy.IsDust(Asset{Kind: KindToken, Mint: "unknown"}, big.NewInt(10)) {
		t.Fatal("unknown at default should be dust")
	}
	if policy.IsDust(Asset{Kind: KindToken, Mint: "unknown"}, big.NewInt(11)) {
		t.Fatal("unknown above default should not be dust")
	}
	if (ThresholdPolicy{}).IsDust(Asset{Kind: KindToken, Mint: "unknown"}, big.NewInt(1)) {
		t.Fatal("nil default should disable dust")
	}
	if policy.IsDust(Asset{Kind: KindNative}, nil) || policy.IsDust(Asset{Kind: KindNative}, big.NewInt(0)) {
		t.Fatal("zero or nil should not be dust")
	}
}
