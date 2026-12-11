import * as Clipboard from 'expo-clipboard';
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, TextInput, View } from 'react-native';

import { readApiConfig } from '@/api/config';
import { sampleWalletEvents, SAMPLE_WALLET_ADDRESS } from '@/api/sample-data';
import { LedgerEntry } from '@/components/ledger-entry';
import { Text } from '@/components/text';
import { type AddressValidationError, validateSolanaAddress } from '@/lib/solana-address';
import { colors } from '@/theme/colors';

/** A synthetic swap shown as an example of what the timeline looks like. */
const EXAMPLE_TRANSACTION = sampleWalletEvents(SAMPLE_WALLET_ADDRESS).transactions[0];

const VALIDATION_MESSAGE: Record<AddressValidationError, string> = {
  empty: 'Paste a Solana wallet address.',
  invalid_characters: 'This is not a Solana address: it has characters base58 does not use.',
  wrong_length: 'This is not a Solana address: it does not decode to 32 bytes.',
};

export default function AddressEntryScreen() {
  const router = useRouter();
  const [input, setInput] = useState('');
  const [error, setError] = useState<string | null>(null);

  const updateInput = (text: string) => {
    setInput(text);
    setError(null);
  };

  const pasteFromClipboard = async () => {
    updateInput((await Clipboard.getStringAsync()).trim());
  };

  const { demoWallet, useSampleData } = readApiConfig();

  const openWallet = (address: string) => {
    router.push({ pathname: '/wallet/[address]', params: { address } });
  };

  const submit = () => {
    const result = validateSolanaAddress(input);
    if (!result.valid) {
      setError(VALIDATION_MESSAGE[result.error]);
      return;
    }
    openWallet(result.address);
  };

  return (
    <KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : undefined} className="flex-1 bg-ink">
      <ScrollView
        contentContainerClassName="flex-grow justify-center px-6 py-10"
        keyboardShouldPersistTaps="handled">
        <Text accessibilityRole="header" className="font-plex-semibold text-4xl text-paper">
          ChainTax
        </Text>
        <Text className="mt-3 text-base leading-6 text-muted">
          Every transaction of a Solana wallet in US dollars, with the price source behind each value.
        </Text>

        <Text className="mt-12 font-plex-medium text-sm text-paper">Wallet address</Text>
        <View className="mt-2 flex-row items-stretch gap-2">
          <TextInput
            accessibilityLabel="Wallet address"
            autoCapitalize="none"
            autoCorrect={false}
            className="flex-1 rounded-md border border-rule bg-leaf px-3 py-3 font-plex text-sm text-paper"
            onChangeText={updateInput}
            onSubmitEditing={submit}
            placeholder="Paste a public Solana address"
            placeholderTextColor={colors.faint}
            returnKeyType="go"
            selectionColor={colors.brass}
            spellCheck={false}
            value={input}
          />
          <Pressable
            accessibilityRole="button"
            className="justify-center rounded-md border border-rule px-4 active:bg-leaf"
            onPress={pasteFromClipboard}>
            <Text className="font-plex-medium text-sm text-brass">Paste</Text>
          </Pressable>
        </View>
        {error ? (
          <Text accessibilityRole="alert" className="mt-2 text-sm text-debit">
            {error}
          </Text>
        ) : null}

        <Pressable
          accessibilityRole="button"
          className="mt-6 items-center rounded-md bg-brass py-3.5 active:bg-brass-deep"
          onPress={submit}>
          <Text className="font-plex-semibold text-base text-ink">View timeline</Text>
        </Pressable>
        {demoWallet ? (
          <Pressable
            accessibilityRole="button"
            className="mt-2 min-h-11 items-center justify-center active:opacity-60"
            onPress={() => openWallet(demoWallet)}>
            <Text className="font-plex-medium text-sm text-brass">
              {useSampleData ? 'Try a sample wallet' : 'Try the demo wallet'}
            </Text>
          </Pressable>
        ) : null}

        <View className="mt-8 border-t border-rule pt-4">
          <Text className="font-plex-medium text-sm text-paper">What you will see</Text>
          <Text className="mt-1 text-xs leading-5 text-faint">
            Each movement with its value in US dollars, the range it can fall in and the proof behind it.
            This is an example, not real data.
          </Text>
          <View className="-mx-4 mt-2" pointerEvents="none">
            <LedgerEntry transaction={EXAMPLE_TRANSACTION} />
          </View>
        </View>

        <Text className="pt-4 text-xs leading-5 text-faint">
          ChainTax only reads public blockchain data. It never asks for your private key or seed
          phrase, never signs anything and cannot move your funds.
        </Text>
      </ScrollView>
    </KeyboardAvoidingView>
  );
}
