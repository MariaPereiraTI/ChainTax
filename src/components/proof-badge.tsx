import { Text, View } from 'react-native';

import type { NoPriceReason, PriceClaim } from '@/api/types';

const NO_PRICE_REASON_TEXT: Record<NoPriceReason, string> = {
  unsupported_asset: 'Asset not supported yet',
  candle_not_closed: 'Available after this hour closes',
  missing_block_time: 'Transaction time unknown',
  no_data: 'No market data for this hour',
  source_unavailable: 'Price source unavailable, try again later',
};

export function noPriceReasonText(reason: NoPriceReason): string {
  return NO_PRICE_REASON_TEXT[reason];
}

/** Shows how much a price can be trusted: Reference (CoinGecko hourly candle) or No price. */
export function ProofBadge({ price }: { price: PriceClaim }) {
  if (price.proof_level === 'reference') {
    return (
      <View className="rounded-full bg-sky-500/15 px-2 py-0.5">
        <Text className="text-xs font-semibold text-sky-300">Reference</Text>
      </View>
    );
  }
  return (
    <View className="rounded-full bg-amber-500/15 px-2 py-0.5">
      <Text className="text-xs font-semibold text-amber-300">No price</Text>
    </View>
  );
}
