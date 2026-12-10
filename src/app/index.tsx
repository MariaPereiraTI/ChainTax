import * as Clipboard from 'expo-clipboard';
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, Text, TextInput, View } from 'react-native';

import { type AddressValidationError, validateSolanaAddress } from '@/lib/solana-address';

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

  const submit = () => {
    const result = validateSolanaAddress(input);
    if (!result.valid) {
      setError(VALIDATION_MESSAGE[result.error]);
      return;
    }
    router.push({ pathname: '/wallet/[address]', params: { address: result.address } });
  };

  return (
    <KeyboardAvoidingView
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      className="flex-1 justify-center bg-slate-950 px-6">
      <Text className="text-4xl font-bold text-white">ChainTax</Text>
      <Text className="mt-2 text-base text-slate-400">
        A proof-carrying ledger for Solana wallets, in US dollars.
      </Text>

      <Text className="mt-10 text-sm font-medium text-slate-300">Wallet address</Text>
      <View className="mt-2 flex-row items-center gap-2">
        <TextInput
          accessibilityLabel="Wallet address"
          autoCapitalize="none"
          autoCorrect={false}
          className="flex-1 rounded-lg border border-slate-700 bg-slate-900 px-3 py-3 font-mono text-sm text-white"
          onChangeText={updateInput}
          onSubmitEditing={submit}
          placeholder="Paste a public Solana address"
          placeholderTextColor="#64748b"
          returnKeyType="go"
          spellCheck={false}
          value={input}
        />
        <Pressable
          accessibilityRole="button"
          className="rounded-lg border border-slate-700 px-3 py-3 active:bg-slate-800"
          onPress={pasteFromClipboard}>
          <Text className="text-sm font-semibold text-sky-400">Paste</Text>
        </Pressable>
      </View>
      {error ? (
        <Text accessibilityRole="alert" className="mt-2 text-sm text-rose-400">
          {error}
        </Text>
      ) : null}

      <Pressable
        accessibilityRole="button"
        className="mt-6 items-center rounded-lg bg-sky-500 py-3.5 active:bg-sky-600"
        onPress={submit}>
        <Text className="text-base font-semibold text-slate-950">View timeline</Text>
      </Pressable>

      <Text className="mt-8 text-xs leading-5 text-slate-500">
        ChainTax only reads public blockchain data. It never asks for your private key or seed
        phrase, never signs anything and cannot move your funds.
      </Text>
    </KeyboardAvoidingView>
  );
}
