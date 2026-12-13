import { ActivityIndicator, View } from 'react-native';

import { userMessageFor } from '@/api/errors';
import type { Coverage, LoadMoreState } from '@/hooks/use-wallet-timeline';
import { displayLocalDate } from '@/lib/format';
import type { TimelineSection } from '@/lib/timeline';
import { colors } from '@/theme/colors';

import { Diamond } from './diamond';
import { PressableScale } from './motion';
import { Text } from './text';

const SECTION_NOTE: Record<TimelineSection['kind'], string | null> = {
  month: null,
  unknown_date: 'The network did not return a time for these transactions.',
  unclassified: 'Not counted in any total: ChainTax could not tell what these transactions did.',
};

export function TimelineSectionHeader({ section }: { section: TimelineSection }) {
  const note = SECTION_NOTE[section.kind];
  return (
    <View className="bg-ink px-4 pb-3 pt-5">
      <View className="flex-row items-center gap-3">
        <Diamond size={7} />
        <Text accessibilityRole="header" className="font-plex-semibold text-base text-paper">
          {section.title}
        </Text>
        <View className="h-px flex-1 bg-rule" />
      </View>
      {note ? <Text className="mt-1 text-xs leading-5 text-muted">{note}</Text> : null}
    </View>
  );
}

/** Which period the loaded pages cover: the RPC may not keep old history. */
export function CoverageNote({ coverage }: { coverage: Coverage }) {
  if (!coverage.from || !coverage.to) {
    return null;
  }
  const period = `${displayLocalDate(coverage.from)} to ${displayLocalDate(coverage.to)}`;
  const status = coverage.historyComplete ? 'This is the full history.' : 'Older history loads as you scroll.';
  return (
    <Text className="px-4 pt-3 text-xs leading-5 text-muted">
      Covering {period}. {status}
    </Text>
  );
}

/** Warns that some listed transactions could not be read, so they are missing from the list. */
export function UnreadableNote({ count }: { count: number }) {
  if (count <= 0) {
    return null;
  }
  const subject = count === 1 ? '1 transaction' : `${count} transactions`;
  return (
    <Text accessibilityRole="alert" className="px-4 pt-2 text-xs leading-5 text-debit">
      {subject} could not be read from the network. {count === 1 ? 'It is' : 'They are'} not shown and not counted
      in any total.
    </Text>
  );
}

interface LoadMoreFooterProps {
  state: LoadMoreState;
  hasMore: boolean;
  onLoadMore: () => void;
}

export function LoadMoreFooter({ state, hasMore, onLoadMore }: LoadMoreFooterProps) {
  if (state.status === 'loading') {
    return (
      <View className="items-center py-4">
        <ActivityIndicator accessibilityLabel="Loading older transactions" color={colors.brass} />
      </View>
    );
  }
  if (state.status === 'error') {
    return (
      <View className="items-center gap-2 px-6 py-4">
        <Text className="text-center text-xs text-debit">{userMessageFor(state.error)}</Text>
        <FooterButton label="Try again" disabled={state.retryBlocked} onPress={onLoadMore} />
      </View>
    );
  }
  if (hasMore) {
    return (
      <View className="items-center py-4">
        <FooterButton label="Load older transactions" onPress={onLoadMore} />
      </View>
    );
  }
  return null;
}

interface FooterButtonProps {
  label: string;
  disabled?: boolean;
  onPress: () => void;
}

function FooterButton({ label, disabled = false, onPress }: FooterButtonProps) {
  return (
    <PressableScale
      accessibilityRole="button"
      accessibilityState={{ disabled }}
      disabled={disabled}
      className={`min-h-11 justify-center rounded-lg border px-5 ${disabled ? 'border-rule opacity-50' : 'border-brass active:bg-leaf'}`}
      onPress={onPress}>
      <Text className="font-plex-medium text-sm text-brass">{label}</Text>
    </PressableScale>
  );
}
