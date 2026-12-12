import { File, Paths } from 'expo-file-system';

import { GENESIS_HASH, type LedgerRecord } from '@/api/types';

const LEDGER_FILE_NAME = 'chaintax-ledger.json';

/** The file exists but is not a chain this app wrote. It is never overwritten. */
export class LedgerStoreError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'LedgerStoreError';
  }
}

function ledgerFile(): File {
  return new File(Paths.document, LEDGER_FILE_NAME);
}

function isRecordLike(value: unknown): value is LedgerRecord {
  if (typeof value !== 'object' || value === null) {
    return false;
  }
  const record = value as Record<string, unknown>;
  return (
    typeof record.id === 'string' &&
    typeof record.prev_hash === 'string' &&
    typeof record.record_hash === 'string' &&
    typeof record.payload === 'object' &&
    record.payload !== null
  );
}

/** The chain kept on the device, oldest first. An empty list when nothing was answered yet. */
export async function readLedger(): Promise<LedgerRecord[]> {
  const file = ledgerFile();
  if (!file.exists) {
    return [];
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(await file.text());
  } catch {
    throw new LedgerStoreError('The ledger file on this device could not be read.');
  }
  if (!Array.isArray(parsed) || !parsed.every(isRecordLike)) {
    throw new LedgerStoreError('The ledger file on this device is not a valid chain.');
  }
  return parsed;
}

/** `record_hash` of the last record, or the genesis hash of an empty chain. */
export function headHash(records: LedgerRecord[]): string {
  return records.length === 0 ? GENESIS_HASH : records[records.length - 1].record_hash;
}

/** Adds one sealed record to the end of the chain and returns the whole chain. */
export async function appendRecord(record: LedgerRecord): Promise<LedgerRecord[]> {
  const records = await readLedger();
  if (record.prev_hash !== headHash(records)) {
    // The answer was sealed on top of another head: keeping it would break the chain.
    throw new LedgerStoreError('The ledger changed while the answer was being sealed. Answer again.');
  }
  const next = [...records, record];
  const file = ledgerFile();
  if (!file.exists) {
    file.create({ intermediates: true });
  }
  await file.write(JSON.stringify(next));
  return next;
}
