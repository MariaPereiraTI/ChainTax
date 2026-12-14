import { router, Stack, useFocusEffect, useLocalSearchParams } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import { ScrollView, View } from 'react-native';

import { readApiConfig } from '@/api/config';
import type { CostingMethod } from '@/api/types';
import { ExportButton } from '@/components/export-button';
import { Diamond } from '@/components/diamond';
import { PressableScale } from '@/components/motion';
import { NetworkBadge } from '@/components/network-badge';
import { WhySheet, type WhySubject } from '@/components/why-sheet';
import { AssetSales, MethodPicker, ResultHeadline } from '@/components/result-parts';
import { InfoMessage, LoadingMessage } from '@/components/screen-message';
import { Text } from '@/components/text';
import { useResult } from '@/hooks/use-result';
import { readingText } from '@/lib/loading-text';
import { validateSolanaAddress } from '@/lib/solana-address';

export default function ResultScreen() {
  const { address = '' } = useLocalSearchParams<{ address: string }>();
  const validation = validateSolanaAddress(address);

  return (
    <>
      <Stack.Screen options={{ title: 'Result' }} />
      {validation.valid ? (
        <Result address={validation.address} />
      ) : (
        <InfoMessage title="Invalid address" text="This link does not contain a valid Solana address." />
      )}
    </>
  );
}

function Result({ address }: { address: string }) {
  const { state, reload, refresh } = useResult(address);
  const { network } = readApiConfig();
  const [method, setMethod] = useState<CostingMethod>('fifo');
  const [why, setWhy] = useState<WhySubject | null>(null);

  // Coming back from the questions costs again, so the range shows the answers just given. The
  // first focus is the screen opening: it already reads everything.
  const firstFocus = useRef(true);
  useFocusEffect(
    useCallback(() => {
      if (firstFocus.current) {
        firstFocus.current = false;
        return;
      }
      refresh();
    }, [refresh]),
  );

  if (state.status === 'loading') {
    const text = readingText(state.pagesRead, state.waitSeconds);
    return <LoadingMessage text={text} />;
  }
  if (state.status === 'error') {
    return <InfoMessage title="Could not work out the result" text={state.message} actionLabel="Try again" onAction={reload} />;
  }

  const result = state.byMethod[method];
  const openQuestions = result.questions.filter((question) => question.state !== 'answered').length;

  return (
    <ScrollView className="bg-ink" contentInsetAdjustmentBehavior="automatic" contentContainerClassName="pb-8">
      {network ? <NetworkBadge network={network} /> : null}
      <ResultHeadline result={result} historyComplete={state.historyComplete} />
      <MethodPicker selected={method} byMethod={state.byMethod} onSelect={setMethod} />
      {openQuestions > 0 ? (
        <PressableScale
          accessibilityRole="button"
          accessibilityLabel={`Answer ${openQuestions} open questions to narrow the range`}
          wrapperStyle={{ marginHorizontal: 16, marginTop: 16 }}
          className="min-h-11 flex-row items-start gap-3 rounded-lg border border-rule bg-leaf px-4 py-3 active:bg-ink"
          onPress={() => router.push({ pathname: '/questions/[address]', params: { address } })}>
          <View className="pt-1.5">
            <Diamond />
          </View>
          <View className="flex-1">
            <Text className="font-plex-semibold text-sm text-brass">
              {openQuestions} open {openQuestions === 1 ? 'question' : 'questions'}
            </Text>
            <Text className="mt-0.5 text-xs leading-5 text-muted">
              While a receipt is unanswered its cost covers both cases, so the range is wider than it needs to be.
            </Text>
          </View>
          <Text className="font-plex-medium text-lg text-brass">›</Text>
        </PressableScale>
      ) : null}
      <View>
        {result.assets.map((asset) => (
          <AssetSales
            key={asset.asset}
            asset={asset}
            totalGain={result.total.gain}
            onSelectSale={(sale, assetName) => setWhy({ sale, assetName, method, totalGain: result.total.gain })}
          />
        ))}
      </View>
      <ExportButton address={address} method={method} />
      <WhySheet subject={why} transactions={state.transactions} network={state.network} onClose={() => setWhy(null)} />
    </ScrollView>
  );
}
