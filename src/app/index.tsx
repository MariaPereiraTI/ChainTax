import { Text, View } from 'react-native';

export default function Index() {
  return (
    <View className="flex-1 items-center justify-center gap-2 bg-slate-950 px-6">
      <Text className="text-3xl font-bold text-white">ChainTax</Text>
      <Text className="text-center text-base text-slate-400">
        A proof-carrying ledger for Solana wallets.
      </Text>
    </View>
  );
}
