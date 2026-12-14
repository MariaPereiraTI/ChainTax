import { type ReactNode, useEffect, useState } from 'react';
import {
  AccessibilityInfo,
  Animated,
  Easing,
  Pressable,
  type PressableProps,
  type StyleProp,
  type ViewStyle,
} from 'react-native';

/**
 * Motion for the whole app, in one place so every screen moves the same way.
 *
 * Entrances start fast and settle (a strong ease-out); things that cross the screen use ease-in-out;
 * nothing uses a plain ease-in, which feels slow at the moment the eye is watching. Only opacity and
 * transforms animate, so the work stays on the native thread. Everything collapses to "already
 * there" when the person asked the system for reduced motion.
 */
export const EASE_OUT = Easing.bezier(0.23, 1, 0.32, 1);
export const EASE_IN_OUT = Easing.bezier(0.77, 0, 0.175, 1);

/** True when the system asks for less motion. */
export function useReduceMotion(): boolean {
  const [reduce, setReduce] = useState(false);
  useEffect(() => {
    let active = true;
    Promise.resolve(AccessibilityInfo.isReduceMotionEnabled?.())
      .then((value) => {
        if (active) {
          setReduce(value === true);
        }
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, []);
  return reduce;
}

interface RevealProps {
  children: ReactNode;
  /** Wait before it starts, in milliseconds. A group of reveals uses shrinking gaps, never equal ones. */
  delay?: number;
  /** How far it travels up while it fades in. The lead of a group travels furthest. */
  distance?: number;
  duration?: number;
  style?: StyleProp<ViewStyle>;
}

/** Fades its content in and lifts it into place once, when it first appears. */
export function Reveal({ children, delay = 0, distance = 14, duration = 520, style }: RevealProps) {
  const reduce = useReduceMotion();
  const [progress] = useState(() => new Animated.Value(0));

  useEffect(() => {
    const animation = Animated.timing(progress, {
      toValue: 1,
      duration: reduce ? 0 : duration,
      delay: reduce ? 0 : delay,
      easing: EASE_OUT,
      useNativeDriver: true,
    });
    animation.start();
    return () => animation.stop();
  }, [reduce, progress, delay, duration]);

  return (
    <Animated.View
      style={[
        style,
        {
          opacity: progress,
          transform: [{ translateY: progress.interpolate({ inputRange: [0, 1], outputRange: [distance, 0] }) }],
        },
      ]}>
      {children}
    </Animated.View>
  );
}

interface PressableScaleProps extends PressableProps {
  className?: string;
  /** Layout of the wrapper that scales (margins, flex): the pressable itself fills it. */
  wrapperStyle?: StyleProp<ViewStyle>;
  /** How small it gets while pressed. Subtle: 0.95 to 0.98. */
  scaleTo?: number;
  /** Stretch the pressable to the height of the wrapper, for a button beside a taller sibling in a row. */
  fill?: boolean;
}

/** A pressable that gives back a small, quick press, so the screen feels like it heard the touch. */
export function PressableScale({
  wrapperStyle,
  scaleTo = 0.97,
  fill = false,
  onPressIn,
  onPressOut,
  disabled,
  style,
  ...props
}: PressableScaleProps) {
  const [scale] = useState(() => new Animated.Value(1));
  const reduce = useReduceMotion();

  const to = (value: number, duration: number) => {
    if (reduce || disabled) {
      return;
    }
    Animated.timing(scale, { toValue: value, duration, easing: EASE_OUT, useNativeDriver: true }).start();
  };

  return (
    <Animated.View style={[wrapperStyle, { transform: [{ scale }] }]}>
      <Pressable
        {...props}
        disabled={disabled}
        style={[fill ? { flexGrow: 1 } : null, style as StyleProp<ViewStyle>]}
        onPressIn={(event) => {
          to(scaleTo, 110);
          onPressIn?.(event);
        }}
        onPressOut={(event) => {
          to(1, 180);
          onPressOut?.(event);
        }}
      />
    </Animated.View>
  );
}
