import * as Clipboard from 'expo-clipboard';
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, TextInput, View } from 'react-native';

import { LedgerBackdrop } from '@/components/ledger-backdrop';
import { Mascot, type MascotReaction } from '@/components/mascot';
import { PressableScale, Reveal } from '@/components/motion';
import { Text } from '@/components/text';
import { type AddressValidationError, validateSolanaAddress } from '@/lib/solana-address';
import { colors } from '@/theme/colors';

const VALIDATION_MESSAGE: Record<AddressValidationError, string> = {
  empty: 'Paste a Solana wallet address.',
  invalid_characters: 'This is not a Solana address: it has characters base58 does not use.',
  wrong_length: 'This is not a Solana address: it does not decode to 32 bytes.',
};

export default function AddressEntryScreen() {
  const router = useRouter();
  const [input, setInput] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [reaction, setReaction] = useState<MascotReaction | null>(null);

  const updateInput = (text: string) => {
    setInput(text);
    setError(null);
  };

  const pasteFromClipboard = async () => {
    updateInput((await Clipboard.getStringAsync()).trim());
  };

  const submit = () => {
    const result = validateSolanaAddress(input);
    if (!result.valid) {
      setError(VALIDATION_MESSAGE[result.error]);
      setReaction((last) => ({ kind: 'shake', id: (last?.id ?? 0) + 1 }));
      return;
    }
    setReaction((last) => ({ kind: 'hop', id: (last?.id ?? 0) + 1 }));
    router.push({ pathname: '/wallet/[address]', params: { address: result.address } });
  };

  return (
    <KeyboardAvoidingView
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      className="flex-1 bg-ink">
      <LedgerBackdrop />
      <ScrollView
        contentContainerClassName="grow justify-center px-6 py-10"
        keyboardShouldPersistTaps="handled">
        <Reveal distance={18}>
          <Text accessibilityRole="header" className="font-plex-semibold text-5xl text-paper">
            ChainTax
          </Text>
          <Text className="mt-3 text-base leading-6 text-muted">
            Every transaction of a Solana wallet in US dollars, with the price source behind each
            value.
          </Text>
        </Reveal>

        <Reveal delay={120} distance={12} style={{ marginTop: 36 }}>
          <Mascot pose="peek" width={150} reaction={reaction} style={{ marginLeft: 20, marginBottom: -6 }} />
          <View className="rounded-lg border border-rule bg-leaf p-4">
            <Text className="font-plex-medium text-sm text-paper">Wallet address</Text>
            <View className="mt-2 flex-row items-stretch gap-2">
              <TextInput
                accessibilityLabel="Wallet address"
                autoCapitalize="none"
                autoCorrect={false}
                className="flex-1 rounded-md border border-rule bg-ink px-3 py-3 font-plex text-sm text-paper focus:border-brass"
                onChangeText={updateInput}
                onSubmitEditing={submit}
                placeholder="Paste a public Solana address"
                placeholderTextColor={colors.faint}
                returnKeyType="go"
                selectionColor={colors.brass}
                spellCheck={false}
                value={input}
              />
              <PressableScale
                fill
                accessibilityRole="button"
                className="justify-center rounded-md border border-rule px-4 active:bg-ink"
                onPress={pasteFromClipboard}>
                <Text className="font-plex-medium text-sm text-brass">Paste</Text>
              </PressableScale>
            </View>
            {error ? (
              <Text accessibilityRole="alert" className="mt-2 text-sm text-debit">
                {error}
              </Text>
            ) : null}

            <PressableScale
              accessibilityRole="button"
              wrapperStyle={{ marginTop: 16 }}
              className="items-center rounded-md bg-brass py-3.5 active:bg-brass-deep"
              onPress={submit}>
              <Text className="font-plex-semibold text-base text-ink">View timeline</Text>
            </PressableScale>
          </View>
        </Reveal>

        <Reveal delay={220} distance={8}>
          <Text className="mt-10 border-t border-rule pt-4 text-xs leading-5 text-faint">
            ChainTax only reads public blockchain data. It never asks for your private key or seed
            phrase, never signs anything and cannot move your funds.
          </Text>
          <Pressable
            accessibilityRole="link"
            className="min-h-11 justify-center active:opacity-60"
            onPress={() => router.push('/about')}>
            <Text className="font-plex-medium text-sm text-brass">About ChainTax</Text>
          </Pressable>
        </Reveal>
      </ScrollView>
    </KeyboardAvoidingView>
  );
}
