import type { Network, WalletEventsResponse, WalletTransaction } from '@/api/types';

/**
 * How long pages already read are reused. A price that was missing because the candle had not
 * closed can show up later, and a wallet can get new transactions, so the cache does not last.
 */
export const HISTORY_TTL_MS = 5 * 60 * 1000;

/** Wallets kept at once; the oldest is dropped first. */
const MAX_WALLETS = 3;

/** What was read of one wallet, newest first, and where the next older page starts. */
export interface CachedHistory {
  network: Network;
  transactions: WalletTransaction[];
  /** The cursor of the next older page; null when the last page was read. */
  nextCursor: string | null;
  /** The `history_complete` of the last page read. */
  historyComplete: boolean;
  /** The pages exactly as the API served them, in the order they were read: the export carries them as they are. */
  pages: WalletEventsResponse[];
}

interface Entry extends CachedHistory {
  storedAt: number;
}

const entries = new Map<string, Entry>();

function remember(address: string, history: CachedHistory, now: number) {
  entries.delete(address);
  entries.set(address, {
    ...history,
    transactions: [...history.transactions],
    pages: [...history.pages],
    storedAt: now,
  });
  while (entries.size > MAX_WALLETS) {
    const oldest = entries.keys().next().value;
    if (oldest === undefined) {
      break;
    }
    entries.delete(oldest);
  }
}

/** The pages already read for this wallet, or null when there are none or they are too old. */
export function readCachedHistory(address: string, now = Date.now()): CachedHistory | null {
  const entry = entries.get(address);
  if (!entry) {
    return null;
  }
  if (now - entry.storedAt > HISTORY_TTL_MS) {
    entries.delete(address);
    return null;
  }
  const { storedAt: _storedAt, ...history } = entry;
  return { ...history, transactions: [...history.transactions], pages: [...history.pages] };
}

/** Stores a history read from the first page on, replacing what was kept for the wallet. */
export function storeHistory(address: string, history: CachedHistory, now = Date.now()) {
  remember(address, history, now);
}

/** The first page of a wallet starts its history over: whatever was kept before is replaced. */
export function storeFirstPage(address: string, page: WalletEventsResponse, now = Date.now()) {
  remember(
    address,
    {
      network: page.network,
      transactions: page.transactions,
      nextCursor: page.next_cursor,
      historyComplete: page.page.history_complete,
      pages: [page],
    },
    now,
  );
}

/**
 * Adds the page that came after `cursor`. It is kept only when it continues what was stored: a
 * page that does not start where the stored history stops would leave a hole in it.
 */
export function storeNextPage(address: string, cursor: string, page: WalletEventsResponse, now = Date.now()) {
  const entry = entries.get(address);
  if (!entry || entry.nextCursor !== cursor) {
    return;
  }
  const seen = new Set(entry.transactions.map((transaction) => transaction.signature));
  remember(
    address,
    {
      network: entry.network,
      transactions: [...entry.transactions, ...page.transactions.filter((transaction) => !seen.has(transaction.signature))],
      nextCursor: page.next_cursor,
      historyComplete: page.page.history_complete,
      pages: [...entry.pages, page],
    },
    entry.storedAt,
  );
}

/** Forgets everything. Used by tests. */
export function clearHistoryCache() {
  entries.clear();
}
