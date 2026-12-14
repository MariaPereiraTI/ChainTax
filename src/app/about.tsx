import { Stack } from 'expo-router';
import Constants from 'expo-constants';
import { Linking, Pressable, ScrollView, View } from 'react-native';

import { CoinGeckoAttribution } from '@/components/coingecko-attribution';
import { Mascot } from '@/components/mascot';
import { Reveal } from '@/components/motion';
import { Text } from '@/components/text';

const SOURCE_URL = 'https://github.com/MariaPereiraTI/ChainTax';

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <View className="mt-6 border-t border-rule pt-4">
      <Text accessibilityRole="header" className="font-plex-semibold text-base text-paper">
        {title}
      </Text>
      <View className="mt-2 gap-2">{children}</View>
    </View>
  );
}

function Paragraph({ children }: { children: React.ReactNode }) {
  return <Text className="text-sm leading-6 text-muted">{children}</Text>;
}

/** What ChainTax is, what it never does, where its prices come from and under which licence it is shared. */
export default function AboutScreen() {
  const version = Constants.expoConfig?.version;
  return (
    <>
      <Stack.Screen options={{ title: 'About' }} />
      <ScrollView className="bg-ink" contentInsetAdjustmentBehavior="automatic" contentContainerClassName="px-5 pb-8 pt-4">
        <Reveal style={{ flexDirection: 'row', alignItems: 'flex-end', justifyContent: 'space-between' }}>
          <View>
            <Text className="font-plex-semibold text-3xl text-paper">ChainTax</Text>
            {version ? <Text className="mt-1 text-xs text-faint">Version {version}</Text> : null}
          </View>
          <Mascot pose="guard" width={72} />
        </Reveal>
        <Text className="mt-3 text-base leading-6 text-muted">
          A read-only ledger of a Solana wallet in US dollars. Every value shows the price behind it, and a result is
          a range, never a single number the data cannot support.
        </Text>

        <Section title="What it never does">
          <Paragraph>
            ChainTax only reads public blockchain data. It never asks for your private key or seed phrase, never signs
            anything and cannot move your funds.
          </Paragraph>
        </Section>

        <Section title="Not tax, legal or financial advice">
          <Paragraph>
            ChainTax reports facts and ranges. It does not say how a tax authority will treat your transactions, and
            it does not recommend a way of counting cost: it shows FIFO and average cost side by side. Ask a
            qualified professional before you file anything.
          </Paragraph>
        </Section>

        <Section title="Where the prices come from">
          <Paragraph>
            Prices are hourly candles from CoinGecko, shown as a range. They are reference prices, not proof of what
            a trade paid. When there is no price, ChainTax says so and leaves the movement out of every total.
          </Paragraph>
          <Paragraph>
            On Solana devnet nothing is traded, so a price there is the mainnet price of the same asset.
          </Paragraph>
        </Section>

        <Section title="Your answers">
          <Paragraph>
            The answers you give about your receipts are kept on this device, as a chain of sealed records. To seal
            an answer and to work out the result, the app sends them to the ChainTax API, which keeps nothing.
          </Paragraph>
        </Section>

        <Section title="Open source">
          <Paragraph>ChainTax is free software under the MIT licence.</Paragraph>
          <Pressable
            accessibilityRole="link"
            className="min-h-11 justify-center active:opacity-60"
            onPress={() => void Linking.openURL(SOURCE_URL)}>
            <Text className="font-plex-medium text-sm text-brass">View the source on GitHub</Text>
          </Pressable>
        </Section>

        <CoinGeckoAttribution />
      </ScrollView>
    </>
  );
}
