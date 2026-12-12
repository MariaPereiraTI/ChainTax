import type { DecimalString, Network } from '@/api/types';

const DECIMAL_PATTERN = /^(-?)(\d+)(?:\.(\d+))?$/;
const USD_FRACTION_DIGITS = 2;
const ADDRESS_EDGE_LENGTH = 4;
const THOUSANDS_PATTERN = /\B(?=(\d{3})+(?!\d))/g;

/**
 * The interface is in English, so dates are too: a Portuguese month next to English labels reads
 * as a bug. Times still use the device's time zone.
 */
export const DISPLAY_LOCALE = 'en-US';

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
  const isZero = /^0+$/.test(integer) && !significantFraction;
  return negative && !isZero ? `-${body}` : body;
}

/** Shortens an address or signature to its first and last characters, e.g. "7xKX…sgAsU". */
export function shortenAddress(address: string, edgeLength = ADDRESS_EDGE_LENGTH): string {
  if (address.length <= edgeLength * 2 + 1) {
    return address;
  }
  return `${address.slice(0, edgeLength)}…${address.slice(-edgeLength)}`;
}

/** Formats an RFC 3339 UTC time in the device's local time zone. Throws when the time is invalid. */
/** The network's name as people say it: `mainnet-beta` is "mainnet". */
export function networkName(network: Network): string {
  return network === 'devnet' ? 'devnet' : 'mainnet';
}

export function formatLocalDateTime(isoTime: string): string {
  return parseTime(isoTime).toLocaleString(DISPLAY_LOCALE, { dateStyle: 'medium', timeStyle: 'short' });
}

/** Formats an RFC 3339 UTC time as a local date, e.g. "Nov 3, 2026". Throws when the time is invalid. */
export function formatLocalDate(isoTime: string): string {
  return parseTime(isoTime).toLocaleDateString(DISPLAY_LOCALE, { dateStyle: 'medium' });
}

/** Formats an RFC 3339 UTC time as a local time of day, e.g. "11:22 AM". Throws when the time is invalid. */
export function formatLocalTime(isoTime: string): string {
  return parseTime(isoTime).toLocaleTimeString(DISPLAY_LOCALE, { timeStyle: 'short' });
}

/** Day of month and short month name in local time, for the ledger's date column. */
export function localDayAndMonth(isoTime: string | null): { day: string; month: string } | null {
  if (isoTime === null) {
    return null;
  }
  const date = new Date(isoTime);
  if (Number.isNaN(date.getTime())) {
    return null;
  }
  return {
    day: String(date.getDate()),
    month: date.toLocaleDateString(DISPLAY_LOCALE, { month: 'short' }),
  };
}

function parseTime(isoTime: string): Date {
  const date = new Date(isoTime);
  if (Number.isNaN(date.getTime())) {
    throw new Error(`not a valid time: ${isoTime}`);
  }
  return date;
}

/** Shown in place of a value the API sent in an unexpected format. */
export const UNAVAILABLE_TEXT = 'unavailable';

/**
 * Wraps a strict formatter for display: a malformed value from the API shows as "unavailable"
 * instead of crashing the whole screen.
 */
function forDisplay(format: (value: string) => string) {
  return (value: unknown): string => {
    if (typeof value !== 'string') {
      return UNAVAILABLE_TEXT;
    }
    try {
      return format(value);
    } catch {
      return UNAVAILABLE_TEXT;
    }
  };
}

export const displayUsd = forDisplay(formatUsd);
export const displayTokenAmount = forDisplay(formatTokenAmount);
export const displayLocalDateTime = forDisplay(formatLocalDateTime);
export const displayLocalDate = forDisplay(formatLocalDate);
export const displayLocalTime = forDisplay(formatLocalTime);
