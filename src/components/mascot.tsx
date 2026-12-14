import { useEffect, useState } from 'react';
import { Animated, Image, type ImageSourcePropType, type StyleProp, type ViewStyle } from 'react-native';

import { EASE_OUT, useReduceMotion } from './motion';

const POSES = {
  /** Looks over an edge with a magnifying glass: searching, waiting, nothing found yet. */
  peek: { source: require('../../assets/images/mascot/jaca-peek.webp') as ImageSourcePropType, ratio: 886 / 430 },
  /** Waves: a welcome, or a screen where there is nothing to do. */
  wave: { source: require('../../assets/images/mascot/jaca-wave.webp') as ImageSourcePropType, ratio: 663 / 894 },
  /** Arms crossed: the read-only promise. */
  guard: { source: require('../../assets/images/mascot/jaca-guard.webp') as ImageSourcePropType, ratio: 509 / 766 },
} as const;

export type MascotPose = keyof typeof POSES;

export interface MascotReaction {
  kind: 'hop' | 'shake';
  /** A new id plays the reaction again. */
  id: number;
}

interface MascotProps {
  pose: MascotPose;
  width: number;
  style?: StyleProp<ViewStyle>;
  /** Plays a one-off reaction: a hop for good news, a shake for a refusal. */
  reaction?: MascotReaction | null;
  /** A slow bob while the app waits. */
  waiting?: boolean;
}

/** The ChainTax mascot: a crocodile with a magnifying glass, who reacts to what the person does. */
export function Mascot({ pose, width, style, reaction = null, waiting = false }: MascotProps) {
  const { source, ratio } = POSES[pose];
  const reduce = useReduceMotion();
  const [lift] = useState(() => new Animated.Value(0));
  const [turn] = useState(() => new Animated.Value(0));

  useEffect(() => {
    if (!reaction || reduce) {
      return;
    }
    if (reaction.kind === 'hop') {
      Animated.sequence([
        Animated.timing(lift, { toValue: -10, duration: 170, easing: EASE_OUT, useNativeDriver: true }),
        Animated.timing(lift, { toValue: 0, duration: 260, easing: EASE_OUT, useNativeDriver: true }),
      ]).start();
      return;
    }
    Animated.sequence([-1, 0.8, -0.5, 0.25, 0].map((value) =>
      Animated.timing(turn, { toValue: value, duration: 90, easing: EASE_OUT, useNativeDriver: true }),
    )).start();
  }, [reaction, reduce, lift, turn]);

  useEffect(() => {
    if (!waiting || reduce) {
      return;
    }
    const bob = Animated.loop(
      Animated.sequence([
        Animated.timing(lift, { toValue: -5, duration: 1100, easing: EASE_OUT, useNativeDriver: true }),
        Animated.timing(lift, { toValue: 0, duration: 1100, easing: EASE_OUT, useNativeDriver: true }),
      ]),
    );
    bob.start();
    return () => bob.stop();
  }, [waiting, reduce, lift]);

  return (
    <Animated.View
      pointerEvents="none"
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
      style={[
        style,
        {
          transform: [
            { translateY: lift },
            { rotate: turn.interpolate({ inputRange: [-1, 1], outputRange: ['-5deg', '5deg'] }) },
          ],
        },
      ]}>
      <Image source={source} style={{ width, height: width / ratio }} resizeMode="contain" />
    </Animated.View>
  );
}
