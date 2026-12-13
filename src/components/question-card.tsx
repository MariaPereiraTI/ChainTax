import { View } from 'react-native';

import type { AnswerValue } from '@/api/types';
import type { QuestionItem } from '@/hooks/use-questions';
import { displayLocalDate, displayLocalTime, displayTokenAmount, displayUsd, shortenAddress } from '@/lib/format';
import { ANSWER_LABEL, narrowingText } from '@/lib/questions';

import { Diamond } from './diamond';
import { PressableScale } from './motion';
import { Text } from './text';

const CHOICES: AnswerValue[] = ['market_value', 'no_cost', 'dont_know'];

interface QuestionCardProps {
  item: QuestionItem;
  /** True while this card's answer is being sealed. */
  saving: boolean;
  /** True while any answer is being sealed: one at a time keeps the chain in order. */
  busy: boolean;
  onAnswer: (eventId: string, value: AnswerValue) => void;
}

/** One receipt and the question the chain cannot answer: did it cost anything? */
export function QuestionCard({ item, saving, busy, onAnswer }: QuestionCardProps) {
  const { event, transaction } = item.receipt;
  const asset = event.asset.symbol ?? shortenAddress(event.asset.mint ?? 'unknown');
  const claim = event.price;
  const market =
    claim.proof_level === 'reference'
      ? `Worth about ${displayUsd(claim.value_usd.point)} when it arrived`
      : 'No market price when it arrived';
  // Only while the question is unanswered: afterwards the range already moved.
  const narrowing = item.answer === null ? narrowingText(item.question.voi) : null;
  const when = transaction.block_time
    ? `${displayLocalDate(transaction.block_time)}, ${displayLocalTime(transaction.block_time)}`
    : 'Time not given by the network';

  return (
    <View className="mx-4 mb-3 rounded-lg border border-rule bg-leaf p-4" accessibilityLabel={`Question about ${asset}`}>
      <View className="flex-row items-baseline justify-between gap-3">
        <Text className="font-plex-medium text-xl text-credit" style={{ fontVariant: ['tabular-nums'] }}>
          +{displayTokenAmount(event.amount)} {asset}
        </Text>
        <Text className="text-xs text-faint">{when}</Text>
      </View>
      <Text className="mt-1 text-sm text-muted">{market}</Text>
      {narrowing ? <Text className="mt-1 text-xs leading-5 text-brass">{narrowing}</Text> : null}
      <Text className="mt-3 text-sm leading-5 text-paper">
        The chain shows this arrived, not why. Did it cost you anything?
      </Text>

      <View className="mt-3">
        {CHOICES.map((value) => {
          const selected = item.answer === value;
          return (
            <PressableScale
              key={value}
              wrapperStyle={{ marginTop: 8 }}
              accessibilityRole="button"
              accessibilityState={{ selected, disabled: busy }}
              disabled={busy}
              className={`min-h-11 flex-row items-center gap-2.5 rounded-md border px-3 py-2 ${
                selected ? 'border-brass bg-ink' : 'border-rule'
              }`}
              onPress={() => onAnswer(item.question.event_id, value)}>
              <Diamond size={8} hollow={!selected} />
              <Text className={selected ? 'font-plex-semibold text-sm text-brass' : 'text-sm text-paper'}>
                {ANSWER_LABEL[value]}
              </Text>
            </PressableScale>
          );
        })}
      </View>
      {saving ? <Text className="mt-2 text-xs text-muted">Sealing your answer…</Text> : null}
      {item.answer === 'dont_know' ? (
        <Text className="mt-2 text-xs leading-5 text-muted">
          Recorded. The question stays open, and the result keeps covering both answers.
        </Text>
      ) : null}
    </View>
  );
}
