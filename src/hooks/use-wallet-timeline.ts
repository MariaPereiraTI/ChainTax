import { useEffect, useRef, useState } from 'react';

import { fetchWalletEvents } from '@/api/client';
import { ApiRequestError, toApiRequestError } from '@/api/errors';
import type { IsoUtcTime, WalletEventsResponse, WalletTransaction } from '@/api/types';
import { storeFirstPage, storeNextPage } from '@/lib/history-cache';
import { appendPage } from '@/lib/timeline';

/**
 * Transactions asked per page. The API prices every transaction of a page before it answers,
 * so a page of 20 took 20 to 25 s against the real API while a page of 5 took 1.5 s: a small
 * page puts the first rows on screen sooner and the list loads the rest while the user scrolls.
 */
export const PAGE_SIZE = 8;

/** Period of history the loaded pages cover. */
export interface Coverage {
  from: IsoUtcTime | null;
  to: IsoUtcTime | null;
  historyComplete: boolean;
  /** Transactions the API listed but could not read or decode: not priced, not counted. */
  unreadableCount: number;
}

export type LoadMoreState =
  | { status: 'idle' }
  | { status: 'loading' }
  /** `retryBlocked` stays true while the API's Retry-After has not passed. */
  | { status: 'error'; error: ApiRequestError; retryBlocked: boolean };

export type WalletTimelineState =
  | { status: 'loading' }
  | { status: 'error'; error: ApiRequestError }
  | {
      status: 'ready';
      transactions: WalletTransaction[];
      nextCursor: string | null;
      coverage: Coverage;
      loadMore: LoadMoreState;
    };

type ReadyState = Extract<WalletTimelineState, { status: 'ready' }>;

interface KeyedState {
  /** Address and attempt the state belongs to; a state for another key is stale. */
  key: string;
  state: WalletTimelineState;
}

const MILLISECONDS_PER_SECOND = 1000;

/**
 * Loads a wallet's timeline page by page. The first page loads on mount; `loadMore` fetches the
 * next older page and `reload` starts over from the first one.
 */
export function useWalletTimeline(address: string) {
  const [attempt, setAttempt] = useState(0);
  const [keyed, setKeyed] = useState<KeyedState | null>(null);
  const key = `${address}#${attempt}`;

  // Requests for older pages, cancelled when the address changes or the screen closes.
  const loadMoreController = useRef<AbortController | null>(null);
  const retryTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetchWalletEvents(address, { limit: PAGE_SIZE }, { signal: controller.signal })
      .then((page) => {
        // An answer that arrives after the cancel belongs to a screen that is gone.
        if (!controller.signal.aborted) {
          // The questions and the result start from what this screen has already read.
          storeFirstPage(address, page);
          setKeyed({ key, state: firstPageState(page) });
        }
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setKeyed({ key, state: { status: 'error', error: toApiRequestError(error) } });
        }
      });
    return () => {
      controller.abort();
      loadMoreController.current?.abort();
      loadMoreController.current = null;
      if (retryTimer.current) {
        clearTimeout(retryTimer.current);
        retryTimer.current = null;
      }
    };
  }, [address, key]);

  const state: WalletTimelineState = keyed?.key === key ? keyed.state : { status: 'loading' };

  /** Applies a change to the ready state of the current key only. */
  function updateReady(change: (ready: ReadyState) => ReadyState) {
    setKeyed((previous) => {
      if (previous?.key !== key || previous.state.status !== 'ready') {
        return previous;
      }
      return { key, state: change(previous.state) };
    });
  }

  function loadMore() {
    if (state.status !== 'ready' || state.nextCursor === null || loadMoreController.current) {
      return;
    }
    if (state.loadMore.status === 'error' && state.loadMore.retryBlocked) {
      return;
    }

    const controller = new AbortController();
    loadMoreController.current = controller;
    updateReady((ready) => ({ ...ready, loadMore: { status: 'loading' } }));

    fetchWalletEvents(address, { cursor: state.nextCursor, limit: PAGE_SIZE }, { signal: controller.signal })
      .then((page) => {
        if (!controller.signal.aborted) {
          if (state.nextCursor !== null) {
            storeNextPage(address, state.nextCursor, page);
          }
          updateReady((ready) => withNextPage(ready, page));
        }
      })
      .catch((caught: unknown) => {
        if (controller.signal.aborted) {
          return;
        }
        const error = toApiRequestError(caught);
        const waitSeconds = error.retryAfterSeconds ?? 0;
        updateReady((ready) => ({
          ...ready,
          loadMore: { status: 'error', error, retryBlocked: waitSeconds > 0 },
        }));
        if (waitSeconds > 0) {
          retryTimer.current = setTimeout(() => {
            retryTimer.current = null;
            updateReady(unblockRetry);
          }, waitSeconds * MILLISECONDS_PER_SECOND);
        }
      })
      .finally(() => {
        if (loadMoreController.current === controller) {
          loadMoreController.current = null;
        }
      });
  }

  return { state, loadMore, reload: () => setAttempt((current) => current + 1) };
}

function firstPageState(page: WalletEventsResponse): ReadyState {
  return {
    status: 'ready',
    transactions: page.transactions,
    nextCursor: page.next_cursor,
    coverage: {
      from: page.page.from,
      to: page.page.to,
      historyComplete: page.page.history_complete,
      unreadableCount: unreadableIn(page),
    },
    loadMore: { status: 'idle' },
  };
}

function unreadableIn(page: WalletEventsResponse): number {
  return page.page.unavailable_count + page.page.failed_decode_count;
}

function withNextPage(ready: ReadyState, page: WalletEventsResponse): ReadyState {
  return {
    ...ready,
    transactions: appendPage(ready.transactions, page.transactions),
    nextCursor: page.next_cursor,
    coverage: {
      // Each page is older than the last: it moves the start back and keeps the newest end.
      from: page.page.from ?? ready.coverage.from,
      to: ready.coverage.to ?? page.page.to,
      historyComplete: page.page.history_complete,
      unreadableCount: ready.coverage.unreadableCount + unreadableIn(page),
    },
    loadMore: { status: 'idle' },
  };
}

function unblockRetry(ready: ReadyState): ReadyState {
  if (ready.loadMore.status !== 'error') {
    return ready;
  }
  return { ...ready, loadMore: { ...ready.loadMore, retryBlocked: false } };
}
