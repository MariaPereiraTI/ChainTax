import { isAvailableAsync, shareAsync } from 'expo-sharing';
import { useEffect, useRef, useState } from 'react';
import { Pressable, View } from 'react-native';

import { toApiRequestError, userMessageFor } from '@/api/errors';
import type { CostingMethod } from '@/api/types';
import { exportAccountantPackage } from '@/lib/export-package';
import { LedgerStoreError } from '@/lib/ledger-store';

import { METHOD_LABEL } from './result-parts';
import { Text } from './text';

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
  return (
    <View className="px-4 pt-5">
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ busy: working, disabled: working }}
        disabled={working}
        className="min-h-11 flex-row items-start gap-3 rounded-lg border border-rule bg-leaf px-4 py-3 active:bg-ink"
        onPress={run}>
        <View className="pt-1.5">
          <View importantForAccessibility="no" className="h-2 w-2 rotate-45 bg-brass" />
        </View>
        <View className="flex-1">
          <Text className="font-plex-semibold text-sm text-brass">
            {working ? 'Building the package…' : 'Export for your accountant'}
          </Text>
          <Text className="mt-0.5 text-xs leading-5 text-muted">
            A ZIP with the CSV files, how the numbers are made, your answers and the stored responses behind every
            price. Counted by {METHOD_LABEL[method]}. Nothing in it needs the app to be checked.
          </Text>
        </View>
      </Pressable>
      {state.status === 'working' && state.waitSeconds !== null ? (
        <Text className="mt-2 text-xs leading-5 text-muted">
          The service asked for a short pause. Waiting {state.waitSeconds} seconds.
        </Text>
      ) : null}
      {state.status === 'error' ? (
        <Text accessibilityRole="alert" className="mt-2 text-xs leading-5 text-debit">
          {state.message}
        </Text>
      ) : null}
    </View>
  );
}
