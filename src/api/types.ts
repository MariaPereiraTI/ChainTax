/**
 * Types for the ChainTax API v1.
 * Source of truth: docs/api-v1.md. Keep both files in sync.
 */

/** Decimal number encoded as a string, e.g. "142.10". Never parse it into a JS number for math. */
export type DecimalString = string;

/** RFC 3339 UTC timestamp with a `Z` suffix, e.g. "2026-11-03T14:22:05Z". */
export type IsoUtcTime = string;

export type Network = 'mainnet-beta' | 'devnet';

export type TransactionKind = 'swap' | 'payment' | 'receipt' | 'fee' | 'unclassified';

export type Direction = 'in' | 'out';

export type ProofLevel = 'reference' | 'no_price';

export type NoPriceReason =
  | 'unsupported_asset'
  | 'candle_not_closed'
  | 'missing_block_time'
  | 'no_data'
  | 'source_unavailable';

export type ApiErrorCode =
  | 'invalid_address'
  | 'invalid_cursor'
  | 'invalid_limit'
  | 'invalid_answer'
  | 'invalid_request'
  | 'invalid_ledger'
  | 'invalid_hash'
  | 'not_found'
  | 'raw_body_corrupt'
  | 'rate_limited'
  | 'upstream_unavailable'
  | 'internal';

export interface HealthResponse {
  status: 'ok';
}

export interface Asset {
  kind: 'native' | 'token';
  /** Token mint address; null for native SOL. */
  mint: string | null;
  /** Known only for supported assets; null otherwise. */
  symbol: string | null;
  decimals: number;
}

export interface UsdValue {
  point: DecimalString;
  lo: DecimalString;
  hi: DecimalString;
}

export interface PriceSource {
  provider: 'coingecko';
  endpoint: string;
  params: Record<string, string>;
}

export interface Candle {
  open_time: IsoUtcTime;
  close_time: IsoUtcTime;
}

/** Why a liquidity pool did not count toward a price (docs/api-v1.md, "Prices from pools"). */
export type PoolDroppedReason = 'no_candle' | 'low_volume' | 'far_from_median' | 'not_enough_pools';

/** One liquidity pool the API consulted. Only present on a claim with `basis: "pools"`. */
export interface PoolEvidence {
  address: string;
  /** The reserve when the pool list was read, not at the trade hour. */
  reserve_usd: DecimalString | null;
  volume_usd: DecimalString | null;
  point_usd: DecimalString | null;
  lo_usd: DecimalString | null;
  hi_usd: DecimalString | null;
  used: boolean;
  /** Null when the pool counted. */
  dropped: PoolDroppedReason | null;
  source: PriceSource;
  queried_at: IsoUtcTime;
  raw_hash: string;
}

export interface ReferencePriceClaim {
  proof_level: 'reference';
  point_usd: DecimalString;
  lo_usd: DecimalString;
  hi_usd: DecimalString;
  value_usd: UsdValue;
  reason: null;
  source: PriceSource;
  candle: Candle;
  distance_seconds: number;
  granularity: '1h';
  queried_at: IsoUtcTime;
  raw_hash: string;
  /** Present only when the price comes from liquidity pools instead of an aggregated candle. */
  basis?: 'pools';
  /** Every pool consulted; present with `basis`. */
  pools?: PoolEvidence[];
  /** Present only on a devnet page: the price was observed on this network for the same asset. */
  valuation_network?: 'mainnet-beta';
  /** Present with `valuation_network` when the price is of another mint than the asset's. */
  valuation_mint?: string;
}

export interface NoPriceClaim {
  proof_level: 'no_price';
  point_usd: null;
  lo_usd: null;
  hi_usd: null;
  value_usd: null;
  reason: NoPriceReason;
  source: null;
  candle: null;
  distance_seconds: null;
  granularity: null;
  queried_at: null;
  raw_hash: null;
}

export type PriceClaim = ReferencePriceClaim | NoPriceClaim;

export interface WalletEvent {
  /** "{signature}:{index}", stable across calls. */
  id: string;
  direction: Direction;
  asset: Asset;
  /** Positive quantity with exactly `asset.decimals` fraction digits. */
  amount: DecimalString;
  /** False for unclassified transactions. No-price events never enter USD totals either. */
  in_totals: boolean;
  price: PriceClaim;
}

export interface Fee {
  paid_by_owner: true;
  /** Fee in SOL, 9 fraction digits. */
  amount: DecimalString;
  price: PriceClaim;
}

export interface WalletTransaction {
  signature: string;
  slot: number;
  block_time: IsoUtcTime | null;
  succeeded: boolean;
  kind: TransactionKind;
  /** Owner's net movements, network fee excluded. Empty for kind "fee". */
  events: WalletEvent[];
  fee: Fee | null;
  /** SHA-256 (hex) of the raw getTransaction response body. */
  raw_hash: string;
}

export interface PageInfo {
  from: IsoUtcTime | null;
  to: IsoUtcTime | null;
  history_complete: boolean;
  /** Transactions listed in the page whose raw body could not be read. */
  unavailable_count: number;
  /** Transactions listed in the page whose raw body failed to decode. */
  failed_decode_count: number;
}

export interface WalletEventsResponse {
  address: string;
  network: Network;
  /** Newest first. */
  transactions: WalletTransaction[];
  page: PageInfo;
  next_cursor: string | null;
}

export interface WalletEventsQuery {
  cursor?: string;
  /** 1 to MAX_PAGE_SIZE. */
  limit?: number;
}

export const MAX_PAGE_SIZE = 20;

export interface ApiErrorBody {
  error: {
    code: ApiErrorCode;
    message: string;
  };
}

/** What the owner says about a receipt. `dont_know` keeps the question open. */
export type AnswerValue = 'market_value' | 'no_cost' | 'dont_know';

export type CostingMethod = 'fifo' | 'average_cost';

/** One record of the ledger chain kept on the device (docs/ledger.md). */
export interface LedgerRecord {
  schema_version: string;
  type: string;
  id: string;
  prev_hash: string;
  created_at: IsoUtcTime;
  payload: Record<string, unknown>;
  record_hash: string;
}

/** `prev_hash` of the first record of a chain. */
export const GENESIS_HASH = '0'.repeat(64);

export type QuestionState = 'open' | 'dont_know' | 'answered';

export interface Question {
  /** "q:" + the event id. */
  id: string;
  event_id: string;
  asset: string;
  hypotheses: AnswerValue[];
  state: QuestionState;
  /** How much the width of the asset's gain shrinks in the worst case; null without a market price. */
  voi: DecimalString | null;
}

/** A closed range of USD amounts, both ends exact decimal strings. */
export interface UsdInterval {
  lo: DecimalString;
  hi: DecimalString;
}

export interface CostedSale {
  id: string;
  at: IsoUtcTime;
  quantity: DecimalString;
  /** Null while the sale, or a lot it used, has no price. `reason` then says why. */
  gain: UsdInterval | null;
  reason?: string;
}

export interface CostTotal {
  /** Null when no sale has a known gain. */
  gain: UsdInterval | null;
  sales: number;
  known: number;
  /** Ids of the sales left out of `gain`. */
  unknown: string[];
  /** True when every sale is in `gain`. */
  complete: boolean;
}

export interface CostedAsset {
  /** The mint, or "SOL". */
  asset: string;
  symbol: string | null;
  ledger: { method: CostingMethod; sales: CostedSale[]; total: CostTotal };
}

export interface CostingResponse {
  method: CostingMethod;
  /** How many events went into the cost: those in the totals. */
  events: number;
  assets: CostedAsset[];
  total: CostTotal;
  questions: Question[];
  /** Events left out because they cannot be placed in time. */
  skipped: unknown[];
}
