import { sampleWalletEvents } from '@/api/sample-data';
import type { PoolDroppedReason, PoolEvidence, PriceClaim, ReferencePriceClaim } from '@/api/types';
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

// The sample data is a devnet page, so its prices carry `valuation_network`; a mainnet price does not.
const mainnet = { ...reference, valuation_network: undefined } as ReferencePriceClaim;

describe('verdictLine', () => {
  it('says which candle the value rests on and how far it is from the transaction', () => {
    expect(verdictLine(mainnet)).toMatch(/^Priced from the .+ to .+ CoinGecko candle, 22 min 5 s from the transaction\.$/);
  });

  it('drops the distance when it is malformed', () => {
    const broken = { ...mainnet, distance_seconds: -1 } as unknown as PriceClaim;

    expect(verdictLine(broken)).toMatch(/CoinGecko candle\.$/);
  });

  it('falls back to a plain sentence without a candle', () => {
    const broken = { ...mainnet, candle: null } as unknown as PriceClaim;

    expect(verdictLine(broken)).toBe('Priced from an hourly CoinGecko candle.');
  });
});

describe('verdictLine on devnet', () => {
  const devnet = { ...mainnet, valuation_network: 'mainnet-beta' } as ReferencePriceClaim;

  it('says first that the price is the mainnet price of the same asset, not a trade price', () => {
    expect(verdictLine(devnet)).toMatch(
      /^Devnet has no market\. This is the mainnet price of the same asset, not a trade price\. Priced from the /,
    );
  });

  it('leaves a mainnet price without that sentence', () => {
    expect(verdictLine(mainnet)).not.toMatch(/Devnet/);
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

const POOL_A = 'HrXVHg2C2ckdaKtVL9N1Ls8BjTi5v9gkV4XhXErcETCH';

function pool(overrides: Partial<PoolEvidence> = {}): PoolEvidence {
  return {
    address: POOL_A,
    reserve_usd: '42000.5',
    volume_usd: '1200',
    point_usd: '0.00033974',
    lo_usd: '0.000235',
    hi_usd: '0.00034087',
    used: true,
    dropped: null,
    source: { provider: 'coingecko', endpoint: '/onchain/networks/solana/pools/x/ohlcv/hour', params: { limit: '1' } },
    queried_at: '2026-12-11T18:05:00Z',
    raw_hash: 'a'.repeat(64),
    ...overrides,
  };
}

function fromPools(pools: unknown): PriceClaim {
  return { ...reference, basis: 'pools', pools } as unknown as ReferencePriceClaim;
}

describe('a price from liquidity pools', () => {
  const claim = fromPools([
    pool(),
    pool({ address: 'B'.repeat(44), used: true }),
    pool({ address: 'C'.repeat(44), used: false, dropped: 'far_from_median', point_usd: '0.0031' }),
  ]);

  it('says in the first sentence that it rests on pools and not on an aggregated candle', () => {
    const sentence = verdictLine(claim);

    expect(sentence).toContain('2 of 3 liquidity pools');
    expect(sentence).toContain('weaker');
    expect(sentence).not.toContain('CoinGecko candle');
  });

  it('puts the basis and the count of pools among the evidence', () => {
    const rows = describeReferenceProof(claim);

    expect(row(rows, 'Based on')).toMatch(/liquidity pools/);
    expect(row(rows, 'Pools counted')).toBe('2 of 3 consulted');
    expect(rows.find((item) => item.label === 'Based on')?.group).toBe('evidence');
  });

  it('lists every pool consulted and says why a pool did not count', () => {
    const rows = describeReferenceProof(claim);
    const pools = rows.filter((item) => item.label.startsWith('Pool '));

    expect(pools).toHaveLength(3);
    expect(pools.every((item) => item.group === 'technical')).toBe(true);
    expect(pools[0].value).toMatch(/^Counted/);
    expect(pools[2].value).toMatch(/^Not counted: .*too far/i);
  });

  it('names the pool list as the request instead of a candle', () => {
    const rows = describeReferenceProof(claim);

    expect(rows.some((item) => item.label === 'Request (pool list)')).toBe(true);
    expect(rows.some((item) => item.label === 'Request')).toBe(false);
    expect(row(rows, 'Source')).toBe('CoinGecko onchain, liquidity pools, hourly candles');
  });

  it.each([
    ['no_candle', /no trades/],
    ['low_volume', /too little volume/],
    ['far_from_median', /too far/],
    ['not_enough_pools', /fewer than two/],
  ])('explains the dropped reason %s in plain words', (dropped, text) => {
    const rows = describeReferenceProof(fromPools([pool({ used: false, dropped: dropped as PoolDroppedReason })]));

    expect(rows.find((item) => item.label.startsWith('Pool '))?.value).toMatch(text);
  });

  it('shows an unknown dropped reason as unavailable instead of printing it raw', () => {
    const rows = describeReferenceProof(fromPools([pool({ used: false, dropped: 'something_new' as PoolDroppedReason })]));

    expect(rows.find((item) => item.label.startsWith('Pool '))?.value).toBe('Not counted: unavailable');
  });

  it('keeps explaining the price when the pool list is missing or malformed', () => {
    for (const pools of [undefined, null, 'x', [null, 7, {}]]) {
      const broken = fromPools(pools);

      expect(verdictLine(broken)).toContain('liquidity pools');
      expect(row(describeReferenceProof(broken), 'Based on')).toMatch(/liquidity pools/);
    }
  });

  it('is still a pool price when basis is pools but the candle is missing', () => {
    const broken = { ...claim, candle: null } as unknown as PriceClaim;

    expect(verdictLine(broken)).toContain('liquidity pools');
  });

  it('leaves an aggregated claim exactly as before', () => {
    expect(verdictLine(reference)).toMatch(/CoinGecko candle/);
    expect(describeReferenceProof(reference).some((item) => item.label === 'Based on')).toBe(false);
    expect(row(describeReferenceProof(reference), 'Source')).toBe('CoinGecko, hourly candle');
  });

  it('does not treat any other basis as pools', () => {
    const other = { ...reference, basis: 'something' } as unknown as PriceClaim;

    expect(verdictLine(other)).toMatch(/CoinGecko candle/);
  });
});
