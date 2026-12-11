import { useEffect, useState } from 'react';

import { fetchWalletEvents } from '@/api/client';
import { ApiRequestError, toApiRequestError } from '@/api/errors';
import type { WalletEventsResponse } from '@/api/types';

export type WalletEventsState =
  | { status: 'loading' }
  | { status: 'success'; data: WalletEventsResponse }
  | { status: 'error'; error: ApiRequestError };

interface RequestResult {
  address: string;
  attempt: number;
  state: WalletEventsState;
}

/** Loads the first page of a wallet's events and exposes a reload action. */
export function useWalletEvents(address: string) {
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<RequestResult | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetchWalletEvents(address, {}, { signal: controller.signal })
      .then((data) => setResult({ address, attempt, state: { status: 'success', data } }))
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setResult({ address, attempt, state: { status: 'error', error: toApiRequestError(error) } });
        }
      });
    return () => controller.abort();
  }, [address, attempt]);

  // A result from another address or an earlier attempt means the current request is still loading.
  const isCurrent = result?.address === address && result.attempt === attempt;
  const state: WalletEventsState = isCurrent ? result.state : { status: 'loading' };

  return { state, reload: () => setAttempt((current) => current + 1) };
}
