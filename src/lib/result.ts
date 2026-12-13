import type { CostedSale, DecimalString, UsdInterval } from '@/api/types';

import { displayUsd } from './format';

/** "$20.00 to $32.00", or one amount when both ends are the same. */
export function intervalText(interval: UsdInterval | null | undefined): string | null {
  if (!interval) {
    return null;
  }
  const low = displayUsd(interval.lo);
  const high = displayUsd(interval.hi);
  return low === high ? low : `${low} to ${high}`;
}

const SALE_REASON_TEXT: Record<string, string> = {
  insufficient_lots: 'The history read does not hold everything that was sold. Older transactions may be missing.',
  lot_unpriced: 'A lot this sale used has no price.',
  sale_unpriced: 'This sale has no price.',
};

/** Why a sale has no result, in words. An unknown reason is still said, never hidden. */
export function saleReasonText(reason: string | undefined): string {
  return (reason && SALE_REASON_TEXT[reason]) || 'ChainTax could not work out the result of this sale.';
}

const DECIMAL_PATTERN = /^(-?)(\d+)(?:\.(\d+))?$/;
const SCALE_DIGITS = 24;

/** An exact decimal string as an integer scaled by 10^24, or null when it is not a decimal. */
function toScaled(value: DecimalString): bigint | null {
  const match = DECIMAL_PATTERN.exec(value);
  if (!match) {
    return null;
  }
  const [, sign, whole, fraction = ''] = match;
  const digits = BigInt(whole + fraction.padEnd(SCALE_DIGITS, '0').slice(0, SCALE_DIGITS));
  return sign === '-' ? -digits : digits;
}

function widthOf(interval: UsdInterval): bigint | null {
  const low = toScaled(interval.lo);
  const high = toScaled(interval.hi);
  return low === null || high === null ? null : high - low;
}

/**
 * How much of the total range comes from one sale, as a whole percent: the width of the sale's
 * range over the width of the total. Null when it cannot be said (no width, or a malformed amount).
 */
export function shareOfRange(sale: CostedSale, total: UsdInterval | null): number | null {
  if (!sale.gain || !total) {
    return null;
  }
  const part = widthOf(sale.gain);
  const whole = widthOf(total);
  if (part === null || whole === null || whole <= BigInt(0)) {
    return null;
  }
  return Number((part * BigInt(100)) / whole);
}
