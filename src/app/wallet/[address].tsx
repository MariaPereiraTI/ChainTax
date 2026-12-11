import { Stack, useLocalSearchParams } from 'expo-router';
import { SectionList, Text } from 'react-native';

import { readApiConfig } from '@/api/config';
import { userMessageFor } from '@/api/errors';
import { CoinGeckoAttribution } from '@/components/coingecko-attribution';
import { SampleDataBanner } from '@/components/sample-data-banner';
import { InfoMessage, LoadingMessage } from '@/components/screen-message';
import { CoverageNote, LoadMoreFooter, TimelineSectionHeader } from '@/components/timeline-parts';
import { TransactionCard } from '@/components/transaction-card';
import { useWalletTimeline } from '@/hooks/use-wallet-timeline';
import { shortenAddress } from '@/lib/format';
import { validateSolanaAddress } from '@/lib/solana-address';
import { groupTimeline } from '@/lib/timeline';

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
  const { state, loadMore, reload } = useWalletTimeline(address);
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

  const hasMore = state.nextCursor !== null;
  // Older pages load on scroll only when nothing is pending; after an error the user retries.
  const loadMoreOnScroll = () => {
    if (state.loadMore.status === 'idle') {
      loadMore();
    }
  };

  return (
    <SectionList
      sections={groupTimeline(state.transactions)}
      keyExtractor={(transaction) => transaction.signature}
      renderItem={({ item }) => <TransactionCard transaction={item} />}
      renderSectionHeader={({ section }) => <TimelineSectionHeader section={section} />}
      stickySectionHeadersEnabled
      ListHeaderComponent={
        <>
          {useSampleData ? <SampleDataBanner /> : null}
          <CoverageNote coverage={state.coverage} />
        </>
      }
      ListEmptyComponent={
        <InfoMessage title="No transactions" text="This address has no transactions on Solana mainnet." />
      }
      ListFooterComponent={
        <>
          <LoadMoreFooter state={state.loadMore} hasMore={hasMore} onLoadMore={loadMore} />
          {!hasMore && state.coverage.historyComplete && state.transactions.length > 0 ? (
            <Text className="px-6 pt-3 text-center text-xs text-slate-500">
              This is the full history available from the network.
            </Text>
          ) : null}
          <CoinGeckoAttribution />
        </>
      }
      onEndReached={hasMore ? loadMoreOnScroll : undefined}
      onEndReachedThreshold={0.5}
      contentContainerClassName="pb-2"
    />
  );
}
