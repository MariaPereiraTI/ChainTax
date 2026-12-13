import { fetchWalletEvents } from '@/api/client';
import { ApiRequestError } from '@/api/errors';
import type { Network, WalletEventsResponse, WalletTransaction } from '@/api/types';
import { MAX_PAGE_SIZE } from '@/api/types';
import { readCachedHistory, storeHistory } from '@/lib/history-cache';

/** Longest the app waits for the API's request limit to clear before it gives up and says so. */
export const MAX_RATE_LIMIT_WAIT_SECONDS = 60;

/** How many times one page is asked again after the API said "too many requests". */
export const MAX_RATE_LIMIT_RETRIES = 3;

/** A little more than the API asked for, so the retry does not land a moment too early. */
const RATE_LIMIT_MARGIN_MS = 250;

/** The API takes at most 2000 transactions in one costing call. */
export const MAX_TRANSACTIONS = 2000;

export interface WholeHistory {
  network: Network;
  transactions: WalletTransaction[];
  /** False when the reading stopped early: costs and results may be missing. */
  complete: boolean;
}

/** Seconds to wait when the error is a "too many requests" with a wait the app is willing to sit out. */
function rateLimitWait(error: unknown): number | null {
  if (!(error instanceof ApiRequestError) || error.kind !== 'http' || error.code !== 'rate_limited') {
    return null;
  }
  const seconds = error.retryAfterSeconds;
  return seconds !== undefined && seconds > 0 && seconds <= MAX_RATE_LIMIT_WAIT_SECONDS ? seconds : null;
}

function sleep(milliseconds: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(done, milliseconds);
    function done() {
      clearTimeout(timer);
      signal.removeEventListener('abort', done);
      resolve();
    }
    signal.addEventListener('abort', done);
  });
}

/**
 * One page, asked again after the API's own "try again in N seconds" instead of failing a whole
 * read of a large wallet for want of a few seconds. Any other error, or a wait that is too long,
 * goes to the caller.
 */
async function fetchPage(
  address: string,
  cursor: string | undefined,
  signal: AbortSignal,
  onWait?: (seconds: number | null) => void,
): Promise<WalletEventsResponse> {
  for (let attempt = 0; ; attempt += 1) {
    try {
      return await fetchWalletEvents(address, { cursor, limit: MAX_PAGE_SIZE }, { signal });
    } catch (error) {
      const wait = rateLimitWait(error);
      if (wait === null || attempt >= MAX_RATE_LIMIT_RETRIES || signal.aborted) {
        throw error;
      }
      onWait?.(wait);
      await sleep(wait * 1000 + RATE_LIMIT_MARGIN_MS, signal);
      onWait?.(null);
      if (signal.aborted) {
        throw error;
      }
    }
  }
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
      storeHistory(address, { network, transactions, nextCursor: cursor ?? null, historyComplete: false });
    }
    throw error;
  }
  if (!signal.aborted) {
    storeHistory(address, { network, transactions, nextCursor: cursor ?? null, historyComplete });
  }
  return { network, transactions, complete: historyComplete && cursor === undefined };
}
