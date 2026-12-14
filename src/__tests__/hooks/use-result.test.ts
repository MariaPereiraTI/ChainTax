import { renderHook, waitFor } from '@testing-library/react-native';
import { act } from 'react';

import { fetchCosting, fetchWalletEvents } from '@/api/client';
import { sampleWalletEvents } from '@/api/sample-data';
import type { CostingMethod, CostingResponse } from '@/api/types';
import { useResult } from '@/hooks/use-result';
import { readLedger } from '@/lib/ledger-store';
import { ApiRequestError } from '@/api/errors';
import { clearHistoryCache } from '@/lib/history-cache';

jest.mock('@/api/client');
jest.mock('@/lib/ledger-store', () => ({ ...jest.requireActual('@/lib/ledger-store'), readLedger: jest.fn() }));

const ADDRESS = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v';
const events = jest.mocked(fetchWalletEvents);
const costing = jest.mocked(fetchCosting);

function result(method: CostingMethod, lo: string): CostingResponse {
  return {
    method,
    events: 1,
    assets: [],
    questions: [],
    skipped: [],
    total: { gain: { lo, hi: '32.000000' }, sales: 1, known: 1, unknown: [], complete: true },
  };
}

const base = sampleWalletEvents(ADDRESS);
const PAGE = { ...base, next_cursor: null, page: { ...base.page, history_complete: true } };

beforeEach(() => {
  clearHistoryCache();
  jest.resetAllMocks();
  events.mockResolvedValue(PAGE);
  jest.mocked(readLedger).mockResolvedValue([]);
  costing.mockImplementation(async (body) => result(body.method, body.method === 'fifo' ? '20.000000' : '22.000000'));
});

it('costs the same history under both methods', async () => {
  const { result: hook } = await renderHook(() => useResult(ADDRESS));

  await waitFor(() => expect(hook.current.state.status).toBe('ready'));
  const state = hook.current.state;
  if (state.status !== 'ready') throw new Error('not ready');
  expect(state.byMethod.fifo.total.gain?.lo).toBe('20.000000');
  expect(state.byMethod.average_cost.total.gain?.lo).toBe('22.000000');
  expect(state.historyComplete).toBe(true);
  expect(costing).toHaveBeenCalledTimes(2);
  expect(costing.mock.calls.every(([body]) => body.network === PAGE.network)).toBe(true);
});

it('shows an error when the costing is refused', async () => {
  costing.mockRejectedValue(new Error('offline'));

  const { result: hook } = await renderHook(() => useResult(ADDRESS));

  await waitFor(() => expect(hook.current.state.status).toBe('error'));
});

it('costs again with the history already read, so an answer given meanwhile narrows the range', async () => {
  const { result: hook } = await renderHook(() => useResult(ADDRESS));
  await waitFor(() => expect(hook.current.state.status).toBe('ready'));
  costing.mockImplementation(async (body) => result(body.method, '30.000000'));

  await act(async () => {
    hook.current.refresh();
  });

  await waitFor(() => {
    const state = hook.current.state;
    expect(state.status === 'ready' && state.byMethod.fifo.total.gain?.lo).toBe('30.000000');
  });
  expect(events).toHaveBeenCalledTimes(1);
  expect(costing).toHaveBeenCalledTimes(4);
});

it('keeps the result on screen when costing again fails', async () => {
  const { result: hook } = await renderHook(() => useResult(ADDRESS));
  await waitFor(() => expect(hook.current.state.status).toBe('ready'));
  costing.mockRejectedValue(new Error('offline'));

  await act(async () => {
    hook.current.refresh();
  });

  expect(hook.current.state.status).toBe('ready');
});

it('waits out the API request limit on a costing call and then shows the result', async () => {
  const tooMany = new ApiRequestError('http', 'HTTP 429', { status: 429, code: 'rate_limited', retryAfterSeconds: 1 });
  costing.mockRejectedValueOnce(tooMany);

  const { result: hook } = await renderHook(() => useResult(ADDRESS));

  await waitFor(() => expect(hook.current.state.status).toBe('ready'), { timeout: 4000 });
  expect(events).toHaveBeenCalledTimes(1);
  expect(costing).toHaveBeenCalledTimes(3);
});
