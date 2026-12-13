import { readApiConfig, type ApiConfig } from './config';
import { ApiRequestError } from './errors';
import { sampleWalletEvents } from './sample-data';
import type {
  AnswerValue,
  ApiErrorBody,
  ApiErrorCode,
  CostingMethod,
  CostingResponse,
  LedgerRecord,
  Network,
  WalletEventsQuery,
  WalletEventsResponse,
  WalletTransaction,
} from './types';

/** The API host cuts responses at 30 s; the client waits a little longer before giving up. */
export const REQUEST_TIMEOUT_MS = 35_000;

const API_ERROR_CODES: readonly ApiErrorCode[] = [
  'invalid_address',
  'invalid_cursor',
  'invalid_limit',
  'invalid_answer',
  'invalid_request',
  'invalid_ledger',
  'invalid_hash',
  'not_found',
  'raw_body_corrupt',
  'rate_limited',
  'upstream_unavailable',
  'internal',
];

interface RequestOptions {
  signal?: AbortSignal;
  config?: ApiConfig;
  fetchImpl?: typeof fetch;
}

/** Calls GET /v1/wallets/{address}/events (docs/api-v1.md). */
export async function fetchWalletEvents(
  address: string,
  query: WalletEventsQuery = {},
  options: RequestOptions = {},
): Promise<WalletEventsResponse> {
  const config = options.config ?? readApiConfig();
  if (config.useSampleData) {
    return sampleWalletEvents(address, query.cursor);
  }
  if (!config.baseUrl) {
    throw new ApiRequestError('config', 'EXPO_PUBLIC_CHAINTAX_API_URL is not set');
  }
  if (config.network === null) {
    throw new ApiRequestError('config', 'EXPO_PUBLIC_CHAINTAX_NETWORK must be devnet or mainnet-beta');
  }

  const url = `${config.baseUrl}/v1/wallets/${encodeURIComponent(address)}/events${buildQueryString(query)}`;
  const response = await fetchWithTimeout(url, options);

  if (!response.ok) {
    throw await httpError(response);
  }
  const page = await parseWalletEvents(response);
  // Never show data of another network as if it were this app's: the label on
  // every screen would be wrong with no sign of it.
  if (page.network !== config.network) {
    throw new ApiRequestError('wrong_network', `the API answered for ${page.network}, the app is set for ${config.network}`);
  }
  return page;
}

/** Calls POST /v1/costing: costs the pages already read and builds the queue of questions. */
export async function fetchCosting(
  body: { method: CostingMethod; network: Network; transactions: WalletTransaction[]; records: LedgerRecord[] },
  options: RequestOptions = {},
): Promise<CostingResponse> {
  const value = await postJson('/v1/costing', body, options);
  if (!isRecord(value) || !Array.isArray(value.questions)) {
    throw new ApiRequestError('invalid_response', 'response does not match the v1 contract');
  }
  return value as unknown as CostingResponse;
}

/** Calls POST /v1/answers: the API seals the answer as the next record of the device's chain. */
export async function sealAnswer(
  body: { prev_hash: string; event_id: string; value: AnswerValue },
  options: RequestOptions = {},
): Promise<LedgerRecord> {
  const value = await postJson('/v1/answers', body, options);
  if (!isRecord(value) || typeof value.record_hash !== 'string' || typeof value.id !== 'string') {
    throw new ApiRequestError('invalid_response', 'response does not match the v1 contract');
  }
  return value as unknown as LedgerRecord;
}

/**
 * Calls POST /v1/export: the accountant's package, as the bytes of a ZIP. The pages go out exactly as
 * the API served them (the package carries them byte for byte), with the device's answers.
 */
export async function fetchExport(
  body: { method: CostingMethod; network: Network; pages: WalletEventsResponse[]; records: LedgerRecord[] },
  options: RequestOptions = {},
): Promise<ArrayBuffer> {
  const config = options.config ?? readApiConfig();
  if (config.useSampleData || !config.baseUrl) {
    throw new ApiRequestError('config', 'EXPO_PUBLIC_CHAINTAX_API_URL is not set');
  }
  const response = await fetchWithTimeout(`${config.baseUrl}/v1/export`, options, {
    method: 'POST',
    headers: { Accept: 'application/zip', 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!response.ok) {
    throw await httpError(response);
  }
  return response.arrayBuffer();
}

/** Calls GET /v1/raw/{hash}: the stored bytes a `raw_hash` names, untouched so they can be hashed again. */
export async function fetchRawBody(hash: string, options: RequestOptions = {}): Promise<ArrayBuffer> {
  const config = options.config ?? readApiConfig();
  if (config.useSampleData || !config.baseUrl) {
    throw new ApiRequestError('config', 'EXPO_PUBLIC_CHAINTAX_API_URL is not set');
  }
  const response = await fetchWithTimeout(`${config.baseUrl}/v1/raw/${encodeURIComponent(hash)}`, options);
  if (!response.ok) {
    throw await httpError(response);
  }
  return response.arrayBuffer();
}

async function postJson(path: string, body: unknown, options: RequestOptions): Promise<unknown> {
  const config = options.config ?? readApiConfig();
  if (config.useSampleData || !config.baseUrl) {
    throw new ApiRequestError('config', 'EXPO_PUBLIC_CHAINTAX_API_URL is not set');
  }
  const response = await fetchWithTimeout(`${config.baseUrl}${path}`, options, {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!response.ok) {
    throw await httpError(response);
  }
  return readJson(response);
}

function buildQueryString(query: WalletEventsQuery): string {
  // Built by hand: React Native's URLSearchParams does not implement every method.
  const parts: string[] = [];
  if (query.cursor !== undefined) {
    parts.push(`cursor=${encodeURIComponent(query.cursor)}`);
  }
  if (query.limit !== undefined) {
    parts.push(`limit=${encodeURIComponent(String(query.limit))}`);
  }
  return parts.length > 0 ? `?${parts.join('&')}` : '';
}

async function fetchWithTimeout(
  url: string,
  options: RequestOptions,
  init: RequestInit = { headers: { Accept: 'application/json' } },
): Promise<Response> {
  const controller = new AbortController();
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, REQUEST_TIMEOUT_MS);
  const forwardAbort = () => controller.abort();
  options.signal?.addEventListener('abort', forwardAbort);

  try {
    const fetchImpl = options.fetchImpl ?? fetch;
    return await fetchImpl(url, { ...init, signal: controller.signal });
  } catch (error) {
    if (timedOut) {
      throw new ApiRequestError('timeout', `request timed out after ${REQUEST_TIMEOUT_MS} ms`);
    }
    if (options.signal?.aborted) {
      throw new ApiRequestError('aborted', 'request aborted by the caller');
    }
    throw new ApiRequestError('network', error instanceof Error ? error.message : String(error));
  } finally {
    clearTimeout(timer);
    options.signal?.removeEventListener('abort', forwardAbort);
  }
}

async function httpError(response: Response): Promise<ApiRequestError> {
  const body = await readJson(response);
  const code = isApiErrorBody(body) ? body.error.code : undefined;
  return new ApiRequestError('http', `API responded with HTTP ${response.status}`, {
    status: response.status,
    code,
    retryAfterSeconds: parseRetryAfter(response.headers.get('Retry-After')),
  });
}

async function parseWalletEvents(response: Response): Promise<WalletEventsResponse> {
  const body = await readJson(response);
  if (!isWalletEventsResponse(body)) {
    throw new ApiRequestError('invalid_response', 'response does not match the v1 contract');
  }
  return body;
}

async function readJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch {
    return undefined;
  }
}

function parseRetryAfter(header: string | null): number | undefined {
  if (header === null || !/^\d+$/.test(header.trim())) {
    return undefined;
  }
  return Number(header.trim());
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function isApiErrorBody(value: unknown): value is ApiErrorBody {
  if (!isRecord(value) || !isRecord(value.error)) {
    return false;
  }
  return API_ERROR_CODES.includes(value.error.code as ApiErrorCode);
}

/** Shallow check of the top-level shape; the API is trusted for the nested fields. */
function isWalletEventsResponse(value: unknown): value is WalletEventsResponse {
  return (
    isRecord(value) &&
    typeof value.address === 'string' &&
    Array.isArray(value.transactions) &&
    isRecord(value.page) &&
    (value.next_cursor === null || typeof value.next_cursor === 'string')
  );
}
