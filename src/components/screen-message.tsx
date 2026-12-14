import { ActivityIndicator, View } from 'react-native';

import { colors } from '@/theme/colors';

import { Mascot, type MascotPose } from './mascot';
import { PressableScale, Reveal } from './motion';
import { Text } from './text';

export function LoadingMessage({ text }: { text: string }) {
  return (
    <View className="flex-1 items-center justify-center gap-3 bg-ink px-6">
      <Mascot pose="peek" width={120} waiting />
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
  /** The mascot's pose: peek for what was not found, wave for nothing to do. */
  pose?: MascotPose;
}

/** Message for error and empty states, with an optional action button. */
export function InfoMessage({ title, text, actionLabel, onAction, pose = 'peek' }: InfoMessageProps) {
  return (
    <View className="flex-1 items-center justify-center gap-2 bg-ink px-8 py-10">
      <Reveal style={{ alignItems: 'center' }}>
        <Mascot pose={pose} width={pose === 'peek' ? 140 : 96} style={{ marginBottom: 12 }} />
      </Reveal>
      <Text accessibilityRole="header" className="text-center font-plex-semibold text-lg text-paper">
        {title}
      </Text>
      <Text className="text-center text-sm leading-5 text-muted">{text}</Text>
      {actionLabel && onAction ? (
        <PressableScale
          accessibilityRole="button"
          wrapperStyle={{ marginTop: 16 }}
          className="rounded-md bg-brass px-5 py-2.5 active:bg-brass-deep"
          onPress={onAction}>
          <Text className="font-plex-semibold text-ink">{actionLabel}</Text>
        </PressableScale>
      ) : null}
    </View>
  );
}
