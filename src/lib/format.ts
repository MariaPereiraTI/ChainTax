import type { DecimalString } from '@/api/types';

const DECIMAL_PATTERN = /^(-?)(\d+)(?:\.(\d+))?$/;
const USD_FRACTION_DIGITS = 2;
const ADDRESS_EDGE_LENGTH = 4;
const THOUSANDS_PATTERN = /\B(?=(\d{3})+(?!\d))/g;

function groupThousands(integerDigits: string): string {
  return integerDigits.replace(THOUSANDS_PATTERN, ',');
}

function parseDecimal(value: DecimalString) {
  const match = DECIMAL_PATTERN.exec(value);
  if (!match) {
    throw new Error(`not a decimal string: ${value}`);
  }
  const [, sign, integer, fraction = ''] = match;
  return { negative: sign === '-', integer, fraction };
}

/**
 * Formats a decimal string as US dollars with 2 fraction digits, rounding half away from zero.
 * Uses BigInt so no precision is lost on the way.
 */
export function formatUsd(value: DecimalString): string {
  const { negative, integer, fraction } = parseDecimal(value);
  const kept = fraction.padEnd(USD_FRACTION_DIGITS, '0').slice(0, USD_FRACTION_DIGITS);
  const firstDropped = fraction.charAt(USD_FRACTION_DIGITS);

  let cents = BigInt(integer + kept);
  if (firstDropped >= '5') {
    cents += 1n;
  }

  const digits = cents.toString().padStart(USD_FRACTION_DIGITS + 1, '0');
  const dollars = digits.slice(0, -USD_FRACTION_DIGITS);
  const centsPart = digits.slice(-USD_FRACTION_DIGITS);
  const isZero = cents === 0n;
  return `${negative && !isZero ? '-' : ''}$${groupThousands(dollars)}.${centsPart}`;
}

/** Formats a token amount without trailing zeros, e.g. "9000000.00000" becomes "9,000,000". */
export function formatTokenAmount(value: DecimalString): string {
  const { negative, integer, fraction } = parseDecimal(value);
  const significantFraction = fraction.replace(/0+$/, '');
  const grouped = groupThousands(integer);
  const body = significantFraction ? `${grouped}.${significantFraction}` : grouped;
  return negative ? `-${body}` : body;
}

/** Shortens an address or signature to its first and last characters, e.g. "7xKX…sgAsU". */
export function shortenAddress(address: string, edgeLength = ADDRESS_EDGE_LENGTH): string {
  if (address.length <= edgeLength * 2 + 1) {
    return address;
  }
  return `${address.slice(0, edgeLength)}…${address.slice(-edgeLength)}`;
}

/** Formats an RFC 3339 UTC time in the device's local time zone. */
export function formatLocalDateTime(isoTime: string): string {
  return new Date(isoTime).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}
