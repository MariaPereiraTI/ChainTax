export interface ApiConfig {
  /** Base URL of the ChainTax API, without a trailing slash. Empty when not configured. */
  baseUrl: string;
  /** When true the app shows synthetic sample data instead of calling the API. */
  useSampleData: boolean;
}

/**
 * Reads the API configuration from public Expo environment variables.
 * The variables must be accessed with dot notation so Expo can inline them at build time.
 */
export function readApiConfig(): ApiConfig {
  return {
    baseUrl: (process.env.EXPO_PUBLIC_CHAINTAX_API_URL ?? '').trim().replace(/\/+$/, ''),
    useSampleData: process.env.EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA === 'true',
  };
}
