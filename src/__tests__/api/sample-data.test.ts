import { ApiRequestError } from '@/api/errors';
import { SAMPLE_SECOND_PAGE_CURSOR, sampleWalletEvents } from '@/api/sample-data';

const ADDRESS = 'So11111111111111111111111111111111111111112';

it('serves two pages linked by the cursor', () => {
  const first = sampleWalletEvents(ADDRESS);
  expect(first.next_cursor).toBe(SAMPLE_SECOND_PAGE_CURSOR);
  expect(first.page.history_complete).toBe(false);

  const second = sampleWalletEvents(ADDRESS, SAMPLE_SECOND_PAGE_CURSOR);
  expect(second.next_cursor).toBeNull();
  expect(second.page.history_complete).toBe(true);
});

it('never repeats a transaction across pages', () => {
  const signatures = [
    ...sampleWalletEvents(ADDRESS).transactions,
    ...sampleWalletEvents(ADDRESS, SAMPLE_SECOND_PAGE_CURSOR).transactions,
  ].map((transaction) => transaction.signature);

  expect(new Set(signatures).size).toBe(signatures.length);
});

it('keeps unclassified events out of the totals', () => {
  const events = sampleWalletEvents(ADDRESS, SAMPLE_SECOND_PAGE_CURSOR)
    .transactions.filter((transaction) => transaction.kind === 'unclassified')
    .flatMap((transaction) => transaction.events);

  expect(events.length).toBeGreaterThan(0);
  expect(events.every((event) => !event.in_totals)).toBe(true);
});

it('rejects an unknown cursor like the API does', () => {
  expect(() => sampleWalletEvents(ADDRESS, 'bogus')).toThrow(ApiRequestError);
});
