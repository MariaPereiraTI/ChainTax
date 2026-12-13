import { fetchExport } from '@/api/client';
import type { LedgerRecord, WalletEventsResponse } from '@/api/types';
import { exportAccountantPackage } from '@/lib/export-package';
import { readLedger } from '@/lib/ledger-store';
import { readWholeHistory } from '@/lib/read-history';

const mockFiles = new Map<string, ArrayBuffer>();
jest.mock('expo-file-system', () => ({
  Paths: { cache: 'cache' },
  File: class {
    key: string;
    constructor(dir: string, name: string) {
      this.key = `${dir}/${name}`;
    }
    get uri() {
      return `file:///${this.key}`;
    }
    get exists() {
      return mockFiles.has(this.key);
    }
    create() {
      mockFiles.set(this.key, new ArrayBuffer(0));
    }
    async write(content: ArrayBuffer) {
      mockFiles.set(this.key, content);
    }
  },
}));
jest.mock('@/api/client', () => ({ fetchExport: jest.fn() }));
jest.mock('@/lib/ledger-store', () => ({ readLedger: jest.fn() }));
jest.mock('@/lib/read-history', () => ({ readWholeHistory: jest.fn() }));

const ADDRESS = 'So11111111111111111111111111111111111111112';
const PAGES = [
  { address: ADDRESS, network: 'devnet', transactions: [], page: {}, next_cursor: 'c2' },
  { address: ADDRESS, network: 'devnet', transactions: [], page: {}, next_cursor: null },
] as unknown as WalletEventsResponse[];
const RECORDS = [{ id: 'ans_1' }] as unknown as LedgerRecord[];
const signal = new AbortController().signal;

beforeEach(() => {
  mockFiles.clear();
  jest.mocked(readWholeHistory).mockResolvedValue({ network: 'devnet', transactions: [], pages: PAGES, complete: true });
  jest.mocked(readLedger).mockResolvedValue(RECORDS);
  jest.mocked(fetchExport).mockResolvedValue(new Uint8Array([80, 75, 3, 4]).buffer);
});

it('sends the pages as served, the answers on the device and the chosen method', async () => {
  await exportAccountantPackage(ADDRESS, 'average_cost', signal);

  expect(fetchExport).toHaveBeenCalledWith(
    { method: 'average_cost', network: 'devnet', pages: PAGES, records: RECORDS },
    { signal },
  );
});

it('writes the ZIP under a name that does not carry the address', async () => {
  const built = await exportAccountantPackage(ADDRESS, 'fifo', signal);

  expect(built.uri).toBe('file:///cache/chaintax-export.zip');
  expect(built.uri).not.toContain(ADDRESS);
  expect(built.bytes).toBe(4);
  expect(new Uint8Array(mockFiles.get('cache/chaintax-export.zip')!)).toEqual(new Uint8Array([80, 75, 3, 4]));
});

it('does not write anything when the API refuses the package', async () => {
  jest.mocked(fetchExport).mockRejectedValue(new Error('refused'));

  await expect(exportAccountantPackage(ADDRESS, 'fifo', signal)).rejects.toThrow('refused');
  expect(mockFiles.size).toBe(0);
});
