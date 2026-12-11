import { ActivityIndicator, Pressable, View } from 'react-native';

import { colors } from '@/theme/colors';

import { Text } from './text';

export function LoadingMessage({ text }: { text: string }) {
  return (
    <View className="flex-1 items-center justify-center gap-3 bg-ink px-6">
      <ActivityIndicator color={colors.brass} />
      <Text className="text-center text-sm text-muted">{text}</Text>
    </View>
  );
}

interface InfoMessageProps {
  title: string;
  text: string;
  actionLabel?: string;
  onAction?: () => void;
}

/** Message for error and empty states, with an optional action button. */
export function InfoMessage({ title, text, actionLabel, onAction }: InfoMessageProps) {
  return (
    <View className="flex-1 items-center justify-center gap-2 bg-ink px-8 py-10">
      <Text accessibilityRole="header" className="text-center font-plex-semibold text-lg text-paper">
        {title}
      </Text>
      <Text className="text-center text-sm leading-5 text-muted">{text}</Text>
      {actionLabel && onAction ? (
        <Pressable
          accessibilityRole="button"
          className="mt-4 rounded-md bg-brass px-5 py-2.5 active:bg-brass-deep"
          onPress={onAction}>
          <Text className="font-plex-semibold text-ink">{actionLabel}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}
