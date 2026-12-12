import type { PoolEvidence, PriceClaim, PriceSource, ReferencePriceClaim } from '@/api/types';
import {
  displayLocalDate,
  displayLocalDateTime,
  displayLocalTime,
  displayUsd,
  shortenAddress,
  UNAVAILABLE_TEXT,
} from '@/lib/format';

/** One labelled line of the "Why this number?" explanation. */
export interface ProofRow {
  label: string;
  value: string;
  /** Evidence is shown at once; technical lines (request, hash) stay folded until asked for. */
  group: 'evidence' | 'technical';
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
  const { open_time: open, close_time: close } = claim.candle;
  // An hourly candle almost always sits inside one local day: say the date once.
  if (displayLocalDate(open) === displayLocalDate(close)) {
    return `${displayLocalDate(open)}, ${displayLocalTime(open)} to ${displayLocalTime(close)}`;
  }
  return `${displayLocalDateTime(open)} to ${displayLocalDateTime(close)}`;
}

/** True only for the basis the API documents; any other value is treated as an aggregated candle. */
function isPoolPrice(claim: ReferencePriceClaim): boolean {
  return claim.basis === 'pools';
}

/** The pool entries that are objects. A malformed list never hides the rest of the proof. */
function poolsOf(claim: ReferencePriceClaim): Partial<PoolEvidence>[] {
  if (!Array.isArray(claim.pools)) {
    return [];
  }
  return claim.pools.filter((pool): pool is PoolEvidence => typeof pool === 'object' && pool !== null);
}

const DROPPED_TEXT: Record<string, string> = {
  no_candle: 'no trades in that hour',
  low_volume: 'too little volume in that hour',
  far_from_median: 'price too far from the other pools',
  not_enough_pools: 'fewer than two pools agreed',
};

function droppedText(reason: unknown): string {
  return typeof reason === 'string' && Object.hasOwn(DROPPED_TEXT, reason) ? DROPPED_TEXT[reason] : UNAVAILABLE_TEXT;
}

function poolRow(pool: Partial<PoolEvidence>): ProofRow {
  const label = typeof pool.address === 'string' && pool.address ? `Pool ${shortenAddress(pool.address)}` : 'Pool unavailable';
  if (pool.used === true) {
    const value = `Counted. Price ${displayUsd(pool.point_usd)}, reserve ${displayUsd(pool.reserve_usd)}, volume in that hour ${displayUsd(pool.volume_usd)}`;
    return { label, value, group: 'technical' };
  }
  return { label, value: `Not counted: ${droppedText(pool.dropped)}`, group: 'technical' };
}

function poolVerdict(claim: ReferencePriceClaim): string {
  const pools = poolsOf(claim);
  if (pools.length === 0) {
    return "Priced from the token's liquidity pools, which is weaker evidence than an aggregated candle.";
  }
  const counted = pools.filter((pool) => pool.used === true).length;
  return `Priced from ${counted} of ${pools.length} liquidity pools of this token that agree on the price, which is weaker evidence than an aggregated candle.`;
}

function describePoolProof(claim: ReferencePriceClaim): ProofRow[] {
  const pools = poolsOf(claim);
  const counted = pools.filter((pool) => pool.used === true).length;
  return [
    {
      label: 'Price per unit',
      value: `${displayUsd(claim.point_usd)}, between ${displayUsd(claim.lo_usd)} and ${displayUsd(claim.hi_usd)}`,
      group: 'evidence',
    },
    { label: 'Candle', value: candlePeriod(claim), group: 'evidence' },
    { label: 'Based on', value: "the token's liquidity pools on Solana, not an aggregated candle", group: 'evidence' },
    {
      label: 'Pools counted',
      value: pools.length > 0 ? `${counted} of ${pools.length} consulted` : UNAVAILABLE_TEXT,
      group: 'evidence',
    },
    { label: 'Source', value: 'CoinGecko onchain, liquidity pools, hourly candles', group: 'technical' },
    { label: 'Distance from the transaction', value: formatDistance(claim.distance_seconds), group: 'technical' },
    { label: 'Request (pool list)', value: requestLine(claim.source), group: 'technical' },
    { label: 'Queried at', value: displayLocalDateTime(claim.queried_at), group: 'technical' },
    { label: 'Response hash (SHA-256)', value: text(claim.raw_hash), group: 'technical' },
    ...pools.map(poolRow),
  ];
}

/** One sentence that says what the value rests on, before any detail. */
export function verdictLine(claim: PriceClaim): string {
  // A devnet page has no market of its own: its price is the mainnet price of the same asset.
  if (claim.proof_level === 'reference' && claim.valuation_network) {
    return `${DEVNET_PRICE_TEXT} ${baseVerdictLine(claim)}`;
  }
  return baseVerdictLine(claim);
}

const DEVNET_PRICE_TEXT = 'Devnet has no market. This is the mainnet price of the same asset, not a trade price.';

function baseVerdictLine(claim: PriceClaim): string {
  if (claim.proof_level === 'reference' && isPoolPrice(claim)) {
    return poolVerdict(claim);
  }
  if (!claim.candle) {
    return 'Priced from an hourly CoinGecko candle.';
  }
  const from = displayLocalTime(claim.candle.open_time);
  const to = displayLocalTime(claim.candle.close_time);
  const distance = formatDistance(claim.distance_seconds);
  const away = distance === UNAVAILABLE_TEXT ? '' : `, ${distance} from the transaction`;
  return `Priced from the ${from} to ${to} CoinGecko candle${away}.`;
}

/**
 * "$212.70 to $214.35", or null when both ends show the same amount (a network fee is a
 * fraction of a cent, and "$0.00 to $0.00" says nothing).
 */
export function rangeLine(value: { lo: string; hi: string } | null | undefined): string | null {
  const low = displayUsd(value?.lo);
  const high = displayUsd(value?.hi);
  return low === high ? null : `${low} to ${high}`;
}

/**
 * The evidence behind a reference price, from the claim the API sent: nothing is computed or
 * guessed here. A malformed field shows as "unavailable" instead of hiding the whole proof.
 */
export function describeReferenceProof(claim: PriceClaim): ProofRow[] {
  if (claim.proof_level === 'reference' && isPoolPrice(claim)) {
    return describePoolProof(claim);
  }
  return [
    {
      label: 'Price per unit',
      value: `${displayUsd(claim.point_usd)}, between ${displayUsd(claim.lo_usd)} and ${displayUsd(claim.hi_usd)}`,
      group: 'evidence',
    },
    { label: 'Candle', value: candlePeriod(claim), group: 'evidence' },
    { label: 'Source', value: 'CoinGecko, hourly candle', group: 'technical' },
    { label: 'Distance from the transaction', value: formatDistance(claim.distance_seconds), group: 'technical' },
    { label: 'Request', value: requestLine(claim.source), group: 'technical' },
    { label: 'Queried at', value: displayLocalDateTime(claim.queried_at), group: 'technical' },
    { label: 'Response hash (SHA-256)', value: text(claim.raw_hash), group: 'technical' },
  ];
}
