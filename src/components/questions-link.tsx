import { router } from 'expo-router';
import { Pressable } from 'react-native';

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
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`Answer questions about ${subject}`}
      className="mx-4 mt-3 min-h-11 justify-center border-l-2 border-brass bg-leaf px-3 py-2.5 active:opacity-60"
      onPress={() => router.push({ pathname: '/questions/[address]', params: { address } })}>
      <Text className="font-plex-semibold text-sm text-brass">Answer questions</Text>
      <Text className="mt-0.5 text-xs leading-5 text-muted">
        {subject} may have cost nothing. Your answers narrow the result.
      </Text>
    </Pressable>
  );
}
