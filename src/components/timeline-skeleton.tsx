import { View } from 'react-native';

import { Text } from './text';

const ENTRY_COUNT = 4;

function Bar({ className }: { className: string }) {
  return <View className={`rounded bg-rule ${className}`} />;
}

/** The outline of one ledger entry: date column, kind and time, one price leg. */
function SkeletonEntry() {
  return (
    <View className="flex-row gap-3 border-b border-rule px-4 py-4">
      <View className="w-11 gap-1.5 pt-1">
        <Bar className="h-4 w-6" />
        <Bar className="h-3 w-8" />
      </View>
      <View className="flex-1 gap-3">
        <View className="flex-row items-center justify-between">
          <Bar className="h-4 w-20" />
          <Bar className="h-3 w-14" />
        </View>
        <View className="flex-row items-center justify-between">
          <Bar className="h-4 w-28" />
          <Bar className="h-4 w-16" />
        </View>
        <Bar className="h-3 w-40" />
      </View>
    </View>
  );
}

/** Shown while the first page loads: the outline of the list, so the screen does not jump. */
export function TimelineSkeleton({ text }: { text: string }) {
  return (
    <View accessibilityRole="progressbar" accessibilityLabel={text} className="flex-1 bg-ink">
      <Text className="px-4 pb-2 pt-4 text-xs text-muted">{text}</Text>
      {Array.from({ length: ENTRY_COUNT }, (_, index) => (
        <SkeletonEntry key={index} />
      ))}
    </View>
  );
}
