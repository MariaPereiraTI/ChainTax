import { rangePosition } from '@/lib/range-position';

describe('rangePosition', () => {
  it.each([
    ['212.70', '213.15', '214.35', 0.2727],
    ['1', '1', '3', 0],
    ['1', '3', '3', 1],
    ['0.000709', '0.000711', '0.000715', 0.3333],
  ])('places %s / %s / %s at %f', (low, point, high, expected) => {
    expect(rangePosition(low, point, high)).toBeCloseTo(expected, 3);
  });

  it('centers the point when the range has no width', () => {
    expect(rangePosition('5', '5', '5')).toBe(0.5);
  });

  it('clamps a point outside the range to the nearest edge', () => {
    expect(rangePosition('10', '9', '20')).toBe(0);
    expect(rangePosition('10', '25', '20')).toBe(1);
  });

  it.each([
    ['a', '1', '2'],
    ['1', '2', null],
    ['3', '2', '1'],
    [undefined, undefined, undefined],
  ])('cannot draw %p / %p / %p', (low, point, high) => {
    expect(rangePosition(low, point, high)).toBeNull();
  });
});
