import { sampleWalletEvents } from '@/api/sample-data';
import type { LedgerRecord, WalletTransaction } from '@/api/types';
import { countEventsInTotals, currentAnswers, receiptsByEventId } from '@/lib/questions';

const { transactions } = sampleWalletEvents('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v');

function receipt(signature: string, inTotals: boolean): WalletTransaction {
  const base = transactions.find((item) => item.kind === 'receipt') ?? transactions[0];
  return {
    ...base,
    signature,
    kind: 'receipt',
    events: [{ ...base.events[0], id: `${signature}:0`, direction: 'in', in_totals: inTotals }],
  };
}

describe('receiptsByEventId', () => {
  it('keeps only the receipts that enter the totals', () => {
    const map = receiptsByEventId([receipt('a', true), receipt('b', false)]);

    expect([...map.keys()]).toEqual(['a:0']);
  });

  it('ignores swaps and payments: their cost is in their own legs', () => {
    const swaps = transactions.filter((item) => item.kind !== 'receipt');

    expect(receiptsByEventId(swaps).size).toBe(0);
  });
});

function answer(id: string, eventId: string, value: unknown, type = 'answer'): LedgerRecord {
  return {
    schema_version: 'chaintax/1',
    type,
    id,
    prev_hash: '0'.repeat(64),
    created_at: '2026-12-12T12:00:00Z',
    payload: { event_id: eventId, value },
    record_hash: 'a'.repeat(64),
  };
}

describe('currentAnswers', () => {
  it('lets a later answer replace an earlier one for the same event', () => {
    const map = currentAnswers([answer('1', 'a:0', 'no_cost'), answer('2', 'a:0', 'market_value')]);

    expect(map.get('a:0')).toBe('market_value');
  });

  it('skips records that are not answers or carry a value the app does not know', () => {
    const map = currentAnswers([answer('1', 'a:0', 'no_cost', 'note'), answer('2', 'b:0', 'maybe')]);

    expect(map.size).toBe(0);
  });
});

describe('countEventsInTotals', () => {
  it('counts only the events that enter the totals', () => {
    const inTotals = receipt('a', true);
    const outside = receipt('b', false);

    expect(countEventsInTotals([inTotals, outside])).toBe(1);
    expect(countEventsInTotals([])).toBe(0);
  });
});
