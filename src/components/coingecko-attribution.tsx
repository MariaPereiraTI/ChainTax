import { Linking } from 'react-native';

import { Text } from './text';

const COINGECKO_URL = 'https://www.coingecko.com';

/** Required on every screen that shows CoinGecko data (CoinGecko attribution guide). */
export function CoinGeckoAttribution() {
  return (
    <Text className="py-5 text-center text-xs text-faint">
      Data provided by{' '}
      <Text
        accessibilityRole="link"
        className="font-plex-medium text-brass underline"
        onPress={() => Linking.openURL(COINGECKO_URL)}>
        CoinGecko
      </Text>
    </Text>
  );
}
