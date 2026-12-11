import { Text, View } from 'react-native';

import type { Asset, Fee, TransactionKind, WalletEvent, WalletTransaction } from '@/api/types';
import { displayLocalDateTime, displayTokenAmount, displayUsd, shortenAddress, UNAVAILABLE_TEXT } from '@/lib/format';

import { noPriceReasonText, ProofBadge } from './proof-badge';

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

function EventRow({ event }: { event: WalletEvent }) {
  const amountColor = event.direction === 'in' ? 'text-emerald-300' : 'text-rose-300';
  const { price } = event;

  return (
    <View className="flex-row items-start justify-between gap-3 py-1.5">
      <Text className={`flex-1 font-mono text-sm ${amountColor}`}>{signedAmount(event)}</Text>
      <View className="items-end gap-1">
        <ProofBadge price={price} />
        {price.proof_level === 'reference' ? (
          <Text className="text-xs text-slate-300">
            ≈ {displayUsd(price.value_usd?.point)}{' '}
            <Text className="text-slate-500">
              ({displayUsd(price.value_usd?.lo)}–{displayUsd(price.value_usd?.hi)})
            </Text>
          </Text>
        ) : (
          <Text className="text-xs text-slate-500">{noPriceReasonText(price.reason)}</Text>
        )}
      </View>
    </View>
  );
}

function FeeRow({ fee }: { fee: Fee }) {
  const value = fee.price.proof_level === 'reference' ? ` ≈ ${displayUsd(fee.price.value_usd?.point)}` : '';
  return (
    <Text className="pt-1 text-xs text-slate-500">
      Network fee: {displayTokenAmount(fee.amount)} SOL{value}
    </Text>
  );
}

export function TransactionCard({ transaction }: { transaction: WalletTransaction }) {
  const { kind, block_time: blockTime, succeeded, events, fee, signature } = transaction;

  return (
    <View className="mx-4 my-1.5 rounded-xl bg-slate-900 p-4">
      <View className="flex-row items-center justify-between">
        <Text className="text-base font-strong text-white">{kindLabel(kind)}</Text>
        <Text className="text-xs text-slate-400">
          {blockTime ? displayLocalDateTime(blockTime) : 'Time unknown'}
        </Text>
      </View>

      {!succeeded ? <Text className="mt-1 text-xs text-rose-300">Failed transaction</Text> : null}
      {kind === 'unclassified' ? (
        <Text className="mt-1 text-xs text-amber-300">Not counted in any total</Text>
      ) : null}

      <View className="mt-2">
        {events.map((event) => (
          <EventRow key={event.id} event={event} />
        ))}
      </View>

      {fee ? <FeeRow fee={fee} /> : null}
      <Text className="pt-1 font-mono text-xs text-slate-600">{shortenAddress(signature, 8)}</Text>
    </View>
  );
}
