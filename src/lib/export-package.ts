import { File, Paths } from 'expo-file-system';

import { fetchExport } from '@/api/client';
import type { CostingMethod } from '@/api/types';
import { readLedger } from '@/lib/ledger-store';
import { readWholeHistory } from '@/lib/read-history';

/** The file name the API gives the package. It never carries the address. */
export const EXPORT_FILE_NAME = 'chaintax-export.zip';

export interface ExportedPackage {
  /** Where the ZIP was written, ready to hand to the share sheet. */
  uri: string;
  bytes: number;
}

/**
 * Builds the accountant's package of a wallet: the whole history as the API served it, the answers on
 * this device and the method the person is looking at. The API checks every stored response against its
 * hash before it goes in, so what comes back can be checked without the app and without the API.
 */
export async function exportAccountantPackage(
  address: string,
  method: CostingMethod,
  signal: AbortSignal,
  onWait?: (seconds: number | null) => void,
): Promise<ExportedPackage> {
  const history = await readWholeHistory(address, signal, undefined, onWait);
  const records = await readLedger();
  const zip = await fetchExport({ method, network: history.network, pages: history.pages, records }, { signal });

  const file = new File(Paths.cache, EXPORT_FILE_NAME);
  if (!file.exists) {
    file.create({ intermediates: true });
  }
  await file.write(zip);
  return { uri: file.uri, bytes: zip.byteLength };
}
