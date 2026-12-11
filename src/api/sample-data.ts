import type { NoPriceClaim, ReferencePriceClaim, WalletEventsResponse } from './types';

/**
 * SYNTHETIC DATA. Nothing here is real: it exists so the app can be built before the API is
 * deployed. The app shows a "Sample data" banner whenever it is used.
 */

const SAMPLE_HASH = '0'.repeat(64);

function referencePrice(
  coinId: string,
  point: string,
  low: string,
  high: string,
  value: { point: string; lo: string; hi: string },
): ReferencePriceClaim {
  return {
    proof_level: 'reference',
    point_usd: point,
    lo_usd: low,
    hi_usd: high,
    value_usd: value,
    reason: null,
    source: {
      provider: 'coingecko',
      endpoint: `/coins/${coinId}/ohlc/range`,
      params: { vs_currency: 'usd', interval: 'hourly', from: '1793714400', to: '1793718000' },
    },
    candle: { open_time: '2026-11-03T14:00:00Z', close_time: '2026-11-03T15:00:00Z' },
    distance_seconds: 1325,
    granularity: '1h',
    queried_at: '2026-12-10T18:04:11Z',
    raw_hash: SAMPLE_HASH,
  };
}

const UNSUPPORTED_ASSET: NoPriceClaim = {
  proof_level: 'no_price',
  point_usd: null,
  lo_usd: null,
  hi_usd: null,
  value_usd: null,
  reason: 'unsupported_asset',
  source: null,
  candle: null,
  distance_seconds: null,
  granularity: null,
  queried_at: null,
  raw_hash: null,
};

const SOL = { kind: 'native', mint: null, symbol: 'SOL', decimals: 9 } as const;
const USDC = {
  kind: 'token',
  mint: 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v',
  symbol: 'USDC',
  decimals: 6,
} as const;
const UNKNOWN_TOKEN = {
  kind: 'token',
  mint: 'DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263',
  symbol: null,
  decimals: 5,
} as const;

const SOL_FEE_PRICE = referencePrice('solana', '142.10', '141.80', '142.90', {
  point: '0.000711',
  lo: '0.000709',
  hi: '0.000715',
});

export function sampleWalletEvents(address: string): WalletEventsResponse {
  return {
    address,
    network: 'mainnet-beta',
    transactions: [
      {
        signature: 'SampleSwapSignature1111111111111111111111111111111111111111111',
        slot: 287654321,
        block_time: '2026-11-03T14:22:05Z',
        succeeded: true,
        kind: 'swap',
        events: [
          {
            id: 'sample-swap:0',
            direction: 'out',
            asset: SOL,
            amount: '1.500000000',
            in_totals: true,
            price: referencePrice('solana', '142.10', '141.80', '142.90', {
              point: '213.150000',
              lo: '212.700000',
              hi: '214.350000',
            }),
          },
          {
            id: 'sample-swap:1',
            direction: 'in',
            asset: USDC,
            amount: '213.020000',
            in_totals: true,
            price: referencePrice('usd-coin', '0.9998', '0.9995', '1.0002', {
              point: '212.977396',
              lo: '212.913489',
              hi: '213.062604',
            }),
          },
        ],
        fee: { paid_by_owner: true, amount: '0.000005000', price: SOL_FEE_PRICE },
        raw_hash: SAMPLE_HASH,
      },
      {
        signature: 'SampleReceiptSignature11111111111111111111111111111111111111111',
        slot: 287600000,
        block_time: '2026-10-28T09:05:41Z',
        succeeded: true,
        kind: 'receipt',
        events: [
          {
            id: 'sample-receipt:0',
            direction: 'in',
            asset: UNKNOWN_TOKEN,
            amount: '9000000.00000',
            in_totals: true,
            price: UNSUPPORTED_ASSET,
          },
        ],
        fee: null,
        raw_hash: SAMPLE_HASH,
      },
      {
        signature: 'SampleFailedSignature111111111111111111111111111111111111111111',
        slot: 287500000,
        block_time: '2026-10-20T21:47:13Z',
        succeeded: false,
        kind: 'fee',
        events: [],
        fee: { paid_by_owner: true, amount: '0.000005000', price: SOL_FEE_PRICE },
        raw_hash: SAMPLE_HASH,
      },
    ],
    page: {
      from: '2026-10-20T21:47:13Z',
      to: '2026-11-03T14:22:05Z',
      history_complete: true,
      unavailable_count: 0,
      failed_decode_count: 0,
    },
    next_cursor: null,
  };
}
