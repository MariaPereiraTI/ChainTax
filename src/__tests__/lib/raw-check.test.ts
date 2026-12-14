import { fetchRawBody } from '@/api/client';
import { ApiRequestError } from '@/api/errors';
import { checkRawResponse, sha256Hex } from '@/lib/raw-check';

jest.mock('@/api/client', () => ({ fetchRawBody: jest.fn() }));
// The real digest is native code. The stand-in knows one input, "abc", and the published SHA-256 of
// it, so these tests check the comparison and the hex encoding, not the algorithm.
const ABC_HASH = 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad';
jest.mock('expo-crypto', () => ({
  CryptoDigestAlgorithm: { SHA256: 'SHA-256' },
  digest: async (_algorithm: string, data: ArrayBuffer) => {
    const isAbc = new TextDecoder().decode(data) === 'abc';
    const hex = isAbc ? ABC_HASH : 'f'.repeat(64);
    return new Uint8Array(hex.match(/../g)!.map((pair) => parseInt(pair, 16))).buffer;
  },
}));

const mockedFetch = jest.mocked(fetchRawBody);

function bytesOf(text: string): ArrayBuffer {
  const bytes = new TextEncoder().encode(text);
  return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
}

const BODY = 'abc';
const BODY_HASH = ABC_HASH;

describe('checkRawResponse', () => {
  beforeEach(() => mockedFetch.mockReset());

  it('hashes like the API does, in lowercase hexadecimal', async () => {
    expect(await sha256Hex(bytesOf(BODY))).toBe(BODY_HASH);
  });

  it('confirms bytes that hash to the name they were asked by', async () => {
    mockedFetch.mockResolvedValue(bytesOf(BODY));

    expect(await checkRawResponse(BODY_HASH)).toEqual({ status: 'matches', bytes: BODY.length, preview: BODY });
  });

  it('refuses bytes that do not hash to the name, and never shows them', async () => {
    mockedFetch.mockResolvedValue(bytesOf('abd'));

    const check = await checkRawResponse(BODY_HASH);

    expect(check.status).toBe('mismatch');
    expect(JSON.stringify(check)).not.toContain('abd');
  });

  it('says the response is gone when the API no longer keeps it', async () => {
    mockedFetch.mockRejectedValue(new ApiRequestError('http', 'HTTP 404', { status: 404, code: 'not_found' }));

    expect(await checkRawResponse(BODY_HASH)).toEqual({ status: 'gone' });
  });

  it('turns any other failure into a message for the user', async () => {
    mockedFetch.mockRejectedValue(new ApiRequestError('network', 'offline'));

    expect(await checkRawResponse(BODY_HASH)).toEqual({
      status: 'error',
      message: 'Could not reach ChainTax. Check your connection and try again.',
    });
  });
});
