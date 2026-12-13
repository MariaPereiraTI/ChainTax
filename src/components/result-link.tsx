import { router } from 'expo-router';
import { View } from 'react-native';

import { Diamond } from './diamond';
import { PressableScale } from './motion';
import { Text } from './text';

/** Entry to the result of the wallet: only shown when something in it enters the totals. */
export function ResultLink({ address, eventCount }: { address: string; eventCount: number }) {
  if (eventCount <= 0) {
    return null;
  }
  return (
    <PressableScale
      wrapperStyle={{ marginHorizontal: 16, marginTop: 12 }}
      accessibilityRole="button"
      accessibilityLabel="See the result of this wallet"
      className="min-h-11 flex-row items-start gap-3 rounded-lg border border-rule bg-leaf px-4 py-3 active:bg-ink"
      onPress={() => router.push({ pathname: '/result/[address]', params: { address } })}>
      <View className="pt-1.5"><Diamond /></View>
      <View className="flex-1">
        <Text className="font-plex-semibold text-sm text-brass">See the result</Text>
        <Text className="mt-0.5 text-xs leading-5 text-muted">
          What the sales gained or lost, as a range, and what is still missing from it.
        </Text>
      </View>
      <Text className="font-plex-medium text-lg text-brass">›</Text>
    </PressableScale>
  );
}
