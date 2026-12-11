import type { WalletTransaction } from '@/api/types';
import { DISPLAY_LOCALE } from '@/lib/format';

export type TimelineSectionKind = 'month' | 'unknown_date' | 'unclassified';

export interface TimelineSection {
  key: string;
  kind: TimelineSectionKind;
  title: string;
  data: WalletTransaction[];
}

const UNKNOWN_DATE_KEY = 'unknown-date';
const UNCLASSIFIED_KEY = 'unclassified';

/**
 * Splits transactions (newest first) into timeline sections:
 * one per calendar month in the device's time zone, newest month first, then transactions
 * without a valid time, then unclassified ones. Unclassified transactions never sit inside a
 * month, so nothing that is out of the totals can be read as part of one.
 */
export function groupTimeline(transactions: readonly WalletTransaction[]): TimelineSection[] {
  const months = new Map<string, TimelineSection>();
  const unknownDate: WalletTransaction[] = [];
  const unclassified: WalletTransaction[] = [];

  for (const transaction of transactions) {
    if (transaction.kind === 'unclassified') {
      unclassified.push(transaction);
      continue;
    }
    const date = parseBlockTime(transaction.block_time);
    if (!date) {
      unknownDate.push(transaction);
      continue;
    }
    const key = monthKey(date);
    const section = months.get(key) ?? { key, kind: 'month', title: monthTitle(date), data: [] };
    section.data.push(transaction);
    months.set(key, section);
  }

  const sections = [...months.values()].sort((a, b) => b.key.localeCompare(a.key));
  if (unknownDate.length > 0) {
    sections.push({ key: UNKNOWN_DATE_KEY, kind: 'unknown_date', title: 'Unknown date', data: unknownDate });
  }
  if (unclassified.length > 0) {
    sections.push({ key: UNCLASSIFIED_KEY, kind: 'unclassified', title: 'Unclassified', data: unclassified });
  }
  return sections;
}

/** Appends a new page, skipping transactions already loaded (pages can overlap). */
export function appendPage(
  loaded: readonly WalletTransaction[],
  page: readonly WalletTransaction[],
): WalletTransaction[] {
  const seen = new Set(loaded.map((transaction) => transaction.signature));
  return [...loaded, ...page.filter((transaction) => !seen.has(transaction.signature))];
}

function parseBlockTime(blockTime: string | null): Date | null {
  if (blockTime === null) {
    return null;
  }
  const date = new Date(blockTime);
  return Number.isNaN(date.getTime()) ? null : date;
}

/** Sortable key in local time, e.g. "2026-03". */
function monthKey(date: Date): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`;
}

function monthTitle(date: Date): string {
  return date.toLocaleDateString(DISPLAY_LOCALE, { month: 'long', year: 'numeric' });
}
