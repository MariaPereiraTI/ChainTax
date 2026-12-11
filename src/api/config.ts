import { validateSolanaAddress } from '@/lib/solana-address';

import { SAMPLE_WALLET_ADDRESS } from './sample-data';

/** What the HTTP client needs from the configuration. */
export interface ClientConfig {
  /** Base URL of the ChainTax API, without a trailing slash. Empty when not configured. */
  baseUrl: string;
  /** When true the app shows synthetic sample data instead of calling the API. */
  useSampleData: boolean;
}

export interface ApiConfig extends ClientConfig {
  /**
   * Wallet the entry screen offers as a one-tap example: the sample wallet in sample mode, else
   * the address in EXPO_PUBLIC_CHAINTAX_DEMO_WALLET when it is a valid Solana address.
   */
  demoWallet: string | null;
}

/**
 * Reads the API configuration from public Expo environment variables.
 * The variables must be accessed with dot notation so Expo can inline them at build time.
 */
export function readApiConfig(): ApiConfig {
  const useSampleData = process.env.EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA === 'true';
  return {
    baseUrl: (process.env.EXPO_PUBLIC_CHAINTAX_API_URL ?? '').trim().replace(/\/+$/, ''),
    useSampleData,
    demoWallet: useSampleData ? SAMPLE_WALLET_ADDRESS : configuredDemoWallet(),
  };
}

function configuredDemoWallet(): string | null {
  const result = validateSolanaAddress(process.env.EXPO_PUBLIC_CHAINTAX_DEMO_WALLET ?? '');
  return result.valid ? result.address : null;
}
