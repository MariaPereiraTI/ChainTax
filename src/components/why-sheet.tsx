import { Linking, Modal, Pressable, ScrollView, View } from 'react-native';

import type { CostedSale, CostingMethod, Network, WalletTransaction } from '@/api/types';
import { displayLocalDateTime, displayTokenAmount, shortenAddress } from '@/lib/format';
import { describeReferenceProof, verdictLine } from '@/lib/price-proof';
import { intervalText, saleReasonText, shareOfRange } from '@/lib/result';
import { explorerUrl, findSaleSource } from '@/lib/why';

import { CoinGeckoAttribution } from './coingecko-attribution';
import { Diamond } from './diamond';
import { noPriceReasonText } from './proof-mark';
import { RawCheckRow } from './raw-check-row';
import { METHOD_LABEL } from './result-parts';
import { Text } from './text';

export interface WhySubject {
  sale: CostedSale;
  assetName: string;
  method: CostingMethod;
  totalGain: Parameters<typeof shareOfRange>[1];
}

interface WhySheetProps {
  subject: WhySubject | null;
  transactions: WalletTransaction[];
  network: Network;
  onClose: () => void;
}

function Step({ number, title, children }: { number: number; title: string; children: React.ReactNode }) {
  return (
    <View className="ml-1 mt-5 border-l border-rule pl-4">
      <View className="absolute -left-[4.5px] top-1.5">
        <Diamond size={8} />
      </View>
      <Text accessibilityRole="header" className="font-plex-semibold text-sm text-paper">
        {number}. {title}
      </Text>
      {children}
    </View>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <View className="border-b border-rule py-3">
      <Text className="text-xs text-faint">{label}</Text>
      <Text selectable className="mt-1 text-sm leading-5 text-paper">
        {value}
      </Text>
    </View>
  );
}

/** From a number of the result down to the stored responses it was made of, one step at a time. */
export function WhySheet({ subject, transactions, network, onClose }: WhySheetProps) {
  return (
    <Modal visible={subject !== null} transparent animationType="slide" onRequestClose={onClose} statusBarTranslucent>
      <View className="flex-1 justify-end bg-black/60">
        <Pressable accessibilityLabel="Dismiss" className="flex-1" onPress={onClose} />
        {subject ? (
          <View className="max-h-[92%] rounded-t-3xl border-t border-brass/40 bg-leaf">
            <View importantForAccessibility="no" className="mt-2.5 h-1 w-10 self-center rounded-full bg-rule" />
            <View className="flex-row items-center justify-between px-5 pt-2">
              <Text accessibilityRole="header" className="font-plex-semibold text-lg text-paper">
                Why this number?
              </Text>
              <Pressable
                accessibilityRole="button"
                hitSlop={8}
                className="min-h-11 justify-center pl-4 active:opacity-60"
                onPress={onClose}>
                <Text className="font-plex-medium text-base text-brass">Close</Text>
              </Pressable>
            </View>
            <ScrollView contentContainerClassName="px-5 pb-6">
              <WhyChain subject={subject} transactions={transactions} network={network} />
              <CoinGeckoAttribution />
            </ScrollView>
          </View>
        ) : null}
      </View>
    </Modal>
  );
}

function WhyChain({ subject, transactions, network }: { subject: WhySubject; transactions: WalletTransaction[]; network: Network }) {
  const { sale, assetName, method, totalGain } = subject;
  const source = findSaleSource(sale.id, transactions);
  const range = intervalText(sale.gain);
  const share = shareOfRange(sale, totalGain);
  const price = source?.event.price ?? null;

  return (
    <>
      <Step number={1} title="The result">
        {range ? (
          <Text className="mt-1 font-plex-medium text-3xl text-paper" style={{ fontVariant: ['tabular-nums'] }}>
            {range}
          </Text>
        ) : (
          <Text className="mt-1 text-sm leading-5 text-debit">Unknown. {saleReasonText(sale.reason)}</Text>
        )}
        <Text className="mt-1 text-sm leading-5 text-muted">
          Selling price minus the cost of what was sold, counted by {METHOD_LABEL[method]}.
          {share !== null ? ` This sale is ${share}% of the width of the total range.` : ''} The cost comes from the
          earlier receipts of this asset.
        </Text>
      </Step>

      <Step number={2} title="The sale">
        {source ? (
          <>
            <Fact label="What was sold" value={`${displayTokenAmount(source.event.amount)} ${assetName}`} />
            <Fact label="When" value={displayLocalDateTime(source.transaction.block_time ?? '')} />
            <Fact label="Transaction" value={source.transaction.signature} />
            <Pressable
              accessibilityRole="link"
              className="min-h-11 justify-center active:opacity-60"
              onPress={() => void Linking.openURL(explorerUrl(source.transaction.signature, network))}>
              <Text className="font-plex-medium text-sm text-brass">Open in Solana Explorer</Text>
            </Pressable>
          </>
        ) : (
          <Text className="mt-1 text-sm leading-5 text-muted">
            This sale is not in the history the app holds, so its transaction cannot be shown.
          </Text>
        )}
      </Step>

      <Step number={3} title="The price">
        {price?.proof_level === 'reference' ? (
          <>
            <Text className="mt-1 text-sm leading-5 text-paper">{verdictLine(price)}</Text>
            {describeReferenceProof(price)
              .filter((row) => row.group === 'evidence')
              .map((row) => (
                <Fact key={row.label} label={row.label} value={row.value} />
              ))}
          </>
        ) : price ? (
          <Text className="mt-1 text-sm leading-5 text-paper">
            No price: {noPriceReasonText(price.reason)} ChainTax shows no value instead of guessing one.
          </Text>
        ) : (
          <Text className="mt-1 text-sm leading-5 text-muted">No price evidence is available for this sale.</Text>
        )}
      </Step>

      <Step number={4} title="The stored responses">
        <Text className="mt-1 text-sm leading-5 text-muted">
          The API keeps the exact answers it was given. Fetch one and the app hashes it again, so you do not have to take
          its word for it.
        </Text>
        {source ? <RawCheckRow label={`Solana transaction ${shortenAddress(source.transaction.signature)}`} hash={source.transaction.raw_hash} /> : null}
        {price?.proof_level === 'reference' ? <RawCheckRow label="CoinGecko price response" hash={price.raw_hash} /> : null}
      </Step>
    </>
  );
}
