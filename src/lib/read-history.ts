import { fetchWalletEvents } from '@/api/client';
import type { Network, WalletTransaction } from '@/api/types';
import { MAX_PAGE_SIZE } from '@/api/types';

/** The API takes at most 2000 transactions in one costing call. */
export const MAX_TRANSACTIONS = 2000;

export interface WholeHistory {
  network: Network;
  transactions: WalletTransaction[];
  /** False when the reading stopped early: costs and results may be missing. */
  complete: boolean;
}

/** Reads every page of a wallet, newest first, and tells how far it got after each page. */
export async function readWholeHistory(
  address: string,
  signal: AbortSignal,
  onPage?: (pagesRead: number) => void,
): Promise<WholeHistory> {
  const transactions: WalletTransaction[] = [];
  let cursor: string | undefined;
  let network: Network = 'mainnet-beta';
  let historyComplete = false;
  let pagesRead = 0;
  do {
    const page = await fetchWalletEvents(address, { cursor, limit: MAX_PAGE_SIZE }, { signal });
    transactions.push(...page.transactions);
    network = page.network;
    historyComplete = page.page.history_complete;
    cursor = page.next_cursor ?? undefined;
    pagesRead += 1;
    if (!signal.aborted) {
      onPage?.(pagesRead);
    }
  } while (cursor !== undefined && transactions.length < MAX_TRANSACTIONS && !signal.aborted);
  return { network, transactions, complete: historyComplete && cursor === undefined };
}
