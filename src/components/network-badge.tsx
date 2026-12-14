import { View } from 'react-native';

import type { Network } from '@/api/types';

import { Text } from './text';

/**
 * Says which Solana network the screen reads. Devnet is the development
 * network: nothing is traded there, so its prices are mainnet prices of the same asset.
 */
export function NetworkBadge({ network }: { network: Network }) {
  if (network === 'devnet') {
    return (
      <View className="mx-4 mt-3 rounded-lg border border-rule bg-leaf px-4 py-3">
        <Text className="font-plex-semibold text-sm text-brass">Solana devnet</Text>
        <Text className="mt-0.5 text-xs leading-5 text-muted">
          This is a test network. Nothing is traded here, so its prices are mainnet prices of the same asset.
        </Text>
      </View>
    );
  }
  return (
    <View className="mx-4 mt-3 px-3 py-1.5">
      <Text className="font-plex-semibold text-xs text-muted">Solana mainnet</Text>
    </View>
  );
}
