import { renderHook, waitFor } from '@testing-library/react-native';
import { act } from 'react';

import { fetchCosting, fetchWalletEvents, sealAnswer } from '@/api/client';
import { sampleWalletEvents } from '@/api/sample-data';
import { GENESIS_HASH, type LedgerRecord } from '@/api/types';
import { useQuestions } from '@/hooks/use-questions';
import { appendRecord, readLedger } from '@/lib/ledger-store';
import { ApiRequestError } from '@/api/errors';
import { clearHistoryCache } from '@/lib/history-cache';

jest.mock('@/api/client');
jest.mock('@/lib/ledger-store', () => ({
  ...jest.requireActual('@/lib/ledger-store'),
  readLedger: jest.fn(),
  appendRecord: jest.fn(),
}));

const ADDRESS = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v';
const events = jest.mocked(fetchWalletEvents);
const costing = jest.mocked(fetchCosting);
const seal = jest.mocked(sealAnswer);
const read = jest.mocked(readLedger);
const append = jest.mocked(appendRecord);

const base = sampleWalletEvents(ADDRESS);
const receiptTx = {
  ...base.transactions[0],
  kind: 'receipt' as const,
  events: [{ ...base.transactions[0].events[0], id: 'sig1:0', direction: 'in' as const, in_totals: true }],
};
const PAGE = { ...base, transactions: [receiptTx], next_cursor: null, page: { ...base.page, history_complete: true } };
const QUESTION = {
  id: 'q:sig1:0',
  event_id: 'sig1:0',
  asset: 'SOL',
  hypotheses: ['market_value', 'no_cost'] as ('market_value' | 'no_cost')[],
  state: 'open' as const,
  voi: '1.000000',
};

function sealed(value: string): LedgerRecord {
  return {
    schema_version: 'chaintax/1',
    type: 'answer',
    id: 'ans:0000000000000000',
    prev_hash: GENESIS_HASH,
    created_at: '2026-12-12T12:00:00Z',
    payload: { question_id: 'q:sig1:0', event_id: 'sig1:0', value },
    record_hash: 'a'.repeat(64),
  };
}

beforeEach(() => {
  clearHistoryCache();
  jest.resetAllMocks();
  events.mockResolvedValue(PAGE);
  read.mockResolvedValue([]);
  costing.mockResolvedValue({
    method: 'fifo',
    events: 1,
    assets: [],
    total: { gain: null, sales: 0, known: 0, unknown: [], complete: true },
    questions: [QUESTION],
    skipped: [],
  });
});

it('reads the history and lists the receipt the API asks about', async () => {
  const { result } = await renderHook(() => useQuestions(ADDRESS));

  await waitFor(() => expect(result.current.state.status).toBe('ready'));
  const state = result.current.state;
  if (state.status !== 'ready') throw new Error('not ready');
  expect(state.items).toHaveLength(1);
  expect(state.items[0].answer).toBeNull();
  expect(state.historyComplete).toBe(true);
  expect(costing).toHaveBeenCalledWith(
    expect.objectContaining({ method: 'fifo', network: PAGE.network, records: [] }),
    expect.anything(),
  );
});

it('follows the cursor until the whole history is read', async () => {
  events
    .mockResolvedValueOnce({ ...PAGE, next_cursor: 'c2', page: { ...PAGE.page, history_complete: false } })
    .mockResolvedValueOnce(PAGE);

  const { result } = await renderHook(() => useQuestions(ADDRESS));

  await waitFor(() => expect(result.current.state.status).toBe('ready'));
  expect(events).toHaveBeenCalledTimes(2);
  expect(events.mock.calls[1][1]).toMatchObject({ cursor: 'c2' });
});

it('seals an answer on top of the head, keeps it on the device and asks again', async () => {
  const record = sealed('no_cost');
  seal.mockResolvedValue(record);
  append.mockResolvedValue([record]);
  const { result } = await renderHook(() => useQuestions(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));

  await act(async () => {
    await result.current.answer('sig1:0', 'no_cost');
  });

  expect(seal).toHaveBeenCalledWith({ prev_hash: GENESIS_HASH, event_id: 'sig1:0', value: 'no_cost' });
  expect(append).toHaveBeenCalledWith(record);
  const state = result.current.state;
  if (state.status !== 'ready') throw new Error('not ready');
  expect(state.items[0].answer).toBe('no_cost');
  expect(state.saving).toBeNull();
  expect(state.saveError).toBeNull();
});

it('keeps the question and says so when the answer could not be sealed', async () => {
  seal.mockRejectedValue(new Error('offline'));
  const { result } = await renderHook(() => useQuestions(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));

  await act(async () => {
    await result.current.answer('sig1:0', 'no_cost');
  });

  const state = result.current.state;
  if (state.status !== 'ready') throw new Error('not ready');
  expect(state.saveError).toMatch(/Could not reach ChainTax/);
  expect(state.items[0].answer).toBeNull();
  expect(append).not.toHaveBeenCalled();
});

it('shows an error when the history cannot be read', async () => {
  events.mockRejectedValue(new Error('offline'));
  const { result } = await renderHook(() => useQuestions(ADDRESS));

  await waitFor(() => expect(result.current.state.status).toBe('error'));
});

it('waits out the API request limit on the costing call and then shows the questions', async () => {
  const tooMany = new ApiRequestError('http', 'HTTP 429', { status: 429, code: 'rate_limited', retryAfterSeconds: 1 });
  costing.mockRejectedValueOnce(tooMany);

  const { result: hook } = await renderHook(() => useQuestions(ADDRESS));

  await waitFor(() => expect(hook.current.state.status).toBe('ready'), { timeout: 4000 });
  expect(costing).toHaveBeenCalledTimes(2);
});
