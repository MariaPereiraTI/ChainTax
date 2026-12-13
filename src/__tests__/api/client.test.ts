import { fetchCosting, fetchRawBody, fetchWalletEvents, sealAnswer } from '@/api/client';
import type { ApiConfig } from '@/api/config';
import { ApiRequestError } from '@/api/errors';
import { sampleWalletEvents } from '@/api/sample-data';

const ADDRESS = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v';
const LIVE_CONFIG: ApiConfig = { baseUrl: 'https://api.test', useSampleData: false, network: 'devnet' };

function jsonResponse(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

async function captureError(promise: Promise<unknown>): Promise<ApiRequestError> {
  try {
    await promise;
  } catch (error) {
    if (error instanceof ApiRequestError) {
      return error;
    }
    throw error;
  }
  throw new Error('expected the request to fail');
}

describe('fetchWalletEvents', () => {
  it('returns synthetic data without calling the network in sample mode', async () => {
    const fetchImpl = jest.fn();
    const data = await fetchWalletEvents(ADDRESS, {}, {
      config: { baseUrl: '', useSampleData: true, network: 'devnet' },
      fetchImpl,
    });
    expect(data.address).toBe(ADDRESS);
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it('fails with a config error when the API URL is missing', async () => {
    const error = await captureError(
      fetchWalletEvents(ADDRESS, {}, { config: { baseUrl: '', useSampleData: false, network: 'devnet' } }),
    );
    expect(error.kind).toBe('config');
  });

  it('calls the v1 events path with the query and returns the body', async () => {
    const body = sampleWalletEvents(ADDRESS);
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(200, body));

    const data = await fetchWalletEvents(ADDRESS, { cursor: 'a b', limit: 20 }, { config: LIVE_CONFIG, fetchImpl });

    expect(fetchImpl).toHaveBeenCalledWith(
      `https://api.test/v1/wallets/${ADDRESS}/events?cursor=a%20b&limit=20`,
      expect.objectContaining({ headers: { Accept: 'application/json' } }),
    );
    expect(data).toEqual(body);
  });

  it('maps an API error body and the Retry-After header', async () => {
    const fetchImpl = jest
      .fn()
      .mockResolvedValue(
        jsonResponse(429, { error: { code: 'rate_limited', message: 'slow down' } }, { 'Retry-After': '12' }),
      );

    const error = await captureError(fetchWalletEvents(ADDRESS, {}, { config: LIVE_CONFIG, fetchImpl }));

    expect(error).toMatchObject({ kind: 'http', status: 429, code: 'rate_limited', retryAfterSeconds: 12 });
  });

  it('ignores an unknown error code instead of trusting it', async () => {
    const fetchImpl = jest
      .fn()
      .mockResolvedValue(jsonResponse(500, { error: { code: 'surprise', message: 'x' } }));

    const error = await captureError(fetchWalletEvents(ADDRESS, {}, { config: LIVE_CONFIG, fetchImpl }));

    expect(error).toMatchObject({ kind: 'http', status: 500, code: undefined });
  });

  it('rejects a 200 body that does not match the contract', async () => {
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(200, { hello: 'world' }));

    const error = await captureError(fetchWalletEvents(ADDRESS, {}, { config: LIVE_CONFIG, fetchImpl }));

    expect(error.kind).toBe('invalid_response');
  });

  it('reports a network failure', async () => {
    const fetchImpl = jest.fn().mockRejectedValue(new TypeError('Network request failed'));

    const error = await captureError(fetchWalletEvents(ADDRESS, {}, { config: LIVE_CONFIG, fetchImpl }));

    expect(error.kind).toBe('network');
  });

  it('reports a timeout when the API does not answer in time', async () => {
    jest.useFakeTimers();
    const fetchImpl: typeof fetch = (_input, init) =>
      new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(new Error('aborted')));
      });

    const pending = captureError(fetchWalletEvents(ADDRESS, {}, { config: LIVE_CONFIG, fetchImpl }));
    jest.runAllTimers();
    const error = await pending;
    jest.useRealTimers();

    expect(error.kind).toBe('timeout');
  });

  it('refuses a page from another network than the one the app is set for', async () => {
    const mainnetPage = { ...sampleWalletEvents(ADDRESS), network: 'mainnet-beta' };
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(200, mainnetPage));

    const error = await captureError(fetchWalletEvents(ADDRESS, {}, { config: LIVE_CONFIG, fetchImpl }));

    expect(error.kind).toBe('wrong_network');
  });

  it('accepts mainnet pages only when the app is set for mainnet', async () => {
    const mainnetPage = { ...sampleWalletEvents(ADDRESS), network: 'mainnet-beta' };
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(200, mainnetPage));

    const data = await fetchWalletEvents(ADDRESS, {}, {
      config: { ...LIVE_CONFIG, network: 'mainnet-beta' },
      fetchImpl,
    });

    expect(data.network).toBe('mainnet-beta');
  });

  it('fails with a config error, without calling the API, when the app network is invalid', async () => {
    const fetchImpl = jest.fn();

    const error = await captureError(
      fetchWalletEvents(ADDRESS, {}, { config: { ...LIVE_CONFIG, network: null }, fetchImpl }),
    );

    expect(error.kind).toBe('config');
    expect(fetchImpl).not.toHaveBeenCalled();
  });
});

describe('fetchCosting and sealAnswer', () => {
  const RECORD = {
    schema_version: 'chaintax/1',
    type: 'answer',
    id: 'ans:0000000000000000',
    prev_hash: '0'.repeat(64),
    created_at: '2026-12-12T12:00:00Z',
    payload: { question_id: 'q:s:0', event_id: 's:0', value: 'no_cost' },
    record_hash: 'a'.repeat(64),
  };

  it('posts the pages and the chain and returns the queue of questions', async () => {
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(200, { method: 'fifo', events: 1, questions: [], skipped: [] }));

    const result = await fetchCosting({ method: 'fifo', network: 'devnet', transactions: [], records: [] }, { config: LIVE_CONFIG, fetchImpl });

    expect(result.questions).toEqual([]);
    const [url, init] = fetchImpl.mock.calls[0];
    expect(url).toBe('https://api.test/v1/costing');
    expect(init.method).toBe('POST');
    expect(JSON.parse(init.body)).toEqual({ method: 'fifo', network: 'devnet', transactions: [], records: [] });
  });

  it('seals an answer on top of the last record of the device', async () => {
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(200, RECORD));

    const sealed = await sealAnswer({ prev_hash: '0'.repeat(64), event_id: 's:0', value: 'no_cost' }, { config: LIVE_CONFIG, fetchImpl });

    expect(sealed.record_hash).toBe('a'.repeat(64));
    expect(JSON.parse(fetchImpl.mock.calls[0][1].body).value).toBe('no_cost');
  });

  it('keeps the error code of a refused answer', async () => {
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(400, { error: { code: 'invalid_answer', message: 'x' } }));

    const error = await captureError(sealAnswer({ prev_hash: 'x', event_id: 's:0', value: 'no_cost' }, { config: LIVE_CONFIG, fetchImpl }));

    expect(error.code).toBe('invalid_answer');
  });

  it('refuses an answer that is not a sealed record', async () => {
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(200, { ok: true }));

    const error = await captureError(sealAnswer({ prev_hash: 'x', event_id: 's:0', value: 'no_cost' }, { config: LIVE_CONFIG, fetchImpl }));

    expect(error.kind).toBe('invalid_response');
  });

  it('fails with a config error in sample mode instead of calling the network', async () => {
    const fetchImpl = jest.fn();

    const error = await captureError(fetchCosting({ method: 'fifo', network: 'devnet', transactions: [], records: [] }, { config: { baseUrl: '', useSampleData: true, network: 'devnet' }, fetchImpl }));

    expect(error.kind).toBe('config');
    expect(fetchImpl).not.toHaveBeenCalled();
  });
});

describe('fetchRawBody', () => {
  const HASH = 'a'.repeat(64);

  it('returns the stored bytes untouched', async () => {
    const fetchImpl = jest.fn().mockResolvedValue(new Response('{"raw":true}', { status: 200 }));

    const bytes = await fetchRawBody(HASH, { config: LIVE_CONFIG, fetchImpl });

    expect(new TextDecoder().decode(bytes)).toBe('{"raw":true}');
    expect(fetchImpl.mock.calls[0][0]).toBe(`https://api.test/v1/raw/${HASH}`);
  });

  it('reports a response the API no longer keeps as not_found', async () => {
    const fetchImpl = jest.fn().mockResolvedValue(jsonResponse(404, { error: { code: 'not_found', message: 'x' } }));

    const error = await captureError(fetchRawBody(HASH, { config: LIVE_CONFIG, fetchImpl }));

    expect(error.code).toBe('not_found');
  });
});
