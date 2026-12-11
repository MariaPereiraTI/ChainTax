import { View } from 'react-native';

import type { NoPriceReason, ReferencePriceClaim } from '@/api/types';
import { rangePosition } from '@/lib/range-position';

import { Text } from './text';

const NO_PRICE_REASON_TEXT: Record<NoPriceReason, string> = {
  unsupported_asset: 'Asset not supported yet',
  candle_not_closed: 'Available after this hour closes',
  missing_block_time: 'Transaction time unknown',
  no_data: 'No market data for this hour',
  source_unavailable: 'Price source unavailable, try again later',
};

const UNKNOWN_REASON_TEXT = 'No price available';

/** A reason this app version does not know yet still gets a readable text. */
export function noPriceReasonText(reason: NoPriceReason): string {
  return NO_PRICE_REASON_TEXT[reason] ?? UNKNOWN_REASON_TEXT;
}

/**
 * The proof level of a price. A filled brass diamond marks a reference price from an hourly
 * CoinGecko candle; a hollow one marks a value ChainTax could not price.
 */
export function ProofMark({ level }: { level: 'reference' | 'no_price' }) {
  const isReference = level === 'reference';
  return (
    <View className="flex-row items-center gap-1.5">
      <View
        className={`h-2 w-2 rotate-45 ${isReference ? 'bg-brass' : 'border border-faint'}`}
        importantForAccessibility="no"
      />
      <Text className={`font-plex-medium text-xs ${isReference ? 'text-brass' : 'text-faint'}`}>
        {isReference ? 'Reference' : 'No price'}
      </Text>
    </View>
  );
}

const MARKER_SIZE = 7;

/** Low–high range of a USD value as a short track, with the point marked where it falls. */
export function RangeBar({ value }: { value: ReferencePriceClaim['value_usd'] | null | undefined }) {
  const position = rangePosition(value?.lo, value?.point, value?.hi);
  if (position === null) {
    return null;
  }
  return (
    <View className="h-[3px] w-14 rounded-full bg-rule" importantForAccessibility="no-hide-descendants">
      <View
        className="absolute rounded-full bg-brass"
        style={{
          width: MARKER_SIZE,
          height: MARKER_SIZE,
          top: -2,
          left: `${position * 100}%`,
          marginLeft: -MARKER_SIZE / 2,
        }}
      />
    </View>
  );
}
