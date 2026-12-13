import { Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { SectionList } from 'react-native';

import { readApiConfig } from '@/api/config';
import { userMessageFor } from '@/api/errors';
import { CoinGeckoAttribution } from '@/components/coingecko-attribution';
import { NetworkBadge } from '@/components/network-badge';
import { QuestionsLink } from '@/components/questions-link';
import { ResultLink } from '@/components/result-link';
import { SampleDataBanner } from '@/components/sample-data-banner';
import { InfoMessage } from '@/components/screen-message';
import { PriceProofSheet, type ProofSubject } from '@/components/price-proof-sheet';
import { Reveal } from '@/components/motion';
import { Text } from '@/components/text';
import { CoverageNote, LoadMoreFooter, TimelineSectionHeader, UnreadableNote } from '@/components/timeline-parts';
import { LedgerEntry } from '@/components/ledger-entry';
import { TimelineSkeleton } from '@/components/timeline-skeleton';
import { useWalletTimeline } from '@/hooks/use-wallet-timeline';
import { shortenAddress } from '@/lib/format';
import { validateSolanaAddress } from '@/lib/solana-address';
import { countEventsInTotals, receiptsByEventId } from '@/lib/questions';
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
  const { useSampleData, network } = readApiConfig();
  const [proofSubject, setProofSubject] = useState<ProofSubject | null>(null);

  if (state.status === 'loading') {
    return <TimelineSkeleton text="Reading the wallet history…" />;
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
    <>
      <SectionList
        sections={groupTimeline(state.transactions)}
        keyExtractor={(transaction) => transaction.signature}
        renderItem={({ item, index }) => {
          const entry = <LedgerEntry transaction={item} onExplain={setProofSubject} />;
          // Only the first rows above the fold play the entrance, so scrolling never replays it.
          return index < 4 ? (
            <Reveal delay={80 + index * 60} distance={10}>
              {entry}
            </Reveal>
          ) : (
            entry
          );
        }}
        renderSectionHeader={({ section }) => <TimelineSectionHeader section={section} />}
        stickySectionHeadersEnabled
        ListHeaderComponent={
          <>
            {network ? <NetworkBadge network={network} /> : null}
            {useSampleData ? <SampleDataBanner /> : null}
            <ResultLink address={address} eventCount={countEventsInTotals(state.transactions)} />
            <QuestionsLink address={address} receiptCount={receiptsByEventId(state.transactions).size} />
            <CoverageNote coverage={state.coverage} />
            <UnreadableNote count={state.coverage.unreadableCount} />
          </>
        }
        ListEmptyComponent={
          <InfoMessage title="No transactions" text={`This address has no transactions on Solana ${network === 'mainnet-beta' ? 'mainnet' : 'devnet'}.`} />
        }
        ListFooterComponent={
          <>
            <LoadMoreFooter state={state.loadMore} hasMore={hasMore} onLoadMore={loadMore} />
            {!hasMore && state.coverage.historyComplete && state.transactions.length > 0 ? (
              <Text className="px-6 pt-4 text-center text-xs text-faint">
                No older transactions.
              </Text>
            ) : null}
            <CoinGeckoAttribution />
          </>
        }
        onEndReached={hasMore ? loadMoreOnScroll : undefined}
        onEndReachedThreshold={0.5}
        contentContainerClassName="pb-2"
        contentInsetAdjustmentBehavior="automatic"
        className="bg-ink"
      />
      <PriceProofSheet subject={proofSubject} onClose={() => setProofSubject(null)} />
    </>
  );
}
