import { fetchWalletEvents } from '@/api/client';
import type { Network, WalletTransaction } from '@/api/types';
import { MAX_PAGE_SIZE } from '@/api/types';
import { readCachedHistory, storeHistory } from '@/lib/history-cache';

/** The API takes at most 2000 transactions in one costing call. */
export const MAX_TRANSACTIONS = 2000;

export interface WholeHistory {
  network: Network;
  transactions: WalletTransaction[];
  /** False when the reading stopped early: costs and results may be missing. */
  complete: boolean;
}

/**
 * Reads every page of a wallet, newest first, and tells how far it got after each page. Pages the
 * wallet screen already loaded (and a history read a moment ago) are reused: only what is still
 * missing is asked of the API.
 */
export async function readWholeHistory(
  address: string,
  signal: AbortSignal,
  onPage?: (pagesRead: number) => void,
): Promise<WholeHistory> {
  const cached = readCachedHistory(address);
  const transactions: WalletTransaction[] = cached ? [...cached.transactions] : [];
  let cursor: string | undefined = cached ? (cached.nextCursor ?? undefined) : undefined;
  let network: Network = cached?.network ?? 'mainnet-beta';
  let historyComplete = cached?.historyComplete ?? false;
  let pagesRead = 0;
  // A wallet with no cached page starts at the first one; one whose last page was read is done.
  let more = cached ? cursor !== undefined : true;
  while (more && transactions.length < MAX_TRANSACTIONS && !signal.aborted) {
    const page = await fetchWalletEvents(address, { cursor, limit: MAX_PAGE_SIZE }, { signal });
    transactions.push(...page.transactions);
    network = page.network;
    historyComplete = page.page.history_complete;
    cursor = page.next_cursor ?? undefined;
    pagesRead += 1;
    more = cursor !== undefined;
    if (!signal.aborted) {
      onPage?.(pagesRead);
    }
  }
  if (!signal.aborted) {
    storeHistory(address, { network, transactions, nextCursor: cursor ?? null, historyComplete });
  }
  return { network, transactions, complete: historyComplete && cursor === undefined };
}
