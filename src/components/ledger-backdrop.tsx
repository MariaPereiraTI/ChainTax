import { View } from 'react-native';

import { colors } from '@/theme/colors';

const LINE_GAP = 36;

/** The ruled page of a ledger behind a screen: the lines fade out toward the bottom. */
export function LedgerBackdrop({ lines = 14 }: { lines?: number }) {
  return (
    <View pointerEvents="none" style={{ position: 'absolute', top: 0, left: 0, right: 0, height: lines * LINE_GAP }}>
      {Array.from({ length: lines }, (_, index) => (
        <View
          key={index}
          style={{
            position: 'absolute',
            top: index * LINE_GAP,
            left: 0,
            right: 0,
            height: 1,
            backgroundColor: colors.rule,
            opacity: 0.55 * (1 - index / lines),
          }}
        />
      ))}
    </View>
  );
}
