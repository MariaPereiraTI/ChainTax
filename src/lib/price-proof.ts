import type { PriceClaim, PriceSource } from '@/api/types';
import { displayLocalDateTime, displayUsd, UNAVAILABLE_TEXT } from '@/lib/format';

/** One labelled line of the "Why this number?" explanation. */
export interface ProofRow {
  label: string;
  value: string;
}

const SECONDS_PER_MINUTE = 60;
const SECONDS_PER_HOUR = 3600;

/** "22 min 5 s": how far the price point is from the transaction. */
export function formatDistance(seconds: unknown): string {
  if (typeof seconds !== 'number' || !Number.isInteger(seconds) || seconds < 0) {
    return UNAVAILABLE_TEXT;
  }
  const hours = Math.floor(seconds / SECONDS_PER_HOUR);
  const minutes = Math.floor((seconds % SECONDS_PER_HOUR) / SECONDS_PER_MINUTE);
  const rest = seconds % SECONDS_PER_MINUTE;
  const parts = [
    hours > 0 ? `${hours} h` : null,
    minutes > 0 ? `${minutes} min` : null,
    rest > 0 || seconds === 0 ? `${rest} s` : null,
  ];
  return parts.filter(Boolean).join(' ');
}

/** The CoinGecko call that produced the price, as a request line anyone can repeat. */
export function requestLine(source: PriceSource | null | undefined): string {
  if (!source || typeof source.endpoint !== 'string') {
    return UNAVAILABLE_TEXT;
  }
  const query = Object.entries(source.params ?? {})
    .map(([key, value]) => `${encodeURIComponent(key)}=${encodeURIComponent(String(value))}`)
    .join('&');
  return query ? `GET ${source.endpoint}?${query}` : `GET ${source.endpoint}`;
}

function text(value: unknown): string {
  return typeof value === 'string' && value.length > 0 ? value : UNAVAILABLE_TEXT;
}

function candlePeriod(claim: PriceClaim): string {
  if (!claim.candle) {
    return UNAVAILABLE_TEXT;
  }
  return `${displayLocalDateTime(claim.candle.open_time)} to ${displayLocalDateTime(claim.candle.close_time)}`;
}

/**
 * The evidence behind a reference price, from the claim the API sent: nothing is computed or
 * guessed here. A malformed field shows as "unavailable" instead of hiding the whole proof.
 */
export function describeReferenceProof(claim: PriceClaim): ProofRow[] {
  return [
    {
      label: 'Price per unit',
      value: `${displayUsd(claim.point_usd)}, between ${displayUsd(claim.lo_usd)} and ${displayUsd(claim.hi_usd)}`,
    },
    { label: 'Source', value: 'CoinGecko, hourly candle' },
    { label: 'Candle', value: candlePeriod(claim) },
    { label: 'Distance from the transaction', value: formatDistance(claim.distance_seconds) },
    { label: 'Request', value: requestLine(claim.source) },
    { label: 'Queried at', value: displayLocalDateTime(claim.queried_at) },
    { label: 'Response hash (SHA-256)', value: text(claim.raw_hash) },
  ];
}
