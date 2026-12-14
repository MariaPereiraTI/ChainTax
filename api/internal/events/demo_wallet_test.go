package events

import (
	"testing"
	"time"

	"chaintax/api/internal/solana"
)

// demoWallet is docs/demo-wallet.json. Its demo_wallet_devnet_* fixtures are
// the raw getTransaction results recorded from devnet on 2026-12-11: the
// faucet sends it 5 SOL twice and pays the fee.
const demoWallet = "3jpeiA5Lws9cmnUeTh9DnuHomBk8KGdAtqL1sdQ6oBb3"

var demoReceipts = []string{
	"demo_wallet_devnet_receipt_newer.json",
	"demo_wallet_devnet_receipt_older.json",
}

func deriveForDemoWallet(t *testing.T, name string) (Transaction, bool) {
	t.Helper()
	tx := loadTransaction(t, name)
	if tx.BlockTime == nil {
		t.Fatalf("%s has no block time", name)
	}
	blockTime := time.Unix(*tx.BlockTime, 0).UTC()
	record := solana.TransactionRecord{
		Signature:   tx.Transaction.Signatures[0],
		Slot:        tx.Slot,
		BlockTime:   &blockTime,
		RawSHA256:   "hash",
		Transaction: tx,
	}
	owner, err := solana.ParseAddress(demoWallet)
	if err != nil {
		t.Fatal(err)
	}
	result, included, err := NewEngine().Derive(record, owner)
	if err != nil {
		t.Fatalf("derive %s: %v", name, err)
	}
	return result, included
}

func TestDemoWalletReceiptsAreReceipts(t *testing.T) {
	for _, name := range demoReceipts {
		t.Run(name, func(t *testing.T) {
			result, included := deriveForDemoWallet(t, name)
			if !included || !result.Succeeded || result.Kind != KindReceipt {
				t.Fatalf("included = %v, result = %+v", included, result)
			}
			if result.Fee != nil {
				t.Fatalf("the sender paid the fee, but the wallet is charged %s", result.Fee.Amount)
			}
			if len(result.Events) != 1 {
				t.Fatalf("events = %+v", result.Events)
			}
			event := result.Events[0]
			if event.Direction != DirectionIn || event.Asset.Key() != NativeSymbol || event.Amount != "5.000000000" ||
				!event.InTotals || event.ExcludedReason != "" {
				t.Fatalf("event = %+v", event)
			}
		})
	}
}

func TestDemoWalletEventsMatchItsBalance(t *testing.T) {
	for _, name := range demoReceipts {
		t.Run(name, func(t *testing.T) {
			tx := loadTransaction(t, name)
			index := -1
			for i, key := range tx.Transaction.Message.AccountKeys {
				if key.Pubkey == demoWallet {
					index = i
				}
			}
			if index < 0 {
				t.Fatal("the demo wallet is not in the transaction")
			}
			want := balanceDelta(tx.Meta.PreBalances[index], tx.Meta.PostBalances[index])
			result, _ := deriveForDemoWallet(t, name)
			got := eventDeltas(t, result)[NativeSymbol]
			if got == nil || got.Cmp(want) != 0 {
				t.Fatalf("events add up to %v SOL lamports, balance changed by %v", got, want)
			}
		})
	}
}
