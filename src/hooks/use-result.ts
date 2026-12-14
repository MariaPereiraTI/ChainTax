import { useCallback, useEffect, useRef, useState } from 'react';

import { fetchCosting } from '@/api/client';
import { toApiRequestError, userMessageFor } from '@/api/errors';
import type { CostingMethod, CostingResponse, Network, WalletTransaction } from '@/api/types';
import { LedgerStoreError, readLedger } from '@/lib/ledger-store';
import { withRateLimitPatience } from '@/lib/rate-limit-patience';
import { readWholeHistory } from '@/lib/read-history';

export type ResultState =
  | { status: 'loading'; pagesRead: number; waitSeconds: number | null }
  | { status: 'error'; message: string }
  | {
      status: 'ready';
      network: Network;
      /** False when the history was not read in full: the result may miss sales. */
      historyComplete: boolean;
      /** The pages read, kept so a sale can be traced back to its transaction and price. */
      transactions: WalletTransaction[];
      /** The same history costed under each method, so the two can be shown as facts. */
      byMethod: Record<CostingMethod, CostingResponse>;
    };

function messageFor(error: unknown): string {
  return error instanceof LedgerStoreError ? error.message : userMessageFor(toApiRequestError(error));
}

/**
 * Reads the whole history of a wallet and costs it under FIFO and under average cost, with the
 * answers kept on the device. The two results are facts about the same data, never advice.
 */
export function useResult(address: string) {
  const [attempt, setAttempt] = useState(0);
  const [state, setState] = useState<ResultState>({ status: 'loading', pagesRead: 0, waitSeconds: null });
  // The history that was read: costing again after an answer needs no new read.
  const history = useRef<{ network: Network; transactions: WalletTransaction[]; complete: boolean } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;

    async function load() {
      const onWait = (waitSeconds: number | null) =>
        setState((previous) => (previous.status === 'loading' ? { ...previous, waitSeconds } : previous));
      history.current = await readWholeHistory(
        address,
        signal,
        (pagesRead) => setState({ status: 'loading', pagesRead, waitSeconds: null }),
        onWait,
      );
      const next = await costHistory(signal, onWait);
      if (!signal.aborted && next) {
        setState(next);
      }
    }

    load().catch((error: unknown) => {
      if (!signal.aborted) {
        setState({ status: 'error', message: messageFor(error) });
      }
    });
    return () => controller.abort();
  }, [address, attempt]);

  /** Costs the history already read under the answers now on the device. */
  async function costHistory(
    signal?: AbortSignal,
    onWait?: (seconds: number | null) => void,
  ): Promise<ResultState | null> {
    const read = history.current;
    if (!read) {
      return null;
    }
    const { network, transactions, complete } = read;
    const records = await readLedger();
    // Only the first costing, with a signal, waits out the API's request limit; a refresh stays quiet.
    const cost = (method: CostingMethod) => {
      const call = () => fetchCosting({ method, network, transactions, records }, { signal });
      return signal ? withRateLimitPatience(call, signal, onWait) : call();
    };
    const [fifo, averageCost] = await Promise.all([cost('fifo'), cost('average_cost')]);
    return { status: 'ready', network, historyComplete: complete, transactions, byMethod: { fifo, average_cost: averageCost } };
  }

  /**
   * Costs again with the history already read. Called when the screen comes back into view, so
   * an answer given meanwhile narrows the range. A failure keeps the result that is on screen.
   */
  const refresh = useCallback(() => {
    if (!history.current) {
      return;
    }
    costHistory()
      .then((next) => next && setState(next))
      .catch(() => undefined);
  }, []);

  // Starting over shows the loading state at once; the effect then reads again.
  const reload = () => {
    setState({ status: 'loading', pagesRead: 0, waitSeconds: null });
    setAttempt((value) => value + 1);
  };

  return { state, reload, refresh };
}
