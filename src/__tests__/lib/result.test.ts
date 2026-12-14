import type { CostedSale } from '@/api/types';
import { intervalText, saleReasonText, shareOfRange } from '@/lib/result';

function sale(lo: string, hi: string): CostedSale {
  return { id: 's', at: '2026-12-01T00:00:00Z', quantity: '1', gain: { lo, hi } };
}

describe('intervalText', () => {
  it('shows both ends of a range', () => {
    expect(intervalText({ lo: '20.000000', hi: '32.000000' })).toBe('$20.00 to $32.00');
  });

  it('shows one amount when both ends are the same', () => {
    expect(intervalText({ lo: '5.000000', hi: '5.000000' })).toBe('$5.00');
  });

  it('is empty without a range', () => {
    expect(intervalText(null)).toBeNull();
  });
});

describe('saleReasonText', () => {
  it('explains the three reasons the API gives', () => {
    expect(saleReasonText('insufficient_lots')).toMatch(/Older transactions may be missing/);
    expect(saleReasonText('lot_unpriced')).toMatch(/lot/);
    expect(saleReasonText('sale_unpriced')).toMatch(/no price/);
  });

  it('still says something for a reason it does not know', () => {
    expect(saleReasonText('something_new')).toMatch(/could not work out/);
    expect(saleReasonText(undefined)).toMatch(/could not work out/);
  });
});

describe('shareOfRange', () => {
  const total = { lo: '20.000000', hi: '32.000000' };

  it('says how much of the range one sale accounts for', () => {
    expect(shareOfRange(sale('20.000000', '26.000000'), total)).toBe(50);
  });

  it('is 100 when the sale is the whole range', () => {
    expect(shareOfRange(sale('20', '32'), total)).toBe(100);
  });

  it('is null when the total has no width, because a share of nothing is not a number', () => {
    expect(shareOfRange(sale('5', '5'), { lo: '5', hi: '5' })).toBeNull();
  });

  it('is null for a sale without a result or a malformed amount', () => {
    expect(shareOfRange({ ...sale('1', '2'), gain: null }, total)).toBeNull();
    expect(shareOfRange(sale('abc', '2'), total)).toBeNull();
  });
});
