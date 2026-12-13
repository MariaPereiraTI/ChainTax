import { useState } from 'react';
import { View } from 'react-native';

import { checkRawResponse, type RawCheck } from '@/lib/raw-check';

import { PressableScale } from './motion';
import { Text } from './text';

interface RawCheckRowProps {
  label: string;
  /** The `raw_hash` the API sent for this response. */
  hash: string;
}

function ResultText({ check }: { check: RawCheck }) {
  switch (check.status) {
    case 'matches':
      return (
        <>
          <Text className="font-plex-medium text-sm text-credit">
            Checked on this device: the stored response ({check.bytes} bytes) hashes to this value.
          </Text>
          <Text selectable className="mt-2 text-xs leading-5 text-muted">
            {check.preview}
          </Text>
        </>
      );
    case 'mismatch':
      return (
        <Text className="text-sm leading-5 text-debit">
          The stored response does not hash to this value, so it is not shown. It hashed to {check.actual}.
        </Text>
      );
    case 'gone':
      return (
        <Text className="text-sm leading-5 text-muted">
          The response is no longer stored: the API keeps them for 30 days. The hash above still names it.
        </Text>
      );
    case 'error':
      return <Text className="text-sm leading-5 text-debit">{check.message}</Text>;
  }
}

/** One stored response of the proof: its hash and a button that fetches it and hashes it again. */
export function RawCheckRow({ label, hash }: RawCheckRowProps) {
  const [check, setCheck] = useState<RawCheck | null>(null);
  const [checking, setChecking] = useState(false);

  async function run() {
    setChecking(true);
    setCheck(await checkRawResponse(hash));
    setChecking(false);
  }

  return (
    <View className="mt-3 rounded-lg border border-rule bg-ink p-3">
      <Text className="text-xs text-faint">{label}</Text>
      <Text selectable className="mt-1 text-xs leading-5 text-paper">
        {hash}
      </Text>
      <PressableScale
        accessibilityRole="button"
        accessibilityState={{ busy: checking, disabled: checking }}
        disabled={checking}
        wrapperStyle={{ marginVertical: 8, alignSelf: 'flex-start' }}
        className="min-h-11 justify-center rounded-md border border-brass/50 px-4 active:bg-leaf"
        onPress={run}>
        <Text className="font-plex-medium text-sm text-brass">
          {checking ? 'Checking…' : check ? 'Check again' : 'Fetch it and check the hash'}
        </Text>
      </PressableScale>
      {check ? <ResultText check={check} /> : null}
    </View>
  );
}
