import { sampleWalletEvents } from '@/api/sample-data';
import type { PriceClaim } from '@/api/types';
import { describeReferenceProof, formatDistance, rangeLine, requestLine, verdictLine } from '@/lib/price-proof';

const [swap] = sampleWalletEvents('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v').transactions;
const reference = swap.events[0].price;

function row(rows: ReturnType<typeof describeReferenceProof>, label: string): string {
  return rows.find((item) => item.label === label)?.value ?? '';
}

describe('formatDistance', () => {
  it.each([
    [0, '0 s'],
    [45, '45 s'],
    [60, '1 min'],
    [1325, '22 min 5 s'],
    [3600, '1 h'],
    [3725, '1 h 2 min 5 s'],
  ])('formats %s seconds as %s', (seconds, expected) => {
    expect(formatDistance(seconds)).toBe(expected);
  });

  it.each([[-1], [1.5], [null], ['10'], [Number.NaN]])('shows %p as unavailable', (value) => {
    expect(formatDistance(value)).toBe('unavailable');
  });
});

describe('requestLine', () => {
  it('writes the endpoint with its parameters, in the order the API sent them', () => {
    expect(
      requestLine({ provider: 'coingecko', endpoint: '/coins/solana/ohlc/range', params: { vs_currency: 'usd', interval: 'hourly' } }),
    ).toBe('GET /coins/solana/ohlc/range?vs_currency=usd&interval=hourly');
  });

  it('leaves out the query when there are no parameters', () => {
    expect(requestLine({ provider: 'coingecko', endpoint: '/ping', params: {} })).toBe('GET /ping');
  });

  it('encodes values that would break the query', () => {
    expect(requestLine({ provider: 'coingecko', endpoint: '/x', params: { q: 'a b&c' } })).toBe('GET /x?q=a%20b%26c');
  });

  it.each([[null], [undefined]])('shows a missing source (%p) as unavailable', (source) => {
    expect(requestLine(source)).toBe('unavailable');
  });
});

describe('describeReferenceProof', () => {
  it('lists the evidence the API sent for a reference price', () => {
    const rows = describeReferenceProof(reference);

    expect(row(rows, 'Price per unit')).toBe('$142.10, between $141.80 and $142.90');
    expect(row(rows, 'Source')).toBe('CoinGecko, hourly candle');
    expect(row(rows, 'Distance from the transaction')).toBe('22 min 5 s');
    expect(row(rows, 'Request')).toContain('GET /coins/solana/ohlc/range?vs_currency=usd');
    expect(row(rows, 'Response hash (SHA-256)')).toBe('0'.repeat(64));
    expect(row(rows, 'Candle')).toMatch(/^[A-Z][a-z]{2} \d{1,2}, 2026, .+ to \d{1,2}:\d{2} [AP]M$/);
  });

  it('shows a malformed field as unavailable and keeps the other lines', () => {
    const broken = { ...reference, candle: null, raw_hash: '', distance_seconds: -5 } as unknown as PriceClaim;

    const rows = describeReferenceProof(broken);

    expect(row(rows, 'Candle')).toBe('unavailable');
    expect(row(rows, 'Response hash (SHA-256)')).toBe('unavailable');
    expect(row(rows, 'Distance from the transaction')).toBe('unavailable');
    expect(row(rows, 'Source')).toBe('CoinGecko, hourly candle');
  });
});

describe('verdictLine', () => {
  it('says which candle the value rests on and how far it is from the transaction', () => {
    expect(verdictLine(reference)).toMatch(/^Priced from the .+ to .+ CoinGecko candle, 22 min 5 s from the transaction\.$/);
  });

  it('drops the distance when it is malformed', () => {
    const broken = { ...reference, distance_seconds: -1 } as unknown as PriceClaim;

    expect(verdictLine(broken)).toMatch(/CoinGecko candle\.$/);
  });

  it('falls back to a plain sentence without a candle', () => {
    const broken = { ...reference, candle: null } as unknown as PriceClaim;

    expect(verdictLine(broken)).toBe('Priced from an hourly CoinGecko candle.');
  });
});

describe('rangeLine', () => {
  it('shows both ends when they differ', () => {
    expect(rangeLine({ lo: '212.700000', hi: '214.350000' })).toBe('$212.70 to $214.35');
  });

  it('is empty when both ends show the same amount', () => {
    expect(rangeLine({ lo: '0.000709', hi: '0.000715' })).toBeNull();
  });
});

describe('proof row groups', () => {
  it('keeps the source, distance, request, query time and hash as technical lines', () => {
    const groups = Object.fromEntries(describeReferenceProof(reference).map((item) => [item.label, item.group]));

    expect(groups['Price per unit']).toBe('evidence');
    expect(groups['Candle']).toBe('evidence');
    expect(groups['Source']).toBe('technical');
    expect(groups['Distance from the transaction']).toBe('technical');
    expect(groups['Request']).toBe('technical');
    expect(groups['Response hash (SHA-256)']).toBe('technical');
  });
});
