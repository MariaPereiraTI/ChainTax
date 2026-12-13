import { act, renderHook, waitFor } from '@testing-library/react-native';

import { fetchWalletEvents } from '@/api/client';
import { ApiRequestError } from '@/api/errors';
import type { WalletEventsResponse, WalletTransaction } from '@/api/types';
import { PAGE_SIZE, useWalletTimeline } from '@/hooks/use-wallet-timeline';
import { clearHistoryCache, readCachedHistory } from '@/lib/history-cache';

jest.mock('@/api/client', () => ({ fetchWalletEvents: jest.fn() }));

const fetchMock = jest.mocked(fetchWalletEvents);
const ADDRESS = 'So11111111111111111111111111111111111111112';

function transaction(signature: string): WalletTransaction {
  return {
    signature,
    slot: 1,
    block_time: '2026-11-03T12:00:00Z',
    succeeded: true,
    kind: 'payment',
    events: [],
    fee: null,
    raw_hash: '0'.repeat(64),
  };
}

function page(
  signatures: string[],
  nextCursor: string | null,
  range: { from: string; to: string },
): WalletEventsResponse {
  return {
    address: ADDRESS,
    network: 'devnet',
    transactions: signatures.map(transaction),
    page: {
      ...range,
      history_complete: nextCursor === null,
      unavailable_count: 0,
      failed_decode_count: 0,
    },
    next_cursor: nextCursor,
  };
}

const FIRST_PAGE = page(['a', 'b'], 'cursor-2', { from: '2026-11-01T00:00:00Z', to: '2026-11-30T00:00:00Z' });
const SECOND_PAGE = page(['b', 'c'], null, { from: '2026-10-01T00:00:00Z', to: '2026-10-31T00:00:00Z' });

function readyState(result: { current: ReturnType<typeof useWalletTimeline> }) {
  const { state } = result.current;
  if (state.status !== 'ready') {
    throw new Error(`expected a ready state, got ${state.status}`);
  }
  return state;
}

function signatures(result: { current: ReturnType<typeof useWalletTimeline> }) {
  return readyState(result).transactions.map((item) => item.signature);
}

beforeEach(() => {
  clearHistoryCache();
  fetchMock.mockReset();
});

afterEach(() => {
  jest.useRealTimers();
});

it('loads the first page and exposes its coverage', async () => {
  fetchMock.mockResolvedValueOnce(FIRST_PAGE);
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));

  await waitFor(() => expect(result.current.state.status).toBe('ready'));
  expect(signatures(result)).toEqual(['a', 'b']);
  expect(readyState(result).coverage).toEqual({
    from: '2026-11-01T00:00:00Z',
    to: '2026-11-30T00:00:00Z',
    historyComplete: false,
    unreadableCount: 0,
  });
  expect(fetchMock).toHaveBeenCalledWith(ADDRESS, { limit: PAGE_SIZE }, expect.anything());
});

it('shows the error of a failed first page and starts over on reload', async () => {
  fetchMock.mockRejectedValueOnce(new ApiRequestError('network', 'offline'));
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('error'));

  fetchMock.mockResolvedValueOnce(FIRST_PAGE);
  await act(async () => result.current.reload());

  await waitFor(() => expect(result.current.state.status).toBe('ready'));
  expect(fetchMock).toHaveBeenCalledTimes(2);
});

it('appends the next page without duplicates and extends the coverage back in time', async () => {
  fetchMock.mockResolvedValueOnce(FIRST_PAGE).mockResolvedValueOnce(SECOND_PAGE);
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));

  await act(async () => result.current.loadMore());

  await waitFor(() => expect(signatures(result)).toEqual(['a', 'b', 'c']));
  const state = readyState(result);
  expect(state.nextCursor).toBeNull();
  expect(state.loadMore).toEqual({ status: 'idle' });
  expect(state.coverage).toEqual({
    from: '2026-10-01T00:00:00Z',
    to: '2026-11-30T00:00:00Z',
    historyComplete: true,
    unreadableCount: 0,
  });
  expect(fetchMock).toHaveBeenLastCalledWith(ADDRESS, { cursor: 'cursor-2', limit: PAGE_SIZE }, expect.anything());
});

it('adds up the unreadable transactions of every page', async () => {
  const withUnreadable = (base: WalletEventsResponse, unavailable: number, failed: number) => ({
    ...base,
    page: { ...base.page, unavailable_count: unavailable, failed_decode_count: failed },
  });
  fetchMock
    .mockResolvedValueOnce(withUnreadable(FIRST_PAGE, 2, 1))
    .mockResolvedValueOnce(withUnreadable(SECOND_PAGE, 0, 4));
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));
  expect(readyState(result).coverage.unreadableCount).toBe(3);

  await act(async () => result.current.loadMore());

  await waitFor(() => expect(readyState(result).coverage.unreadableCount).toBe(7));
});

it('requests the next page only once while it is loading', async () => {
  fetchMock.mockResolvedValueOnce(FIRST_PAGE).mockReturnValueOnce(new Promise(() => {}));
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));

  await act(async () => {
    result.current.loadMore();
    result.current.loadMore();
  });

  expect(readyState(result).loadMore).toEqual({ status: 'loading' });
  expect(fetchMock).toHaveBeenCalledTimes(2);
});

it('does nothing when there is no next page', async () => {
  fetchMock.mockResolvedValueOnce(SECOND_PAGE);
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));

  await act(async () => result.current.loadMore());

  expect(fetchMock).toHaveBeenCalledTimes(1);
});

it('keeps the loaded transactions when the next page fails, and retries', async () => {
  fetchMock
    .mockResolvedValueOnce(FIRST_PAGE)
    .mockRejectedValueOnce(new ApiRequestError('timeout', 'slow'))
    .mockResolvedValueOnce(SECOND_PAGE);
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));

  await act(async () => result.current.loadMore());
  await waitFor(() => expect(readyState(result).loadMore.status).toBe('error'));
  expect(signatures(result)).toEqual(['a', 'b']);
  expect(readyState(result).loadMore).toMatchObject({ retryBlocked: false });

  await act(async () => result.current.loadMore());
  await waitFor(() => expect(signatures(result)).toEqual(['a', 'b', 'c']));
});

it('blocks the retry until the Retry-After of a rate limit has passed', async () => {
  jest.useFakeTimers();
  const rateLimited = new ApiRequestError('http', 'HTTP 429', {
    status: 429,
    code: 'rate_limited',
    retryAfterSeconds: 30,
  });
  fetchMock.mockResolvedValueOnce(FIRST_PAGE).mockRejectedValueOnce(rateLimited).mockResolvedValueOnce(SECOND_PAGE);
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));

  await act(async () => result.current.loadMore());
  await waitFor(() => expect(readyState(result).loadMore).toMatchObject({ status: 'error', retryBlocked: true }));

  await act(async () => result.current.loadMore());
  expect(fetchMock).toHaveBeenCalledTimes(2);

  await act(async () => {
    jest.advanceTimersByTime(30_000);
  });
  expect(readyState(result).loadMore).toMatchObject({ status: 'error', retryBlocked: false });

  await act(async () => result.current.loadMore());
  await waitFor(() => expect(signatures(result)).toEqual(['a', 'b', 'c']));
});

it('starts over for a new address and ignores the answer for the old one', async () => {
  let resolveOld: (value: WalletEventsResponse) => void = () => {};
  fetchMock
    .mockReturnValueOnce(new Promise((resolve) => (resolveOld = resolve)))
    .mockResolvedValueOnce(SECOND_PAGE);
  const { result, rerender } = await renderHook(({ address }: { address: string }) => useWalletTimeline(address), {
    initialProps: { address: ADDRESS },
  });

  await rerender({ address: 'Other111111111111111111111111111111111111111' });
  await waitFor(() => expect(result.current.state.status).toBe('ready'));
  await act(async () => resolveOld(FIRST_PAGE));

  expect(signatures(result)).toEqual(['b', 'c']);
});

it('hands the pages it loaded to the screens that read the whole history', async () => {
  fetchMock.mockResolvedValueOnce(FIRST_PAGE).mockResolvedValueOnce(SECOND_PAGE);
  const { result } = await renderHook(() => useWalletTimeline(ADDRESS));
  await waitFor(() => expect(result.current.state.status).toBe('ready'));
  expect(readCachedHistory(ADDRESS)).toMatchObject({ nextCursor: 'cursor-2' });

  await act(async () => result.current.loadMore());
  await waitFor(() => expect(signatures(result)).toEqual(['a', 'b', 'c']));

  const cached = readCachedHistory(ADDRESS);
  expect(cached?.transactions.map((item) => item.signature)).toEqual(['a', 'b', 'c']);
  expect(cached?.nextCursor).toBeNull();
});
