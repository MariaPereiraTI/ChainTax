import { fetchWalletEvents } from '@/api/client';
import { ApiRequestError } from '@/api/errors';
import type { WalletEventsResponse, WalletTransaction } from '@/api/types';
import { clearHistoryCache, readCachedHistory, storeFirstPage } from '@/lib/history-cache';
import { MAX_RATE_LIMIT_RETRIES, MAX_RATE_LIMIT_WAIT_SECONDS, readWholeHistory } from '@/lib/read-history';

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

function page(signatures: string[], nextCursor: string | null, historyComplete = nextCursor === null): WalletEventsResponse {
  return {
    address: ADDRESS,
    network: 'devnet',
    transactions: signatures.map(transaction),
    page: { from: null, to: null, history_complete: historyComplete, unavailable_count: 0, failed_decode_count: 0 },
    next_cursor: nextCursor,
  };
}

const signal = () => new AbortController().signal;

beforeEach(() => {
  clearHistoryCache();
  fetchMock.mockReset();
});

describe('readWholeHistory', () => {
  it('returns the pages as served, the ones already cached first', async () => {
    const cachedFirst = page(['a'], 'c2');
    const next = page(['b'], null);
    storeFirstPage(ADDRESS, cachedFirst);
    fetchMock.mockResolvedValueOnce(next);

    const history = await readWholeHistory(ADDRESS, signal());

    expect(history.pages).toEqual([cachedFirst, next]);
  });

  it('reads every page from the start when nothing was read before', async () => {
    fetchMock.mockResolvedValueOnce(page(['a'], 'c2')).mockResolvedValueOnce(page(['b'], null));

    const history = await readWholeHistory(ADDRESS, signal());

    expect(history.transactions.map((item) => item.signature)).toEqual(['a', 'b']);
    expect(history.complete).toBe(true);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('asks for nothing when the whole history was already read a moment ago', async () => {
    fetchMock.mockResolvedValueOnce(page(['a'], null));
    await readWholeHistory(ADDRESS, signal());
    fetchMock.mockClear();

    const again = await readWholeHistory(ADDRESS, signal());

    expect(fetchMock).not.toHaveBeenCalled();
    expect(again).toMatchObject({ complete: true, network: 'devnet' });
    expect(again.transactions.map((item) => item.signature)).toEqual(['a']);
  });

  it('continues from the pages the wallet screen loaded and asks only for the rest', async () => {
    storeFirstPage(ADDRESS, page(['a', 'b'], 'c2'));
    fetchMock.mockResolvedValueOnce(page(['c'], null));

    const history = await readWholeHistory(ADDRESS, signal());

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledWith(ADDRESS, { cursor: 'c2', limit: 20 }, expect.anything());
    expect(history.transactions.map((item) => item.signature)).toEqual(['a', 'b', 'c']);
    expect(history.complete).toBe(true);
  });

  it('does not report a history as complete when the API said it was not', async () => {
    fetchMock.mockResolvedValueOnce(page(['a'], null, false));

    expect((await readWholeHistory(ADDRESS, signal())).complete).toBe(false);
  });

  it('keeps nothing from a read that was cancelled', async () => {
    const controller = new AbortController();
    fetchMock.mockImplementationOnce(async () => {
      controller.abort();
      return page(['a'], 'c2');
    });

    await readWholeHistory(ADDRESS, controller.signal);

    expect(readCachedHistory(ADDRESS)).toBeNull();
  });

  it('reports pages only for what it asked the API', async () => {
    storeFirstPage(ADDRESS, page(['a'], 'c2'));
    fetchMock.mockResolvedValueOnce(page(['b'], null));
    const onPage = jest.fn();

    await readWholeHistory(ADDRESS, signal(), onPage);

    expect(onPage).toHaveBeenCalledTimes(1);
    expect(onPage).toHaveBeenCalledWith(1);
  });
});

describe('readWholeHistory and the API request limit', () => {
  const tooMany = (seconds?: number) =>
    new ApiRequestError('http', 'HTTP 429', { status: 429, code: 'rate_limited', retryAfterSeconds: seconds });

  beforeEach(() => jest.useFakeTimers());
  afterEach(() => jest.useRealTimers());

  it('waits for the pause the API asked for and goes on, without losing the pages already read', async () => {
    fetchMock
      .mockResolvedValueOnce(page(['a'], 'c2'))
      .mockRejectedValueOnce(tooMany(5))
      .mockResolvedValueOnce(page(['b'], null));
    const onWait = jest.fn();

    const reading = readWholeHistory(ADDRESS, signal(), undefined, onWait);
    await jest.advanceTimersByTimeAsync(5_300);
    const history = await reading;

    expect(history.transactions.map((item) => item.signature)).toEqual(['a', 'b']);
    expect(history.complete).toBe(true);
    expect(onWait.mock.calls).toEqual([[5], [null]]);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock).toHaveBeenLastCalledWith(ADDRESS, { cursor: 'c2', limit: 20 }, expect.anything());
  });

  it('gives up after a few pauses and keeps what it read for the next try', async () => {
    fetchMock.mockResolvedValueOnce(page(['a'], 'c2'));
    for (let i = 0; i <= MAX_RATE_LIMIT_RETRIES; i += 1) {
      fetchMock.mockRejectedValueOnce(tooMany(1));
    }

    const reading = readWholeHistory(ADDRESS, signal());
    const outcome = reading.catch((error: unknown) => error);
    await jest.advanceTimersByTimeAsync(10_000);

    expect(await outcome).toMatchObject({ code: 'rate_limited' });
    expect(readCachedHistory(ADDRESS)).toMatchObject({ nextCursor: 'c2', historyComplete: false });
    expect(readCachedHistory(ADDRESS)?.transactions.map((item) => item.signature)).toEqual(['a']);
  });

  it('does not sit out a pause longer than it is willing to, and says so at once', async () => {
    fetchMock.mockRejectedValueOnce(tooMany(MAX_RATE_LIMIT_WAIT_SECONDS + 1));

    await expect(readWholeHistory(ADDRESS, signal())).rejects.toMatchObject({ code: 'rate_limited' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('does not wait when the API gave no number of seconds', async () => {
    fetchMock.mockRejectedValueOnce(tooMany());

    await expect(readWholeHistory(ADDRESS, signal())).rejects.toMatchObject({ code: 'rate_limited' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('does not wait for any other error', async () => {
    fetchMock.mockRejectedValueOnce(new ApiRequestError('network', 'offline'));

    await expect(readWholeHistory(ADDRESS, signal())).rejects.toMatchObject({ kind: 'network' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('stops waiting when the screen is closed', async () => {
    const controller = new AbortController();
    fetchMock.mockRejectedValueOnce(tooMany(30));

    const outcome = readWholeHistory(ADDRESS, controller.signal).catch((error: unknown) => error);
    await jest.advanceTimersByTimeAsync(1_000);
    controller.abort();
    await jest.advanceTimersByTimeAsync(0);

    expect(await outcome).toMatchObject({ code: 'rate_limited' });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(readCachedHistory(ADDRESS)).toBeNull();
  });
});
