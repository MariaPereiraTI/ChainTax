import { Text, View } from 'react-native';

/** Marks synthetic data so it is never mistaken for a real wallet. */
export function SampleDataBanner() {
  return (
    <View className="mx-4 mt-3 rounded-lg border border-fuchsia-500/40 bg-fuchsia-500/10 p-3">
      <Text className="text-xs font-bold uppercase tracking-wide text-fuchsia-300">Sample data</Text>
      <Text className="mt-1 text-xs text-fuchsia-200">
        These transactions are synthetic, for development only. They are not this wallet&apos;s history.
      </Text>
    </View>
  );
}
