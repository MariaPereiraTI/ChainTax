import { fetchWalletEvents } from '@/api/client';
import type { Network, WalletEventsResponse, WalletTransaction } from '@/api/types';
import { MAX_PAGE_SIZE } from '@/api/types';
import { readCachedHistory, storeHistory } from '@/lib/history-cache';
import { withRateLimitPatience } from '@/lib/rate-limit-patience';

export { MAX_RATE_LIMIT_RETRIES, MAX_RATE_LIMIT_WAIT_SECONDS } from '@/lib/rate-limit-patience';

/** The API takes at most 2000 transactions in one costing call. */
export const MAX_TRANSACTIONS = 2000;

export interface WholeHistory {
  network: Network;
  transactions: WalletTransaction[];
  /** The pages exactly as the API served them, in reading order: what the accountant's package carries. */
  pages: WalletEventsResponse[];
  /** False when the reading stopped early: costs and results may be missing. */
  complete: boolean;
}

function fetchPage(
  address: string,
  cursor: string | undefined,
  signal: AbortSignal,
  onWait?: (seconds: number | null) => void,
): Promise<WalletEventsResponse> {
  return withRateLimitPatience(
    () => fetchWalletEvents(address, { cursor, limit: MAX_PAGE_SIZE }, { signal }),
    signal,
    onWait,
  );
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
  onWait?: (seconds: number | null) => void,
): Promise<WholeHistory> {
  const cached = readCachedHistory(address);
  const transactions: WalletTransaction[] = cached ? [...cached.transactions] : [];
  const pages: WalletEventsResponse[] = cached ? [...cached.pages] : [];
  let cursor: string | undefined = cached ? (cached.nextCursor ?? undefined) : undefined;
  let network: Network = cached?.network ?? 'mainnet-beta';
  let historyComplete = cached?.historyComplete ?? false;
  let pagesRead = 0;
  // A wallet with no cached page starts at the first one; one whose last page was read is done.
  let more = cached ? cursor !== undefined : true;
  try {
    while (more && transactions.length < MAX_TRANSACTIONS && !signal.aborted) {
      const page = await fetchPage(address, cursor, signal, onWait);
      transactions.push(...page.transactions);
      pages.push(page);
      network = page.network;
      historyComplete = page.page.history_complete;
      cursor = page.next_cursor ?? undefined;
      pagesRead += 1;
      more = cursor !== undefined;
      if (!signal.aborted) {
        onPage?.(pagesRead);
      }
    }
  } catch (error) {
    // What was read stays, so "Try again" continues from the failed page instead of starting over.
    if (!signal.aborted && transactions.length > 0) {
      storeHistory(address, { network, transactions, nextCursor: cursor ?? null, historyComplete: false, pages });
    }
    throw error;
  }
  if (!signal.aborted) {
    storeHistory(address, { network, transactions, nextCursor: cursor ?? null, historyComplete, pages });
  }
  return { network, transactions, pages, complete: historyComplete && cursor === undefined };
}
