import { readingText } from '@/lib/loading-text';

describe('readingText', () => {
  it('says the reading started, then counts the pages', () => {
    expect(readingText(0, null)).toBe('Reading the whole history of this wallet…');
    expect(readingText(1, null)).toBe('Reading the whole history of this wallet… 1 page so far.');
    expect(readingText(3, null)).toBe('Reading the whole history of this wallet… 3 pages so far.');
  });

  it('says it is waiting for a pause the API asked for', () => {
    expect(readingText(3, 12)).toBe('ChainTax asked for a pause. Waiting 12 seconds, then reading on…');
    expect(readingText(0, 1)).toBe('ChainTax asked for a pause. Waiting 1 second, then reading on…');
  });
});
