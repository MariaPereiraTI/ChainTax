import { Stack, useLocalSearchParams } from 'expo-router';
import { FlatList, View } from 'react-native';

import { readApiConfig } from '@/api/config';
import { NetworkBadge } from '@/components/network-badge';
import { InfoMessage, LoadingMessage } from '@/components/screen-message';
import { QuestionCard } from '@/components/question-card';
import { Mascot } from '@/components/mascot';
import { Reveal } from '@/components/motion';
import { Text } from '@/components/text';
import { useQuestions } from '@/hooks/use-questions';
import { readingText } from '@/lib/loading-text';
import { validateSolanaAddress } from '@/lib/solana-address';

export default function QuestionsScreen() {
  const { address = '' } = useLocalSearchParams<{ address: string }>();
  const validation = validateSolanaAddress(address);

  return (
    <>
      <Stack.Screen options={{ title: 'Questions' }} />
      {validation.valid ? (
        <Questions address={validation.address} />
      ) : (
        <InfoMessage title="Invalid address" text="This link does not contain a valid Solana address." />
      )}
    </>
  );
}

function Questions({ address }: { address: string }) {
  const { state, answer, reload } = useQuestions(address);
  const { network } = readApiConfig();

  if (state.status === 'loading') {
    const text = readingText(state.pagesRead, state.waitSeconds);
    return <LoadingMessage text={text} />;
  }
  if (state.status === 'error') {
    return <InfoMessage title="Could not load the questions" text={state.message} actionLabel="Try again" onAction={reload} />;
  }

  return (
    <FlatList
      data={state.items}
      keyExtractor={(item) => item.question.id}
      renderItem={({ item }) => (
        <QuestionCard
          item={item}
          saving={state.saving === item.question.event_id}
          busy={state.saving !== null}
          onAnswer={answer}
        />
      )}
      contentContainerClassName="pb-6"
      ListHeaderComponent={
        <View>
          {network ? <NetworkBadge network={network} /> : null}
          {state.items.length > 0 ? (
            <Reveal style={{ paddingHorizontal: 16, paddingTop: 12, paddingBottom: 12 }}>
             <View className="flex-row items-center gap-3 rounded-lg border border-rule bg-leaf p-4">
              <View className="flex-1">
              <Text className="text-sm leading-5 text-muted">
                Your answers narrow the result. Each one is kept on this device as a sealed record, and a later answer
                to the same receipt replaces the earlier one without erasing it.
              </Text>
              <Text className="pt-2 text-sm leading-5 text-muted">
                Open questions come first, then the ones you marked “I don’t know”, then the answered ones. Inside each
                group the answer that narrows the result most is at the top, and a receipt with no market price goes
                last.
              </Text>
              </View>
              <Mascot pose="guard" width={56} />
             </View>
            </Reveal>
          ) : null}
          {!state.historyComplete ? (
            <Text accessibilityRole="alert" className="px-4 pt-2 text-xs leading-5 text-debit">
              The history was not read in full, so some receipts may be missing here.
            </Text>
          ) : null}
          {state.saveError ? (
            <Text accessibilityRole="alert" className="px-4 pt-2 text-xs leading-5 text-debit">
              {state.saveError}
            </Text>
          ) : null}
        </View>
      }
      ListEmptyComponent={
        <InfoMessage pose="wave" title="Nothing to ask" text="No receipt in this wallet needs an answer." />
      }
      className="bg-ink"
      contentInsetAdjustmentBehavior="automatic"
    />
  );
}
