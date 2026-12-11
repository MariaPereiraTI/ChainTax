import type { TransactionKind, WalletTransaction } from '@/api/types';
import { appendPage, groupTimeline } from '@/lib/timeline';

function transaction(
  signature: string,
  blockTime: string | null,
  kind: TransactionKind = 'payment',
): WalletTransaction {
  return {
    signature,
    slot: 1,
    block_time: blockTime,
    succeeded: true,
    kind,
    events: [],
    fee: null,
    raw_hash: '0'.repeat(64),
  };
}

/** Local month key, computed the same way the app does, so the test passes in any time zone. */
function localMonth(isoTime: string): string {
  const date = new Date(isoTime);
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`;
}

function signaturesBySection(transactions: WalletTransaction[]) {
  return groupTimeline(transactions).map((section) => ({
    key: section.key,
    kind: section.kind,
    signatures: section.data.map((item) => item.signature),
  }));
}

describe('groupTimeline', () => {
  it('returns no sections for an empty wallet', () => {
    expect(groupTimeline([])).toEqual([]);
  });

  it('groups by local month, newest month first, keeping the order inside each month', () => {
    const sections = signaturesBySection([
      transaction('nov-b', '2026-11-20T12:00:00Z'),
      transaction('nov-a', '2026-11-03T12:00:00Z'),
      transaction('oct', '2026-10-15T12:00:00Z'),
      transaction('aug', '2026-08-10T12:00:00Z'),
    ]);

    expect(sections).toEqual([
      { key: '2026-11', kind: 'month', signatures: ['nov-b', 'nov-a'] },
      { key: '2026-10', kind: 'month', signatures: ['oct'] },
      { key: '2026-08', kind: 'month', signatures: ['aug'] },
    ]);
  });

  it('titles a month in English, like the rest of the interface', () => {
    const [section] = groupTimeline([transaction('mid', '2026-11-15T12:00:00Z')]);

    expect(section.title).toBe('November 2026');
  });

  it('uses the device time zone at a month boundary', () => {
    const boundary = '2026-11-01T00:30:00Z';
    const [section] = groupTimeline([transaction('edge', boundary)]);

    expect(section.key).toBe(localMonth(boundary));
  });

  it('orders months across a year change', () => {
    const sections = signaturesBySection([
      transaction('jan', '2027-01-15T12:00:00Z'),
      transaction('dec', '2026-12-15T12:00:00Z'),
    ]);

    expect(sections.map((section) => section.key)).toEqual(['2027-01', '2026-12']);
  });

  it('puts transactions without a valid time in their own section', () => {
    const sections = signaturesBySection([
      transaction('dated', '2026-11-03T12:00:00Z'),
      transaction('missing', null),
      transaction('broken', 'not-a-time'),
    ]);

    expect(sections).toEqual([
      { key: '2026-11', kind: 'month', signatures: ['dated'] },
      { key: 'unknown-date', kind: 'unknown_date', signatures: ['missing', 'broken'] },
    ]);
  });

  it('keeps unclassified transactions out of every month, in the last section', () => {
    const sections = signaturesBySection([
      transaction('odd', '2026-11-04T12:00:00Z', 'unclassified'),
      transaction('swap', '2026-11-03T12:00:00Z', 'swap'),
      transaction('odd-undated', null, 'unclassified'),
      transaction('undated', null, 'receipt'),
    ]);

    expect(sections).toEqual([
      { key: '2026-11', kind: 'month', signatures: ['swap'] },
      { key: 'unknown-date', kind: 'unknown_date', signatures: ['undated'] },
      { key: 'unclassified', kind: 'unclassified', signatures: ['odd', 'odd-undated'] },
    ]);
  });
});

describe('appendPage', () => {
  it('appends a new page after the loaded transactions', () => {
    const loaded = [transaction('a', null), transaction('b', null)];
    const page = [transaction('c', null)];

    expect(appendPage(loaded, page).map((item) => item.signature)).toEqual(['a', 'b', 'c']);
  });

  it('skips transactions that were already loaded', () => {
    const loaded = [transaction('a', null), transaction('b', null)];
    const page = [transaction('b', null), transaction('c', null)];

    expect(appendPage(loaded, page).map((item) => item.signature)).toEqual(['a', 'b', 'c']);
  });

  it('does not change the loaded list', () => {
    const loaded = [transaction('a', null)];
    appendPage(loaded, [transaction('b', null)]);

    expect(loaded).toHaveLength(1);
  });
});
