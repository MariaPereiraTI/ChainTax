import { readApiConfig } from '@/api/config';

const ORIGINAL = process.env.EXPO_PUBLIC_CHAINTAX_NETWORK;

afterEach(() => {
  if (ORIGINAL === undefined) {
    delete process.env.EXPO_PUBLIC_CHAINTAX_NETWORK;
  } else {
    process.env.EXPO_PUBLIC_CHAINTAX_NETWORK = ORIGINAL;
  }
});

describe('readApiConfig network', () => {
  it('is devnet when nothing names a network', () => {
    delete process.env.EXPO_PUBLIC_CHAINTAX_NETWORK;
    expect(readApiConfig().network).toBe('devnet');
    process.env.EXPO_PUBLIC_CHAINTAX_NETWORK = '   ';
    expect(readApiConfig().network).toBe('devnet');
  });

  it('accepts the two networks by their exact names', () => {
    process.env.EXPO_PUBLIC_CHAINTAX_NETWORK = 'devnet';
    expect(readApiConfig().network).toBe('devnet');
    process.env.EXPO_PUBLIC_CHAINTAX_NETWORK = ' mainnet-beta ';
    expect(readApiConfig().network).toBe('mainnet-beta');
  });

  it('is null, not a guess, for any other name', () => {
    for (const value of ['mainnet', 'Devnet', 'testnet', 'devnet,mainnet-beta']) {
      process.env.EXPO_PUBLIC_CHAINTAX_NETWORK = value;
      expect(readApiConfig().network).toBeNull();
    }
  });
});
