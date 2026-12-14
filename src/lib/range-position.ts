/**
 * Where the point sits inside its low–high range, from 0 (low) to 1 (high), or null when the
 * values cannot be drawn. Used only to place a marker on screen, never for money: amounts and
 * USD values stay decimal strings everywhere else.
 */
export function rangePosition(low: unknown, point: unknown, high: unknown): number | null {
  const values = [low, point, high].map((value) => (typeof value === 'string' ? Number(value) : NaN));
  const [lowValue, pointValue, highValue] = values;
  if (!values.every(Number.isFinite) || highValue < lowValue) {
    return null;
  }
  if (highValue === lowValue) {
    return 0.5;
  }
  const position = (pointValue - lowValue) / (highValue - lowValue);
  return Math.min(1, Math.max(0, position));
}
