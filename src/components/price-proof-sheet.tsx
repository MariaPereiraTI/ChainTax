import { Modal, Pressable, ScrollView, View } from 'react-native';

import type { NoPriceClaim, PriceClaim, ReferencePriceClaim } from '@/api/types';
import { displayUsd } from '@/lib/format';
import { describeReferenceProof } from '@/lib/price-proof';

import { CoinGeckoAttribution } from './coingecko-attribution';
import { noPriceReasonText } from './proof-mark';
import { Text } from './text';

/** What the user tapped: a label such as "+1.5 SOL" and the price claim behind its USD value. */
export interface ProofSubject {
  title: string;
  claim: PriceClaim;
}

function ProofRowView({ label, value }: { label: string; value: string }) {
  return (
    <View className="border-b border-rule py-3">
      <Text className="text-xs text-faint">{label}</Text>
      <Text selectable className="mt-0.5 text-sm leading-5 text-paper">
        {value}
      </Text>
    </View>
  );
}

function ReferenceBody({ claim }: { claim: ReferencePriceClaim }) {
  return (
    <>
      <Text className="mt-1 font-plex-medium text-2xl text-paper" style={{ fontVariant: ['tabular-nums'] }}>
        ≈ {displayUsd(claim.value_usd.point)}
      </Text>
      <Text className="mt-0.5 text-xs text-muted" style={{ fontVariant: ['tabular-nums'] }}>
        Range {displayUsd(claim.value_usd.lo)} to {displayUsd(claim.value_usd.hi)}
      </Text>
      <Text className="mt-3 text-sm leading-5 text-muted">
        The value is the amount times the price of the nearest hourly candle. The range is that candle&apos;s low
        and high, so the real value stays inside it.
      </Text>
      <View className="mt-2">
        {describeReferenceProof(claim).map((row) => (
          <ProofRowView key={row.label} label={row.label} value={row.value} />
        ))}
      </View>
    </>
  );
}

function NoPriceBody({ claim }: { claim: NoPriceClaim }) {
  return (
    <>
      <Text className="mt-1 font-plex-medium text-lg text-paper">No price</Text>
      <Text className="mt-3 text-sm leading-5 text-muted">
        ChainTax shows no value here instead of guessing one. This movement is not counted in any USD total.
      </Text>
      <View className="mt-2">
        <ProofRowView label="Reason" value={noPriceReasonText(claim.reason)} />
      </View>
    </>
  );
}

interface PriceProofSheetProps {
  subject: ProofSubject | null;
  onClose: () => void;
}

/** Bottom sheet that explains where a USD value comes from, using only what the API sent. */
export function PriceProofSheet({ subject, onClose }: PriceProofSheetProps) {
  return (
    <Modal
      visible={subject !== null}
      transparent
      animationType="slide"
      onRequestClose={onClose}
      statusBarTranslucent>
      <View className="flex-1 justify-end bg-black/60">
        <Pressable accessibilityLabel="Close" className="flex-1" onPress={onClose} />
        {subject ? (
          <View className="max-h-[85%] rounded-t-2xl border-t border-rule bg-leaf">
            <ScrollView contentContainerClassName="px-5 pb-4 pt-5">
              <Text accessibilityRole="header" className="font-plex-semibold text-lg text-paper">
                Why this number?
              </Text>
              <Text selectable className="mt-3 text-sm text-muted">
                {subject.title}
              </Text>
              {subject.claim.proof_level === 'reference' ? (
                <ReferenceBody claim={subject.claim} />
              ) : (
                <NoPriceBody claim={subject.claim} />
              )}
              <CoinGeckoAttribution />
            </ScrollView>
            <Pressable
              accessibilityRole="button"
              className="mx-5 mb-6 items-center rounded-md border border-brass py-3 active:bg-ink"
              onPress={onClose}>
              <Text className="font-plex-medium text-base text-brass">Close</Text>
            </Pressable>
          </View>
        ) : null}
      </View>
    </Modal>
  );
}
