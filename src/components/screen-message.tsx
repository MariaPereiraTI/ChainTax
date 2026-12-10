import { ActivityIndicator, Pressable, Text, View } from 'react-native';

import { colors } from '@/theme/colors';

export function LoadingMessage({ text }: { text: string }) {
  return (
    <View className="flex-1 items-center justify-center gap-3 px-6">
      <ActivityIndicator color={colors.accent} />
      <Text className="text-center text-sm text-slate-400">{text}</Text>
    </View>
  );
}

interface InfoMessageProps {
  title: string;
  text: string;
  actionLabel?: string;
  onAction?: () => void;
}

/** Centered message for error and empty states, with an optional action button. */
export function InfoMessage({ title, text, actionLabel, onAction }: InfoMessageProps) {
  return (
    <View className="flex-1 items-center justify-center gap-2 px-6">
      <Text className="text-center text-lg font-semibold text-white">{title}</Text>
      <Text className="text-center text-sm text-slate-400">{text}</Text>
      {actionLabel && onAction ? (
        <Pressable
          accessibilityRole="button"
          className="mt-3 rounded-lg bg-sky-500 px-5 py-2.5 active:bg-sky-600"
          onPress={onAction}>
          <Text className="font-semibold text-slate-950">{actionLabel}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}
