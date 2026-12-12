import type { ApiErrorCode } from './types';

export type ApiRequestErrorKind =
  | 'config'
  | 'network'
  | 'timeout'
  | 'aborted'
  | 'http'
  | 'invalid_response'
  | 'wrong_network';

interface ApiRequestErrorDetails {
  status?: number;
  code?: ApiErrorCode;
  retryAfterSeconds?: number;
}

/** Any failure while calling the ChainTax API, classified so the UI can react to it. */
export class ApiRequestError extends Error {
  readonly kind: ApiRequestErrorKind;
  readonly status?: number;
  readonly code?: ApiErrorCode;
  readonly retryAfterSeconds?: number;

  constructor(kind: ApiRequestErrorKind, message: string, details: ApiRequestErrorDetails = {}) {
    super(message);
    this.name = 'ApiRequestError';
    this.kind = kind;
    this.status = details.status;
    this.code = details.code;
    this.retryAfterSeconds = details.retryAfterSeconds;
  }
}

export function toApiRequestError(error: unknown): ApiRequestError {
  if (error instanceof ApiRequestError) {
    return error;
  }
  const message = error instanceof Error ? error.message : String(error);
  return new ApiRequestError('network', message);
}

/** Text shown to the user for a failed request. Never includes server internals. */
export function userMessageFor(error: ApiRequestError): string {
  switch (error.kind) {
    case 'config':
      return 'The app is not connected to the ChainTax API yet.';
    case 'network':
      return 'Could not reach ChainTax. Check your connection and try again.';
    case 'timeout':
      return 'ChainTax took too long to answer. Try again in a moment.';
    case 'invalid_response':
      return 'ChainTax sent an unexpected answer. Try again later.';
    case 'wrong_network':
      return 'The ChainTax API is reading a different Solana network than this app is set for.';
    case 'aborted':
      return 'The request was cancelled.';
    case 'http':
      return userMessageForCode(error);
  }
}

function userMessageForCode(error: ApiRequestError): string {
  switch (error.code) {
    case 'invalid_address':
      return 'This is not a valid Solana address.';
    case 'invalid_cursor':
    case 'invalid_limit':
      return 'The app sent an invalid request. Go back and try again.';
    case 'invalid_answer':
    case 'invalid_request':
    case 'invalid_ledger':
      return 'ChainTax could not use what the app sent. Go back and try again.';
    case 'rate_limited':
      return error.retryAfterSeconds
        ? `Too many requests. Try again in ${error.retryAfterSeconds} seconds.`
        : 'Too many requests. Try again in a moment.';
    case 'upstream_unavailable':
      return 'The Solana network did not answer. Try again in a moment.';
    default:
      return 'Something went wrong on our side. Try again later.';
  }
}
