import { View } from 'react-native';

import { Text } from './text';

/** Marks synthetic data so it is never mistaken for a real wallet. */
export function SampleDataBanner() {
  return (
    <View className="mx-4 mt-3 rounded-lg border border-rule bg-leaf px-4 py-3">
      <Text className="font-plex-semibold text-sm text-brass">Sample data</Text>
      <Text className="mt-0.5 text-xs leading-5 text-muted">
        These transactions are synthetic, for development only. They are not this wallet&apos;s history.
      </Text>
    </View>
  );
}
