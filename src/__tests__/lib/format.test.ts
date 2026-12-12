import {
  displayLocalDateTime,
  displayTokenAmount,
  displayUsd,
  formatLocalDateTime,
  formatTokenAmount,
  formatUsd,
  networkName,
  shortenAddress,
  UNAVAILABLE_TEXT,
} from '@/lib/format';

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
    ['-0.000', '0'],
    ['-2.50', '-2.5'],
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

describe('formatLocalDateTime', () => {
  it('rejects a time that cannot be parsed', () => {
    expect(() => formatLocalDateTime('yesterday')).toThrow('not a valid time');
  });
});

describe('display formatters', () => {
  it('format valid values like the strict formatters', () => {
    expect(displayUsd('213.150000')).toBe('$213.15');
    expect(displayTokenAmount('1.500000000')).toBe('1.5');
    expect(displayLocalDateTime('2026-11-03T14:22:05Z')).toBe(formatLocalDateTime('2026-11-03T14:22:05Z'));
  });

  it.each([['1e3'], [''], [' 12.5'], ['12,5'], ['NaN']])(
    'show %p as unavailable instead of throwing',
    (input) => {
      expect(displayUsd(input)).toBe(UNAVAILABLE_TEXT);
      expect(displayTokenAmount(input)).toBe(UNAVAILABLE_TEXT);
    },
  );

  it.each([[null], [undefined], [12.5]])('show %p as unavailable', (input) => {
    expect(displayUsd(input)).toBe(UNAVAILABLE_TEXT);
    expect(displayLocalDateTime(input)).toBe(UNAVAILABLE_TEXT);
  });

  it('shows an invalid time as unavailable', () => {
    expect(displayLocalDateTime('not-a-time')).toBe(UNAVAILABLE_TEXT);
  });
});

describe('networkName', () => {
  it('names the two networks the way people say them', () => {
    expect(networkName('mainnet-beta')).toBe('mainnet');
    expect(networkName('devnet')).toBe('devnet');
  });
});
