import { useEffect, useState } from 'react';
import { Animated, View } from 'react-native';

import { EASE_IN_OUT, useReduceMotion } from './motion';

import { Text } from './text';

const ENTRY_COUNT = 4;

/** One shared pulse, so the bars breathe together instead of flickering apart. */
function useShimmer() {
  const reduce = useReduceMotion();
  const [pulse] = useState(() => new Animated.Value(0.55));
  useEffect(() => {
    if (reduce) {
      return;
    }
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(pulse, { toValue: 1, duration: 900, easing: EASE_IN_OUT, useNativeDriver: true }),
        Animated.timing(pulse, { toValue: 0.55, duration: 900, easing: EASE_IN_OUT, useNativeDriver: true }),
      ]),
    );
    loop.start();
    return () => loop.stop();
  }, [reduce, pulse]);
  return pulse;
}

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
  const pulse = useShimmer();
  return (
    <View accessibilityRole="progressbar" accessibilityLabel={text} className="flex-1 bg-ink">
      <Text className="px-4 pb-2 pt-4 text-xs text-muted">{text}</Text>
      <Animated.View style={{ opacity: pulse }}>
        {Array.from({ length: ENTRY_COUNT }, (_, index) => (
          <SkeletonEntry key={index} />
        ))}
      </Animated.View>
    </View>
  );
}
