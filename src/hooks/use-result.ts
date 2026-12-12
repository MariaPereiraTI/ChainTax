import { useEffect, useState } from 'react';

import { fetchCosting } from '@/api/client';
import { toApiRequestError, userMessageFor } from '@/api/errors';
import type { CostingMethod, CostingResponse, Network } from '@/api/types';
import { LedgerStoreError, readLedger } from '@/lib/ledger-store';
import { readWholeHistory } from '@/lib/read-history';

export type ResultState =
  | { status: 'loading'; pagesRead: number }
  | { status: 'error'; message: string }
  | {
      status: 'ready';
      network: Network;
      /** False when the history was not read in full: the result may miss sales. */
      historyComplete: boolean;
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
  const [state, setState] = useState<ResultState>({ status: 'loading', pagesRead: 0 });

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;

    async function load() {
      const { network, transactions, complete } = await readWholeHistory(address, signal, (pagesRead) =>
        setState({ status: 'loading', pagesRead }),
      );
      const records = await readLedger();
      const [fifo, averageCost] = await Promise.all([
        fetchCosting({ method: 'fifo', network, transactions, records }, { signal }),
        fetchCosting({ method: 'average_cost', network, transactions, records }, { signal }),
      ]);
      if (!signal.aborted) {
        setState({
          status: 'ready',
          network,
          historyComplete: complete,
          byMethod: { fifo, average_cost: averageCost },
        });
      }
    }

    load().catch((error: unknown) => {
      if (!signal.aborted) {
        setState({ status: 'error', message: messageFor(error) });
      }
    });
    return () => controller.abort();
  }, [address, attempt]);

  // Starting over shows the loading state at once; the effect then reads again.
  const reload = () => {
    setState({ status: 'loading', pagesRead: 0 });
    setAttempt((value) => value + 1);
  };

  return { state, reload };
}
