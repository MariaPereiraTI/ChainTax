import { useState } from 'react';
import { Modal, Pressable, ScrollView, View } from 'react-native';

import type { NoPriceClaim, PriceClaim, ReferencePriceClaim } from '@/api/types';
import { displayUsd } from '@/lib/format';
import { describeReferenceProof, type ProofRow, rangeLine, verdictLine } from '@/lib/price-proof';

import { CoinGeckoAttribution } from './coingecko-attribution';
import { noPriceReasonText, ProofMark } from './proof-mark';
import { Text } from './text';

/** What the user tapped: a label such as "+1.5 SOL" and the price claim behind its USD value. */
export interface ProofSubject {
  title: string;
  claim: PriceClaim;
}

/** A fact on one line: label on the left, value on the right. */
function FactRow({ row }: { row: ProofRow }) {
  return (
    <View className="flex-row gap-4 border-b border-rule py-3">
      <Text className="w-[34%] text-xs leading-5 text-faint">{row.label}</Text>
      <Text selectable className="flex-1 text-sm leading-5 text-paper">
        {row.value}
      </Text>
    </View>
  );
}

/** A long value (request, hash) gets the full width under its label. */
function StackedRow({ row }: { row: ProofRow }) {
  return (
    <View className="border-b border-rule py-3">
      <Text className="text-xs text-faint">{row.label}</Text>
      <Text selectable className="mt-1 text-sm leading-5 text-paper">
        {row.value}
      </Text>
    </View>
  );
}

function ReferenceBody({ claim }: { claim: ReferencePriceClaim }) {
  const [showTechnical, setShowTechnical] = useState(false);
  const rows = describeReferenceProof(claim);
  const range = rangeLine(claim.value_usd);

  return (
    <>
      <View className="mt-3 rounded-lg border border-rule bg-ink p-4">
        <View className="flex-row items-baseline justify-between gap-3">
          <Text className="font-plex-medium text-4xl text-paper" style={{ fontVariant: ['tabular-nums'] }}>
            ≈ {displayUsd(claim.value_usd.point)}
          </Text>
          <ProofMark level="reference" />
        </View>
        {range ? (
          <Text className="mt-1 text-sm text-muted" style={{ fontVariant: ['tabular-nums'] }}>
            Range {range}
          </Text>
        ) : null}
      </View>
      <Text className="mt-3 text-sm leading-5 text-paper">{verdictLine(claim)}</Text>

      <View className="mt-3 border-t border-rule">
        {rows
          .filter((row) => row.group === 'evidence')
          .map((row, index) => (
            <FactRow key={`${row.label}-${index}`} row={row} />
          ))}
      </View>

      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: showTechnical }}
        className="min-h-11 justify-center active:opacity-60"
        onPress={() => setShowTechnical((shown) => !shown)}>
        <Text className="font-plex-medium text-sm text-brass">
          {showTechnical ? 'Hide technical details' : 'Show technical details'}
        </Text>
      </Pressable>
      {showTechnical
        ? rows
            .filter((row) => row.group === 'technical')
            .map((row, index) => <StackedRow key={`${row.label}-${index}`} row={row} />)
        : null}
    </>
  );
}

function NoPriceBody({ claim }: { claim: NoPriceClaim }) {
  return (
    <>
      <View className="mt-3 flex-row items-baseline justify-between gap-3 rounded-lg border border-rule bg-ink p-4">
        <Text className="font-plex-medium text-2xl text-paper">No price</Text>
        <ProofMark level="no_price" />
      </View>
      <Text className="mt-3 text-sm leading-5 text-paper">
        ChainTax shows no value here instead of guessing one. This movement is not counted in any USD total.
      </Text>
      <View className="mt-3 border-t border-rule">
        <FactRow row={{ label: 'Reason', value: noPriceReasonText(claim.reason), group: 'evidence' }} />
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
    <Modal visible={subject !== null} transparent animationType="slide" onRequestClose={onClose} statusBarTranslucent>
      <View className="flex-1 justify-end bg-black/60">
        <Pressable accessibilityLabel="Dismiss" className="flex-1" onPress={onClose} />
        {subject ? (
          <View className="max-h-[90%] rounded-t-3xl border-t border-brass/40 bg-leaf">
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
              <Text selectable className="text-sm text-muted">
                {subject.title}
              </Text>
              {subject.claim.proof_level === 'reference' ? (
                <ReferenceBody claim={subject.claim} />
              ) : (
                <NoPriceBody claim={subject.claim} />
              )}
              <CoinGeckoAttribution />
            </ScrollView>
          </View>
        ) : null}
      </View>
    </Modal>
  );
}
