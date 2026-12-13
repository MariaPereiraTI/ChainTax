import { fetchWalletEvents } from '@/api/client';
import type { WalletEventsResponse, WalletTransaction } from '@/api/types';
import { clearHistoryCache, readCachedHistory, storeFirstPage } from '@/lib/history-cache';
import { readWholeHistory } from '@/lib/read-history';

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
