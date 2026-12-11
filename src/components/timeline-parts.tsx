import { ActivityIndicator, Pressable, Text, View } from 'react-native';

import { userMessageFor } from '@/api/errors';
import type { Coverage, LoadMoreState } from '@/hooks/use-wallet-timeline';
import { displayLocalDate } from '@/lib/format';
import type { TimelineSection } from '@/lib/timeline';
import { colors } from '@/theme/colors';

const SECTION_NOTE: Record<TimelineSection['kind'], string | null> = {
  month: null,
  unknown_date: 'The network did not return a time for these transactions.',
  unclassified: 'Not counted in any total: ChainTax could not tell what these transactions did.',
};

export function TimelineSectionHeader({ section }: { section: TimelineSection }) {
  const note = SECTION_NOTE[section.kind];
  return (
    <View className="bg-slate-950 px-4 pb-1 pt-4">
      <Text accessibilityRole="header" className="text-sm font-strong uppercase tracking-wide text-slate-300">
        {section.title}
      </Text>
      {note ? <Text className="mt-0.5 text-xs text-slate-500">{note}</Text> : null}
    </View>
  );
}

/** Which period the loaded pages cover: the RPC may not keep old history. */
export function CoverageNote({ coverage }: { coverage: Coverage }) {
  if (!coverage.from || !coverage.to) {
    return null;
  }
  const period = `${displayLocalDate(coverage.from)} to ${displayLocalDate(coverage.to)}`;
  const status = coverage.historyComplete ? 'full history' : 'older history not loaded yet';
  return (
    <Text className="px-4 pt-2 text-xs text-slate-400">
      Covering {period} · {status}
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
        <ActivityIndicator accessibilityLabel="Loading older transactions" color={colors.accent} />
      </View>
    );
  }
  if (state.status === 'error') {
    return (
      <View className="items-center gap-2 px-6 py-4">
        <Text className="text-center text-xs text-rose-300">{userMessageFor(state.error)}</Text>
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
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled }}
      disabled={disabled}
      className={`rounded-lg border px-4 py-2 ${disabled ? 'border-slate-800' : 'border-slate-700 active:bg-slate-800'}`}
      onPress={onPress}>
      <Text className={`text-sm font-strong ${disabled ? 'text-slate-600' : 'text-sky-400'}`}>{label}</Text>
    </Pressable>
  );
}
