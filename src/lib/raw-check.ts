import * as Crypto from 'expo-crypto';

import { fetchRawBody } from '@/api/client';
import { ApiRequestError, toApiRequestError, userMessageFor } from '@/api/errors';

const PREVIEW_CHARACTERS = 600;

/** What happened when the app asked the API for a stored response and hashed it again. */
export type RawCheck =
  | { status: 'matches'; bytes: number; preview: string }
  /** The bytes came back but do not hash to the name they were asked by. They are never shown. */
  | { status: 'mismatch'; bytes: number; actual: string }
  /** The API no longer keeps this response (it keeps them for 30 days). The hash stays valid. */
  | { status: 'gone' }
  | { status: 'error'; message: string };

function toHex(bytes: ArrayBuffer): string {
  return Array.from(new Uint8Array(bytes), (byte) => byte.toString(16).padStart(2, '0')).join('');
}

/** SHA-256 of the bytes, in lowercase hexadecimal, as the API writes every `raw_hash`. */
export async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  return toHex(await Crypto.digest(Crypto.CryptoDigestAlgorithm.SHA256, bytes));
}

function previewOf(bytes: ArrayBuffer): string {
  const text = new TextDecoder().decode(bytes);
  return text.length > PREVIEW_CHARACTERS ? `${text.slice(0, PREVIEW_CHARACTERS)}…` : text;
}

/**
 * Fetches the stored response a hash names and hashes it again on the device, so the user does
 * not have to trust the API's word that the bytes are the ones the number was made of.
 */
export async function checkRawResponse(hash: string, signal?: AbortSignal): Promise<RawCheck> {
  try {
    const bytes = await fetchRawBody(hash, { signal });
    const actual = await sha256Hex(bytes);
    if (actual !== hash) {
      return { status: 'mismatch', bytes: bytes.byteLength, actual };
    }
    return { status: 'matches', bytes: bytes.byteLength, preview: previewOf(bytes) };
  } catch (error) {
    const failure = toApiRequestError(error);
    if (failure instanceof ApiRequestError && failure.code === 'not_found') {
      return { status: 'gone' };
    }
    return { status: 'error', message: userMessageFor(failure) };
  }
}
