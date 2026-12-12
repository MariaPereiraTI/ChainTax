import type { Network } from './types';

export interface ApiConfig {
  /** Base URL of the ChainTax API, without a trailing slash. Empty when not configured. */
  baseUrl: string;
  /** When true the app shows synthetic sample data instead of calling the API. */
  useSampleData: boolean;
  /**
   * The network this app is set for. A page from any other network is refused.
   * Null when the variable names a network the app does not know: nothing is guessed.
   */
  network: Network | null;
}

/** The network the app reads when nothing names one: the project runs on devnet. */
export const DEFAULT_NETWORK: Network = 'devnet';

/** Reads a network name exactly; any other name is null. Empty means the default. */
export function parseNetwork(value: string | undefined): Network | null {
  const name = (value ?? '').trim();
  if (name === '') {
    return DEFAULT_NETWORK;
  }
  return name === 'devnet' || name === 'mainnet-beta' ? name : null;
}

/**
 * Reads the API configuration from public Expo environment variables.
 * The variables must be accessed with dot notation so Expo can inline them at build time.
 */
export function readApiConfig(): ApiConfig {
  return {
    baseUrl: (process.env.EXPO_PUBLIC_CHAINTAX_API_URL ?? '').trim().replace(/\/+$/, ''),
    useSampleData: process.env.EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA === 'true',
    network: parseNetwork(process.env.EXPO_PUBLIC_CHAINTAX_NETWORK),
  };
}
