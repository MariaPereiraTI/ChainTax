import { decodeBase58 } from '@/lib/base58';
import { validateSolanaAddress } from '@/lib/solana-address';

describe('decodeBase58', () => {
  it('decodes leading ones as zero bytes', () => {
    expect(Array.from(decodeBase58('111') ?? [])).toEqual([0, 0, 0]);
  });

  it('decodes a known value', () => {
    // "2g" is 0x61 ("a") in the Bitcoin alphabet.
    expect(Array.from(decodeBase58('2g') ?? [])).toEqual([0x61]);
  });

  it('rejects characters outside the alphabet', () => {
    expect(decodeBase58('0OIl')).toBeNull();
  });
});

describe('validateSolanaAddress', () => {
  it.each([
    ['system program', '11111111111111111111111111111111'],
    ['USDC mint', 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v'],
    ['token program', 'TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA'],
  ])('accepts the %s address', (_name, address) => {
    expect(validateSolanaAddress(address)).toEqual({ valid: true, address });
  });

  it('ignores surrounding whitespace', () => {
    expect(validateSolanaAddress('  EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v\n')).toEqual({
      valid: true,
      address: 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v',
    });
  });

  it.each([
    ['', 'empty'],
    ['   ', 'empty'],
    ['EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt10', 'invalid_characters'],
    ['0x52908400098527886E0F7030069857D2E4169EE7', 'invalid_characters'],
    ['abc', 'wrong_length'],
    ['1'.repeat(33), 'wrong_length'],
  ])('rejects %p as %s', (input, error) => {
    expect(validateSolanaAddress(input)).toEqual({ valid: false, error });
  });
});
