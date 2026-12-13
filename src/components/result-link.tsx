import { router } from 'expo-router';
import { Pressable } from 'react-native';

import { Text } from './text';

/** Entry to the result of the wallet: only shown when something in it enters the totals. */
export function ResultLink({ address, eventCount }: { address: string; eventCount: number }) {
  if (eventCount <= 0) {
    return null;
  }
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel="See the result of this wallet"
      className="mx-4 mt-3 min-h-11 justify-center border-l-2 border-brass bg-leaf px-3 py-2.5 active:opacity-60"
      onPress={() => router.push({ pathname: '/result/[address]', params: { address } })}>
      <Text className="font-plex-semibold text-sm text-brass">See the result</Text>
      <Text className="mt-0.5 text-xs leading-5 text-muted">
        What the sales gained or lost, as a range, and what is still missing from it.
      </Text>
    </Pressable>
  );
}
