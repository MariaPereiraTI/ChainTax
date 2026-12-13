import { Pressable, View } from 'react-native';

import type { CostedAsset, CostedSale, CostingMethod, CostingResponse } from '@/api/types';
import { displayLocalDate, displayTokenAmount, shortenAddress } from '@/lib/format';
import { intervalText, saleReasonText, shareOfRange } from '@/lib/result';

import { Diamond } from './diamond';
import { PressableScale, Reveal } from './motion';
import { Text } from './text';

export const METHOD_LABEL: Record<CostingMethod, string> = {
  fifo: 'FIFO',
  average_cost: 'Average cost',
};

interface ResultHeadlineProps {
  result: CostingResponse;
  historyComplete: boolean;
}

/** The result of the whole wallet as a range, with what is missing from it said next to it. */
export function ResultHeadline({ result, historyComplete }: ResultHeadlineProps) {
  const { total } = result;
  const range = intervalText(total.gain);
  const left = total.sales - total.known;
  return (
    <Reveal style={{ paddingHorizontal: 16, paddingTop: 16 }}>
     <View className="rounded-lg border border-rule bg-leaf p-4">
      <View className="flex-row items-center gap-2">
        <Diamond size={7} />
        <Text className="text-xs text-faint">Realized result, in US dollars</Text>
      </View>
      {range ? (
        <Text accessibilityRole="header" className="mt-1 font-plex-medium text-4xl leading-[44px] text-paper" style={{ fontVariant: ['tabular-nums'] }}>
          {range}
        </Text>
      ) : (
        <Text accessibilityRole="header" className="mt-1 font-plex-medium text-2xl text-paper">
          No result yet
        </Text>
      )}
      <Text className="mt-1 text-sm leading-5 text-muted">
        {total.sales === 0
          ? 'This wallet has no sale in the history read, so there is nothing to compute.'
          : `${total.known} of ${total.sales} ${total.sales === 1 ? 'sale counts' : 'sales count'} in this range.`}
      </Text>
      {left > 0 ? (
        <Text accessibilityRole="alert" className="mt-2 text-xs leading-5 text-debit">
          {left} {left === 1 ? 'sale is' : 'sales are'} left out because {left === 1 ? 'its' : 'their'} result is unknown.
          The reason is under each sale below.
        </Text>
      ) : null}
      {!historyComplete ? (
        <Text accessibilityRole="alert" className="mt-2 text-xs leading-5 text-debit">
          The history was not read in full, so older transactions may be missing from this result.
        </Text>
      ) : null}
     </View>
    </Reveal>
  );
}

interface MethodPickerProps {
  selected: CostingMethod;
  byMethod: Record<CostingMethod, CostingResponse>;
  onSelect: (method: CostingMethod) => void;
}

/** The same history under both methods, side by side. Facts to compare, never a recommendation. */
export function MethodPicker({ selected, byMethod, onSelect }: MethodPickerProps) {
  const methods: CostingMethod[] = ['fifo', 'average_cost'];
  return (
    <View className="px-4 pt-4">
      <Text className="text-xs leading-5 text-muted">
        The same history under two ways of counting the cost. ChainTax shows both and does not say which to use.
      </Text>
      <View className="mt-2 flex-row gap-2">
        {methods.map((method) => {
          const active = method === selected;
          return (
            <PressableScale
              key={method}
              wrapperStyle={{ flex: 1 }}
              accessibilityRole="button"
              accessibilityState={{ selected: active }}
              className={`min-h-11 justify-center rounded-lg border px-3 py-2.5 ${
                active ? 'border-brass bg-leaf' : 'border-rule'
              }`}
              onPress={() => onSelect(method)}>
              <View className="flex-row items-center gap-1.5">
                {active ? <Diamond size={6} /> : null}
                <Text className={active ? 'font-plex-semibold text-sm text-brass' : 'text-sm text-paper'}>
                  {METHOD_LABEL[method]}
                </Text>
              </View>
              <Text className="mt-0.5 text-xs text-muted" style={{ fontVariant: ['tabular-nums'] }}>
                {intervalText(byMethod[method].total.gain) ?? 'No result yet'}
              </Text>
            </PressableScale>
          );
        })}
      </View>
    </View>
  );
}

interface SaleRowProps {
  sale: CostedSale;
  totalGain: CostingResponse['total']['gain'];
  onSelect: (sale: CostedSale) => void;
}

function SaleRow({ sale, totalGain, onSelect }: SaleRowProps) {
  const range = intervalText(sale.gain);
  const share = shareOfRange(sale, totalGain);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityHint="Shows where this number comes from"
      className="min-h-11 border-t border-rule px-4 py-3 active:bg-ink"
      onPress={() => onSelect(sale)}>
      <View className="flex-row items-baseline justify-between gap-3">
        <Text className="text-sm text-paper">Sold {displayTokenAmount(sale.quantity)}</Text>
        <Text className="text-xs text-faint">{displayLocalDate(sale.at)}</Text>
      </View>
      {range ? (
        <>
          <Text className="mt-1 font-plex-medium text-base text-paper" style={{ fontVariant: ['tabular-nums'] }}>
            {range}
          </Text>
          {share !== null ? (
            <Text className="mt-0.5 text-xs text-muted">{share}% of the width of the total range</Text>
          ) : null}
        </>
      ) : (
        <Text className="mt-1 text-xs leading-5 text-debit">Result unknown. {saleReasonText(sale.reason)}</Text>
      )}
      <View className="mt-2 flex-row items-center gap-1.5">
        <Diamond size={6} />
        <Text className="text-xs text-brass">Why this number?</Text>
      </View>
    </Pressable>
  );
}

/** One asset and the sales that make up its part of the result. */
export function AssetSales({
  asset,
  totalGain,
  onSelectSale,
}: {
  asset: CostedAsset;
  totalGain: CostingResponse['total']['gain'];
  onSelectSale: (sale: CostedSale, assetName: string) => void;
}) {
  const { sales } = asset.ledger;
  if (sales.length === 0) {
    return null;
  }
  const name = asset.symbol ?? shortenAddress(asset.asset);
  return (
    <View className="px-4 pt-5">
      <View className="overflow-hidden rounded-lg border border-rule bg-leaf">
        <View className="px-4 py-3">
          <Text accessibilityRole="header" className="font-plex-semibold text-base text-paper">
            {name}
          </Text>
          <Text className="text-xs text-muted" style={{ fontVariant: ['tabular-nums'] }}>
            {intervalText(asset.ledger.total.gain) ?? 'No result yet'}
          </Text>
        </View>
        {sales.map((sale) => (
          <SaleRow key={sale.id} sale={sale} totalGain={totalGain} onSelect={(picked) => onSelectSale(picked, name)} />
        ))}
      </View>
    </View>
  );
}
