import { router } from 'expo-router';
import { View } from 'react-native';

import { Diamond } from './diamond';
import { PressableScale } from './motion';
import { Text } from './text';

interface QuestionsLinkProps {
  address: string;
  /** Receipts that enter the totals in the pages loaded so far. */
  receiptCount: number;
}

/** Entry to the questions about receipts: only shown when the wallet has any. */
export function QuestionsLink({ address, receiptCount }: QuestionsLinkProps) {
  if (receiptCount <= 0) {
    return null;
  }
  const subject = receiptCount === 1 ? '1 receipt' : `${receiptCount} receipts`;
  return (
    <PressableScale
      wrapperStyle={{ marginHorizontal: 16, marginTop: 12 }}
      accessibilityRole="button"
      accessibilityLabel={`Answer questions about ${subject}`}
      className="min-h-11 flex-row items-start gap-3 rounded-lg border border-rule bg-leaf px-4 py-3 active:bg-ink"
      onPress={() => router.push({ pathname: '/questions/[address]', params: { address } })}>
      <View className="pt-1.5"><Diamond /></View>
      <View className="flex-1">
        <Text className="font-plex-semibold text-sm text-brass">Answer questions</Text>
        <Text className="mt-0.5 text-xs leading-5 text-muted">
          {subject} may have cost nothing. Your answers narrow the result.
        </Text>
      </View>
      <Text className="font-plex-medium text-lg text-brass">›</Text>
    </PressableScale>
  );
}
