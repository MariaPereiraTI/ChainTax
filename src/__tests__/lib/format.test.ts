import { formatTokenAmount, formatUsd, shortenAddress } from '@/lib/format';

describe('formatUsd', () => {
  it.each([
    ['213.150000', '$213.15'],
    ['0', '$0.00'],
    ['0.004', '$0.00'],
    ['0.005', '$0.01'],
    ['1234567.999', '$1,234,568.00'],
    ['-5.5', '-$5.50'],
    ['-0.001', '$0.00'],
    ['12345678901234567890.12', '$12,345,678,901,234,567,890.12'],
  ])('formats %s as %s', (input, expected) => {
    expect(formatUsd(input)).toBe(expected);
  });

  it('rejects values that are not decimal strings', () => {
    expect(() => formatUsd('1e3')).toThrow('not a decimal string');
  });
});

describe('formatTokenAmount', () => {
  it.each([
    ['1.500000000', '1.5'],
    ['9000000.00000', '9,000,000'],
    ['0.000005000', '0.000005'],
    ['42', '42'],
  ])('formats %s as %s', (input, expected) => {
    expect(formatTokenAmount(input)).toBe(expected);
  });
});

describe('shortenAddress', () => {
  it('keeps the edges of a long address', () => {
    expect(shortenAddress('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v')).toBe('EPjF…Dt1v');
  });

  it('returns short values unchanged', () => {
    expect(shortenAddress('abc')).toBe('abc');
  });
});
