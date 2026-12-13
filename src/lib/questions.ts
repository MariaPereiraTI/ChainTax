import { displayUsd, UNAVAILABLE_TEXT } from '@/lib/format';
import type { AnswerValue, DecimalString, LedgerRecord, WalletEvent, WalletTransaction } from '@/api/types';

/** A receipt an answer is about: what came in, when, and the transaction it belongs to. */
export interface ReceiptSubject {
  event: WalletEvent;
  transaction: WalletTransaction;
}

/** Every receipt that enters the totals, by event id. These are the ones the API asks about. */
export function receiptsByEventId(transactions: WalletTransaction[]): Map<string, ReceiptSubject> {
  const receipts = new Map<string, ReceiptSubject>();
  for (const transaction of transactions) {
    if (transaction.kind !== 'receipt') {
      continue;
    }
    for (const event of transaction.events) {
      if (event.direction === 'in' && event.in_totals) {
        receipts.set(event.id, { event, transaction });
      }
    }
  }
  return receipts;
}

const ANSWER_VALUES: readonly AnswerValue[] = ['market_value', 'no_cost', 'dont_know'];

/** The newest answer of each event in the chain: a later answer replaces an earlier one. */
export function currentAnswers(records: LedgerRecord[]): Map<string, AnswerValue> {
  const answers = new Map<string, AnswerValue>();
  for (const record of records) {
    if (record.type !== 'answer') {
      continue;
    }
    const { event_id: eventId, value } = record.payload;
    if (typeof eventId === 'string' && ANSWER_VALUES.includes(value as AnswerValue)) {
      answers.set(eventId, value as AnswerValue);
    }
  }
  return answers;
}

export const ANSWER_LABEL: Record<AnswerValue, string> = {
  market_value: 'I paid for it or earned it',
  no_cost: 'It was free: an airdrop or a gift',
  dont_know: "I don't know",
};

/**
 * How much an answer narrows the range, in the API's own terms: the value of information is the
 * least the range shrinks whatever the answer is. Null when the API gave none (a receipt with no
 * market price has nothing to measure).
 */
export function narrowingText(voi: DecimalString | null | undefined): string | null {
  if (typeof voi !== 'string') {
    return null;
  }
  if (/^0*(\.0*)?$/.test(voi)) {
    return 'Answering does not narrow the range today.';
  }
  const amount = displayUsd(voi);
  return amount === UNAVAILABLE_TEXT ? null : `Answering narrows the range by at least ${amount}, whatever you answer.`;
}

/** Events that enter the totals in the transactions loaded so far. */
export function countEventsInTotals(transactions: WalletTransaction[]): number {
  return transactions.reduce((count, transaction) => count + transaction.events.filter((event) => event.in_totals).length, 0);
}
