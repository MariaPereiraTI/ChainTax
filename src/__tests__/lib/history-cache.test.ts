import type { WalletEventsResponse, WalletTransaction } from '@/api/types';
import {
  clearHistoryCache,
  HISTORY_TTL_MS,
  readCachedHistory,
  storeFirstPage,
  storeHistory,
  storeNextPage,
} from '@/lib/history-cache';

const ADDRESS = 'So11111111111111111111111111111111111111112';

function transaction(signature: string): WalletTransaction {
  return {
    signature,
    slot: 1,
    block_time: '2026-11-03T12:00:00Z',
    succeeded: true,
    kind: 'payment',
    events: [],
    fee: null,
    raw_hash: '0'.repeat(64),
  };
}

function page(signatures: string[], nextCursor: string | null): WalletEventsResponse {
  return {
    address: ADDRESS,
    network: 'devnet',
    transactions: signatures.map(transaction),
    page: { from: null, to: null, history_complete: nextCursor === null, unavailable_count: 0, failed_decode_count: 0 },
    next_cursor: nextCursor,
  };
}

const sigs = (address: string) => readCachedHistory(address)?.transactions.map((item) => item.signature);

beforeEach(() => clearHistoryCache());

describe('history cache pages', () => {
  it('keeps every page exactly as it was served, in reading order', () => {
    const first = page(['a'], 'c2');
    const second = page(['b'], null);
    storeFirstPage(ADDRESS, first);
    storeNextPage(ADDRESS, 'c2', second);

    const pages = readCachedHistory(ADDRESS)?.pages;

    expect(pages).toEqual([first, second]);
    expect(pages?.[0]).toBe(first);
  });

  it('keeps a repeated transaction in the page that carried it, even though the list is deduplicated', () => {
    storeFirstPage(ADDRESS, page(['a'], 'c2'));
    storeNextPage(ADDRESS, 'c2', page(['a', 'b'], null));

    const cached = readCachedHistory(ADDRESS);

    expect(cached?.transactions.map((item) => item.signature)).toEqual(['a', 'b']);
    expect(cached?.pages.map((item) => item.transactions.length)).toEqual([1, 2]);
  });

  it('starts the pages over with the first page of a wallet', () => {
    storeFirstPage(ADDRESS, page(['a'], 'c2'));
    storeFirstPage(ADDRESS, page(['z'], null));

    expect(readCachedHistory(ADDRESS)?.pages).toHaveLength(1);
  });
});

describe('history cache', () => {
  it('knows nothing about a wallet that was never read', () => {
    expect(readCachedHistory(ADDRESS)).toBeNull();
  });

  it('keeps the first page and where the next one starts', () => {
    storeFirstPage(ADDRESS, page(['a', 'b'], 'c2'));

    expect(readCachedHistory(ADDRESS)).toMatchObject({ network: 'devnet', nextCursor: 'c2', historyComplete: false });
    expect(sigs(ADDRESS)).toEqual(['a', 'b']);
  });

  it('appends the page that continues the history and skips what overlaps', () => {
    storeFirstPage(ADDRESS, page(['a', 'b'], 'c2'));

    storeNextPage(ADDRESS, 'c2', page(['b', 'c'], null));

    expect(sigs(ADDRESS)).toEqual(['a', 'b', 'c']);
    expect(readCachedHistory(ADDRESS)).toMatchObject({ nextCursor: null, historyComplete: true });
  });

  it('refuses a page that does not start where the history stops, so there is never a hole', () => {
    storeFirstPage(ADDRESS, page(['a', 'b'], 'c2'));

    storeNextPage(ADDRESS, 'another-cursor', page(['x'], null));
    storeNextPage('Other1111111111111111111111111111111111111', 'c2', page(['y'], null));

    expect(sigs(ADDRESS)).toEqual(['a', 'b']);
    expect(readCachedHistory('Other1111111111111111111111111111111111111')).toBeNull();
  });

  it('starts over on a new first page', () => {
    storeFirstPage(ADDRESS, page(['a', 'b'], 'c2'));
    storeFirstPage(ADDRESS, page(['z'], null));

    expect(sigs(ADDRESS)).toEqual(['z']);
  });

  it('does not let a caller change what is stored', () => {
    storeFirstPage(ADDRESS, page(['a'], null));
    readCachedHistory(ADDRESS)?.transactions.push(transaction('intruder'));

    expect(sigs(ADDRESS)).toEqual(['a']);
  });

  it('forgets a history after its time is up', () => {
    const now = 1_000_000;
    storeHistory(ADDRESS, { network: 'devnet', transactions: [transaction('a')], nextCursor: null, historyComplete: true, pages: [] }, now);

    expect(readCachedHistory(ADDRESS, now + HISTORY_TTL_MS)).not.toBeNull();
    expect(readCachedHistory(ADDRESS, now + HISTORY_TTL_MS + 1)).toBeNull();
  });

  it('keeps only the three most recent wallets', () => {
    for (const address of ['w1', 'w2', 'w3', 'w4']) {
      storeFirstPage(address, page(['a'], null));
    }

    expect(readCachedHistory('w1')).toBeNull();
    expect(readCachedHistory('w4')).not.toBeNull();
  });
});
