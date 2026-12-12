import { View } from 'react-native';

import type { Network } from '@/api/types';

import { Text } from './text';

/**
 * Says which network a page was read from when it is not mainnet. Devnet amounts are test
 * money, so the label sits on top of the list and cannot be missed.
 */
export function NetworkBanner({ network }: { network: Network }) {
  if (network !== 'devnet') {
    return null;
  }
  return (
    <View accessibilityRole="summary" className="mx-4 mt-3 border-l-2 border-brass bg-leaf px-3 py-2.5">
      <Text className="font-plex-semibold text-sm text-brass">Devnet</Text>
      <Text className="mt-0.5 text-xs leading-5 text-muted">
        These transactions are on Solana devnet. The amounts are test money, and prices are the mainnet
        prices of the same assets. This is not a tax record.
      </Text>
    </View>
  );
}
