import { isAvailableAsync, shareAsync } from 'expo-sharing';
import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, View } from 'react-native';

import { toApiRequestError, userMessageFor } from '@/api/errors';
import type { CostingMethod } from '@/api/types';
import { exportAccountantPackage } from '@/lib/export-package';
import { LedgerStoreError } from '@/lib/ledger-store';
import { colors } from '@/theme/colors';

import { Diamond } from './diamond';
import { PressableScale } from './motion';
import { METHOD_LABEL } from './result-parts';
import { Text } from './text';

const CONTENTS = ['CSV files', 'How it is counted', 'Your answers', 'Stored responses'];

type ExportState =
  | { status: 'idle' }
  | { status: 'working'; waitSeconds: number | null }
  | { status: 'error'; message: string }
  | { status: 'done' };

/** Hands the accountant's package of the wallet to the share sheet, counted by the method on screen. */
export function ExportButton({ address, method }: { address: string; method: CostingMethod }) {
  const [state, setState] = useState<ExportState>({ status: 'idle' });
  const controller = useRef<AbortController | null>(null);

  // Leaving the screen cancels a package that is still being built.
  useEffect(() => () => controller.current?.abort(), []);

  async function run() {
    controller.current?.abort();
    const abort = new AbortController();
    controller.current = abort;
    setState({ status: 'working', waitSeconds: null });
    try {
      const built = await exportAccountantPackage(address, method, abort.signal, (waitSeconds) =>
        setState({ status: 'working', waitSeconds }),
      );
      if (abort.signal.aborted) {
        return;
      }
      if (!(await isAvailableAsync())) {
        setState({ status: 'error', message: 'This device cannot share files from here.' });
        return;
      }
      await shareAsync(built.uri, { mimeType: 'application/zip', dialogTitle: 'Export for your accountant' });
      setState({ status: 'done' });
    } catch (error) {
      if (abort.signal.aborted) {
        return;
      }
      const message =
        error instanceof LedgerStoreError ? error.message : userMessageFor(toApiRequestError(error));
      setState({ status: 'error', message });
    }
  }

  const working = state.status === 'working';
  const label = working ? 'Building the package…' : state.status === 'done' ? 'Share it again' : 'Export package (.zip)';
  return (
    <View className="px-4 pt-6">
      <View className="rounded-lg border border-rule bg-leaf p-4">
        <View className="flex-row items-center gap-2">
          <Diamond size={7} />
          <Text accessibilityRole="header" className="font-plex-semibold text-base text-paper">
            For your accountant
          </Text>
        </View>
        <Text className="mt-2 text-sm leading-5 text-muted">
          One file with everything behind this result, counted by {METHOD_LABEL[method]}. It can be checked without
          this app.
        </Text>
        <View className="mt-3 flex-row flex-wrap gap-2">
          {CONTENTS.map((item) => (
            <View key={item} className="rounded-full border border-rule bg-ink px-2.5 py-1">
              <Text className="text-xs text-muted">{item}</Text>
            </View>
          ))}
        </View>

        <PressableScale
          accessibilityRole="button"
          accessibilityLabel="Export for your accountant, as a ZIP file"
          accessibilityState={{ busy: working, disabled: working }}
          disabled={working}
          wrapperStyle={{ marginTop: 16 }}
          className={`min-h-12 flex-row items-center justify-center gap-3 rounded-md px-4 py-3 ${
            working ? 'bg-brass-deep' : 'bg-brass active:bg-brass-deep'
          }`}
          onPress={run}>
          {working ? (
            <ActivityIndicator color={colors.ink} />
          ) : (
            <View
              importantForAccessibility="no-hide-descendants"
              className="h-6 w-6 items-center justify-center rounded border-ink">
              <Text className="font-plex-semibold text-lg leading-6 text-ink">{state.status === 'done' ? '✓' : '↓'}</Text>
            </View>
          )}
          <Text className="font-plex-semibold text-base text-ink">{label}</Text>
        </PressableScale>

        {state.status === 'working' && state.waitSeconds !== null ? (
          <Text className="mt-2 text-xs leading-5 text-muted">
            The service asked for a short pause. Waiting {state.waitSeconds} seconds.
          </Text>
        ) : null}
        {state.status === 'done' ? (
          <Text className="mt-2 text-xs leading-5 text-muted">
            The package was handed to the share sheet. Send it, or keep it where you choose.
          </Text>
        ) : null}
        {state.status === 'error' ? (
          <Text accessibilityRole="alert" className="mt-2 text-xs leading-5 text-debit">
            {state.message}
          </Text>
        ) : null}
      </View>
    </View>
  );
}
