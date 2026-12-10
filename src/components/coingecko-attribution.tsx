import { Linking, Text } from 'react-native';

const COINGECKO_URL = 'https://www.coingecko.com';

/** Required on every screen that shows CoinGecko data (CoinGecko attribution guide). */
export function CoinGeckoAttribution() {
  return (
    <Text className="py-4 text-center text-xs text-slate-500">
      Data provided by{' '}
      <Text
        accessibilityRole="link"
        className="text-sky-400 underline"
        onPress={() => Linking.openURL(COINGECKO_URL)}>
        CoinGecko
      </Text>
    </Text>
  );
}
