import type { ReactNode } from 'react';
import { Pressable, View } from 'react-native';

import type { Asset, Fee, TransactionKind, WalletEvent, WalletTransaction } from '@/api/types';
import {
  displayLocalTime,
  displayTokenAmount,
  displayUsd,
  localDayAndMonth,
  shortenAddress,
  UNAVAILABLE_TEXT,
} from '@/lib/format';
import { colors } from '@/theme/colors';

import type { ProofSubject } from './price-proof-sheet';
import { noPriceReasonText, ProofMark, RangeBar } from './proof-mark';
import { Text } from './text';

const KIND_LABEL: Record<TransactionKind, string> = {
  swap: 'Swap',
  payment: 'Payment',
  receipt: 'Receipt',
  fee: 'Network fee only',
  unclassified: 'Unclassified',
};

export function kindLabel(kind: TransactionKind): string {
  // A kind added to the API after this app version is shown as not classified.
  return KIND_LABEL[kind] ?? KIND_LABEL.unclassified;
}

function assetLabel(asset: Asset): string {
  return asset.symbol ?? shortenAddress(asset.mint ?? 'unknown');
}

function signedAmount(event: WalletEvent): string {
  const amount = displayTokenAmount(event.amount);
  if (amount === UNAVAILABLE_TEXT) {
    return `${assetLabel(event.asset)} amount ${UNAVAILABLE_TEXT}`;
  }
  const sign = event.direction === 'in' ? '+' : '−';
  return `${sign}${amount} ${assetLabel(event.asset)}`;
}

/** The ledger's left column: day and month, or a dash when the network gave no time. */
function DateColumn({ blockTime }: { blockTime: string | null }) {
  const date = localDayAndMonth(blockTime);
  return (
    <View className="h-14 w-12 items-center justify-center rounded-md border border-rule bg-ink">
      {date ? (
        <>
          <Text className="font-plex-semibold text-lg leading-6 text-paper">{date.day}</Text>
          <Text className="text-[11px] uppercase leading-4 text-faint">{date.month}</Text>
        </>
      ) : (
        <Text className="font-plex-semibold text-lg leading-6 text-faint">–</Text>
      )}
    </View>
  );
}

const KIND_GLYPH: Record<TransactionKind, string> = {
  swap: '⇄',
  payment: '↗',
  receipt: '↙',
  fee: '·',
  unclassified: '?',
};

/** A small round glyph that says what kind of movement this is before the words are read. */
function KindGlyph({ kind }: { kind: TransactionKind }) {
  return (
    <View
      importantForAccessibility="no-hide-descendants"
      accessibilityElementsHidden
      className="h-6 w-6 items-center justify-center rounded-full border border-brass/40">
      <Text className="font-plex-medium text-xs text-brass">{KIND_GLYPH[kind] ?? KIND_GLYPH.unclassified}</Text>
    </View>
  );
}

type ExplainHandler = (subject: ProofSubject) => void;

interface TappableProps {
  subject: ProofSubject;
  onExplain?: ExplainHandler;
  className: string;
  /** Extra touch area for rows that are shorter than the 44pt minimum. */
  hitSlop?: number;
  children: ReactNode;
}

/** Opens "Why this number?" for what it wraps. Without a handler it is a plain view. */
function Tappable({ subject, onExplain, className, hitSlop, children }: TappableProps) {
  if (!onExplain) {
    return <View className={className}>{children}</View>;
  }
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityHint="Shows where this value comes from"
      hitSlop={hitSlop}
      android_ripple={{ color: `${colors.brass}2a` }}
      className={`${className} active:opacity-60`}
      onPress={() => onExplain(subject)}>
      {children}
    </Pressable>
  );
}

function EventLine({ event, onExplain }: { event: WalletEvent; onExplain?: ExplainHandler }) {
  const subject = { title: signedAmount(event), claim: event.price };
  const amountColor = event.direction === 'in' ? 'text-credit' : 'text-debit';
  const { price } = event;

  return (
    <Tappable subject={subject} onExplain={onExplain} className="min-h-11 justify-center gap-1 py-2">
      <View className="flex-row items-baseline justify-between gap-3">
        <Text className={`flex-1 font-plex-medium text-base ${amountColor}`} style={{ fontVariant: ['tabular-nums'] }}>
          {subject.title}
        </Text>
        {price.proof_level === 'reference' ? (
          <Text className="font-plex-medium text-[15px] text-paper" style={{ fontVariant: ['tabular-nums'] }}>
            ≈ {displayUsd(price.value_usd?.point)}
          </Text>
        ) : null}
      </View>

      {price.proof_level === 'reference' ? (
        <View className="flex-row items-center justify-between gap-3">
          <View className="flex-row items-center gap-2">
            <RangeBar value={price.value_usd} />
            <Text className="text-xs text-muted" style={{ fontVariant: ['tabular-nums'] }}>
              {displayUsd(price.value_usd?.lo)}–{displayUsd(price.value_usd?.hi)}
            </Text>
          </View>
          <ProofMark level="reference" />
        </View>
      ) : (
        <View className="flex-row items-center justify-between gap-3">
          <Text className="flex-1 text-xs text-muted">{noPriceReasonText(price.reason)}</Text>
          <ProofMark level="no_price" />
        </View>
      )}
    </Tappable>
  );
}

function FeeLine({ fee, onExplain }: { fee: Fee; onExplain?: ExplainHandler }) {
  const value = fee.price.proof_level === 'reference' ? `≈ ${displayUsd(fee.price.value_usd?.point)}` : null;
  const subject = { title: `Network fee ${displayTokenAmount(fee.amount)} SOL`, claim: fee.price };
  return (
    <Tappable subject={subject} onExplain={onExplain} hitSlop={12} className="flex-row justify-between gap-3 pt-2">
      <Text className="text-xs text-faint" style={{ fontVariant: ['tabular-nums'] }}>
        Network fee: {displayTokenAmount(fee.amount)} SOL
      </Text>
      {value ? (
        <Text className="text-xs text-faint" style={{ fontVariant: ['tabular-nums'] }}>
          {value}
        </Text>
      ) : null}
    </Tappable>
  );
}

/** One transaction as a ledger entry: date column, kind and time, each movement with its proof. */
export function LedgerEntry({
  transaction,
  onExplain,
}: {
  transaction: WalletTransaction;
  onExplain?: ExplainHandler;
}) {
  const { kind, block_time: blockTime, succeeded, events, fee, signature } = transaction;

  return (
    <View className="mx-4 mb-3 flex-row gap-3 rounded-lg border border-rule bg-leaf p-3">
      <DateColumn blockTime={blockTime} />

      <View className="flex-1">
        <View className="flex-row items-baseline justify-between gap-3">
          <View className="flex-row items-center gap-2">
            <KindGlyph kind={kind} />
            <Text className="font-plex-semibold text-base text-paper">{kindLabel(kind)}</Text>
          </View>
          <Text className="text-xs text-faint">
            {blockTime ? displayLocalTime(blockTime) : 'Time unknown'}
          </Text>
        </View>

        {!succeeded ? <Text className="mt-1 text-xs text-debit">Failed transaction</Text> : null}

        {events.length > 0 ? (
          <View className="mt-1">
            {events.map((event) => (
              <EventLine key={event.id} event={event} onExplain={onExplain} />
            ))}
          </View>
        ) : null}

        {fee ? <FeeLine fee={fee} onExplain={onExplain} /> : null}
        <Text selectable className="mt-2 border-t border-rule pt-2 text-xs text-faint">
          {shortenAddress(signature, 8)}
        </Text>
      </View>
    </View>
  );
}
