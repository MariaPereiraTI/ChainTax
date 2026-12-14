import { GENESIS_HASH, type LedgerRecord } from '@/api/types';
import { appendRecord, headHash, LedgerStoreError, readLedger } from '@/lib/ledger-store';

// An in-memory file system: the real module needs a device.
const mockFiles = new Map<string, string>();
jest.mock('expo-file-system', () => ({
  Paths: { document: 'doc' },
  File: class {
    key: string;
    constructor(dir: string, name: string) {
      this.key = `${dir}/${name}`;
    }
    get exists() {
      return mockFiles.has(this.key);
    }
    create() {
      mockFiles.set(this.key, '');
    }
    async text() {
      return mockFiles.get(this.key) ?? '';
    }
    async write(content: string) {
      mockFiles.set(this.key, content);
    }
  },
}));

function record(id: string, prev: string, hash: string): LedgerRecord {
  return {
    schema_version: 'chaintax/1',
    type: 'answer',
    id,
    prev_hash: prev,
    created_at: '2026-12-12T12:00:00Z',
    payload: { event_id: 'sig:0', value: 'no_cost' },
    record_hash: hash,
  };
}

beforeEach(() => mockFiles.clear());

it('reads an empty chain when nothing was answered yet', async () => {
  expect(await readLedger()).toEqual([]);
  expect(headHash([])).toBe(GENESIS_HASH);
});

it('keeps each sealed record after the last one and exposes the head', async () => {
  const first = record('ans:1', GENESIS_HASH, 'a'.repeat(64));
  const second = record('ans:2', first.record_hash, 'b'.repeat(64));

  await appendRecord(first);
  const chain = await appendRecord(second);

  expect(chain.map((item) => item.id)).toEqual(['ans:1', 'ans:2']);
  expect((await readLedger()).map((item) => item.id)).toEqual(['ans:1', 'ans:2']);
  expect(headHash(chain)).toBe('b'.repeat(64));
});

it('refuses a record sealed on top of another head', async () => {
  await appendRecord(record('ans:1', GENESIS_HASH, 'a'.repeat(64)));

  await expect(appendRecord(record('ans:2', 'f'.repeat(64), 'b'.repeat(64)))).rejects.toBeInstanceOf(
    LedgerStoreError,
  );
  expect(await readLedger()).toHaveLength(1);
});

it('refuses to read, and never overwrites, a file that is not a chain', async () => {
  mockFiles.set('doc/chaintax-ledger.json', '{"not":"a chain"}');

  await expect(readLedger()).rejects.toBeInstanceOf(LedgerStoreError);
  await expect(appendRecord(record('ans:1', GENESIS_HASH, 'a'.repeat(64)))).rejects.toBeInstanceOf(LedgerStoreError);
  expect(mockFiles.get('doc/chaintax-ledger.json')).toBe('{"not":"a chain"}');
});

it('refuses a file that is not JSON', async () => {
  mockFiles.set('doc/chaintax-ledger.json', 'oops');

  await expect(readLedger()).rejects.toBeInstanceOf(LedgerStoreError);
});
