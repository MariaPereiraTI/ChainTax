import { View } from 'react-native';

/** The brass diamond that marks proof in the ledger. Filled for a mark, hollow for an absence. */
export function Diamond({ size = 8, hollow = false }: { size?: number; hollow?: boolean }) {
  return (
    <View
      importantForAccessibility="no"
      className={hollow ? 'border border-faint' : 'bg-brass'}
      style={{ width: size, height: size, transform: [{ rotate: '45deg' }] }}
    />
  );
}
