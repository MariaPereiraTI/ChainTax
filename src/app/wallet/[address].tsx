import { Stack, useLocalSearchParams } from 'expo-router';
import { FlatList, Text } from 'react-native';

import { readApiConfig } from '@/api/config';
import { userMessageFor } from '@/api/errors';
import type { WalletEventsResponse } from '@/api/types';
import { CoinGeckoAttribution } from '@/components/coingecko-attribution';
import { SampleDataBanner } from '@/components/sample-data-banner';
import { InfoMessage, LoadingMessage } from '@/components/screen-message';
import { TransactionCard } from '@/components/transaction-card';
import { useWalletEvents } from '@/hooks/use-wallet-events';
import { formatLocalDateTime, shortenAddress } from '@/lib/format';
import { validateSolanaAddress } from '@/lib/solana-address';

export default function WalletTimelineScreen() {
  const { address = '' } = useLocalSearchParams<{ address: string }>();
  const validation = validateSolanaAddress(address);

  return (
    <>
      <Stack.Screen options={{ title: shortenAddress(address) }} />
      {validation.valid ? (
        <WalletTimeline address={validation.address} />
      ) : (
        // A deep link can carry any text: it never reaches the API unless it is a valid address.
        <InfoMessage title="Invalid address" text="This link does not contain a valid Solana address." />
      )}
    </>
  );
}

function WalletTimeline({ address }: { address: string }) {
  const { state, reload } = useWalletEvents(address);
  const { useSampleData } = readApiConfig();

  if (state.status === 'loading') {
    return <LoadingMessage text="Reading the wallet history…" />;
  }
  if (state.status === 'error') {
    return (
      <InfoMessage
        title="Could not load this wallet"
        text={userMessageFor(state.error)}
        actionLabel="Try again"
        onAction={reload}
      />
    );
  }

  const { data } = state;
  return (
    <FlatList
      data={data.transactions}
      keyExtractor={(transaction) => transaction.signature}
      renderItem={({ item }) => <TransactionCard transaction={item} />}
      ListHeaderComponent={useSampleData ? <SampleDataBanner /> : undefined}
      ListEmptyComponent={
        <InfoMessage title="No transactions" text="This address has no transactions on Solana mainnet." />
      }
      ListFooterComponent={<TimelineFooter data={data} />}
      contentContainerClassName="py-2"
    />
  );
}

function TimelineFooter({ data }: { data: WalletEventsResponse }) {
  const { from, history_complete: historyComplete } = data.page;
  const coverage = historyComplete
    ? 'This is the full history available from the network.'
    : from
      ? `Showing transactions since ${formatLocalDateTime(from)}. Older history is not loaded yet.`
      : null;

  return (
    <>
      {coverage ? <Text className="px-6 pt-3 text-center text-xs text-slate-500">{coverage}</Text> : null}
      <CoinGeckoAttribution />
    </>
  );
}
